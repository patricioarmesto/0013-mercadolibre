// Package api es la capa HTTP: publicaciones, órdenes y búsqueda.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/patricioarmesto/0013-mercadolibre/internal/events"
	"github.com/patricioarmesto/0013-mercadolibre/internal/listing"
	"github.com/patricioarmesto/0013-mercadolibre/internal/search"
	"github.com/patricioarmesto/0013-mercadolibre/internal/store"
)

type API struct {
	Store *store.Store
	Redis *redis.Client
	Pub   *events.Publisher
	Index *search.Index
}

func (a *API) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /listings", a.createListing)
	mux.HandleFunc("GET /listings/{id}", a.getListing)
	mux.HandleFunc("GET /search", a.search)
	mux.HandleFunc("GET /search/suggest", a.suggest)
	mux.HandleFunc("POST /admin/reindex", a.reindex)
	mux.HandleFunc("GET /orders", a.listOrders)
	mux.HandleFunc("POST /orders", a.createOrder)
	mux.HandleFunc("POST /orders/{id}/cancel", a.cancelOrder)
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("respuesta: %v", err)
	}
}

func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg})
}

// internal loguea el detalle y le da al cliente un mensaje genérico.
func internal(w http.ResponseWriter, err error) {
	log.Printf("error interno: %v", err)
	fail(w, http.StatusInternalServerError, "error interno")
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "JSON inválido")
		return false
	}
	return true
}

var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func (a *API) createListing(w http.ResponseWriter, r *http.Request) {
	var in listing.Listing
	if !decode(w, r, &in) {
		return
	}
	if err := in.Validate(); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	l, err := a.Store.CreateListing(r.Context(), in)
	if err != nil {
		internal(w, err)
		return
	}
	// Primero la fuente de verdad, después el aviso. El buscador se entera por
	// Kafka: la API no espera a Elasticsearch y sigue andando si está caído.
	a.Pub.Publish(r.Context(), events.ListingsTopic, l.ID, events.ListingEvent{Type: "listing.created", Listing: l})
	reply(w, http.StatusCreated, l)
}

const cacheTTL = 60 * time.Second

func cacheKey(id string) string { return "listing:" + id }

// getListing es cache-aside: Redis primero; si no está, Postgres y se guarda.
// Redis es solo una optimización: si falla, se responde desde Postgres.
// El header X-Cache deja ver en el frontend de dónde salió la respuesta.
func (a *API) getListing(w http.ResponseWriter, r *http.Request) {
	ctx, id := r.Context(), strings.ToLower(r.PathValue("id"))
	if !uuid.MatchString(id) {
		fail(w, http.StatusNotFound, "publicación inexistente")
		return
	}
	cached, err := a.Redis.Get(ctx, cacheKey(id)).Bytes()
	if err == nil {
		w.Header().Set("X-Cache", "HIT")
		reply(w, http.StatusOK, json.RawMessage(cached))
		return
	}
	if !errors.Is(err, redis.Nil) {
		log.Printf("cache: %v", err)
	}
	l, err := a.Store.Listing(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "publicación inexistente")
		return
	} else if err != nil {
		internal(w, err)
		return
	}
	if body, err := json.Marshal(l); err == nil {
		if err := a.Redis.Set(ctx, cacheKey(id), body, cacheTTL).Err(); err != nil {
			log.Printf("cache: %v", err)
		}
	}
	w.Header().Set("X-Cache", "MISS")
	reply(w, http.StatusOK, l)
}

// stockChanged propaga un cambio ya commiteado: borra el cache y avisa al índice.
// Borramos la clave en vez de escribir el valor nuevo: dos escrituras cruzadas
// podrían dejar el valor viejo, borrar obliga a releer Postgres.
func (a *API) stockChanged(ctx context.Context, eventType string, o listing.Order, l listing.Listing) {
	if err := a.Redis.Del(context.WithoutCancel(ctx), cacheKey(l.ID)).Err(); err != nil {
		log.Printf("no se pudo invalidar %s, vence por TTL: %v", l.ID, err)
	}
	a.Pub.Publish(ctx, events.OrdersTopic, o.ID, events.OrderEvent{Type: eventType, Order: o, Category: l.Category, Seller: l.Seller})
	a.Pub.Publish(ctx, events.ListingsTopic, l.ID, events.ListingEvent{Type: "listing.updated", Listing: l})
}

func (a *API) createOrder(w http.ResponseWriter, r *http.Request) {
	// No hay campo para el total a propósito: lo calcula el backend.
	var in struct {
		ListingID string `json:"listing_id"`
		Buyer     string `json:"buyer"`
		Quantity  int    `json:"quantity"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Buyer = strings.TrimSpace(in.Buyer)
	if !uuid.MatchString(in.ListingID) || in.Buyer == "" || in.Quantity <= 0 || in.Quantity > listing.MaxUnits {
		fail(w, http.StatusBadRequest, "se necesita listing_id, buyer y quantity mayor a 0")
		return
	}
	o, l, err := a.Store.Buy(r.Context(), in.ListingID, in.Buyer, in.Quantity)
	if errors.Is(err, store.ErrNoStock) {
		fail(w, http.StatusConflict, err.Error())
		return
	} else if err != nil {
		internal(w, err)
		return
	}
	a.stockChanged(r.Context(), "order.confirmed", o, l)
	reply(w, http.StatusCreated, o)
}

func (a *API) cancelOrder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		fail(w, http.StatusNotFound, "orden inexistente")
		return
	}
	o, l, err := a.Store.Cancel(r.Context(), id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		fail(w, http.StatusNotFound, "orden inexistente")
	case errors.Is(err, store.ErrNotConfirmed):
		fail(w, http.StatusConflict, err.Error())
	case err != nil:
		internal(w, err)
	default:
		a.stockChanged(r.Context(), "order.cancelled", o, l)
		reply(w, http.StatusOK, o)
	}
}

func (a *API) listOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := a.Store.Orders(r.Context())
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, http.StatusOK, orders)
}

func (a *API) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p := search.Params{Q: strings.TrimSpace(q.Get("q")), Category: q.Get("category"), Sort: q.Get("sort")}
	if raw := q.Get("max_price_cents"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			fail(w, http.StatusBadRequest, "max_price_cents inválido")
			return
		}
		p.MaxPriceCents = n
	}
	switch p.Sort {
	case "", "relevance", "price_asc", "price_desc":
	default:
		fail(w, http.StatusBadRequest, "sort: relevance, price_asc o price_desc")
		return
	}
	hits, err := a.Index.Search(r.Context(), p)
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, http.StatusOK, hits)
}

func (a *API) suggest(w http.ResponseWriter, r *http.Request) {
	titles, err := a.Index.Suggest(r.Context(), strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, http.StatusOK, titles)
}

func (a *API) reindex(w http.ResponseWriter, r *http.Request) {
	// El índice se borra y se vuelve a llenar: no lo cortamos a la mitad porque
	// el cliente cerró la conexión.
	n, err := a.Index.Reindex(context.WithoutCancel(r.Context()))
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]int{"indexed": n})
}
