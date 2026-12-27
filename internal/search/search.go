// Package search es el buscador sobre Elasticsearch.
//
// Elasticsearch es un índice DERIVADO: una copia de Postgres acomodada para
// buscar texto. No es la fuente de verdad. Si se borra, se corrompe o queremos
// cambiar el mapping, se reconstruye entero desde Postgres (Reindex).
//
// Consistencia eventual: una publicación primero se guarda en Postgres y recién
// después llega al índice (Kafka -> indexer -> refresh de Elasticsearch, que por
// defecto es cada 1s). Por eso puede tardar un instante en aparecer en la
// búsqueda, y por eso el stock que muestra la búsqueda puede estar viejo. Ese
// stock es informativo: NUNCA se usa para decidir una compra, eso lo decide el
// UPDATE atómico en Postgres.
package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"

	"github.com/segmentio/kafka-go"

	"github.com/patricioarmesto/0013-mercadolibre/internal/events"
	"github.com/patricioarmesto/0013-mercadolibre/internal/listing"
	"github.com/patricioarmesto/0013-mercadolibre/internal/store"
)

// Mapping explícito. "text" se analiza (el analyzer spanish saca acentos en las
// terminaciones, plurales y palabras vacías); "keyword" se guarda tal cual, para
// filtrar por igualdad. "dynamic: strict" rechaza campos que no declaramos.
const mapping = `{
  "settings": { "number_of_shards": 1, "number_of_replicas": 0 },
  "mappings": {
    "dynamic": "strict",
    "properties": {
      "id":          { "type": "keyword" },
      "title":       { "type": "text", "analyzer": "spanish" },
      "description": { "type": "text", "analyzer": "spanish" },
      "category":    { "type": "keyword" },
      "seller":      { "type": "keyword" },
      "price_cents": { "type": "long" },
      "stock":       { "type": "integer" },
      "status":      { "type": "keyword" },
      "created_at":  { "type": "date" }
    }
  }
}`

type Index struct {
	URL   string
	Store *store.Store
	// mu evita que el indexer escriba mientras se reconstruye el índice: si no,
	// el bulk (con una foto vieja) podría pisar un cambio más nuevo.
	// shortcut: sirve con una sola réplica del backend; con varias, reindexar a un
	// índice nuevo y cambiar un alias.
	mu sync.Mutex
}

type statusError struct {
	code int
	body string
}

func (e *statusError) Error() string { return fmt.Sprintf("elasticsearch %d: %s", e.code, e.body) }

func (x *Index) do(ctx context.Context, method, path string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, x.URL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 2000))
		return &statusError{res.StatusCode, string(msg)}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// Ensure crea el índice si todavía no existe.
func (x *Index) Ensure(ctx context.Context) error {
	err := x.do(ctx, http.MethodHead, "/listings", nil, nil)
	var se *statusError
	if errors.As(err, &se) && se.code == http.StatusNotFound {
		return x.do(ctx, http.MethodPut, "/listings", []byte(mapping), nil)
	}
	return err
}

// Upsert usa el id de la publicación como id del documento: procesar dos veces
// el mismo evento deja el índice igual (idempotencia gratis).
func (x *Index) Upsert(ctx context.Context, l listing.Listing) error {
	body, err := json.Marshal(l)
	if err != nil {
		return err
	}
	return x.do(ctx, http.MethodPut, "/listings/_doc/"+l.ID, body, nil)
}

// Run es el indexer: consume listings.events y actualiza el índice.
//
// Del evento usa solo el id y vuelve a leer la fila en Postgres. Dos compras
// simultáneas pueden publicar sus eventos en orden inverso al de los commits; si
// copiáramos el stock del evento, el índice podría quedar con el valor viejo
// para siempre. Releyendo, el último evento siempre deja el valor actual.
func (x *Index) Run(ctx context.Context, r *kafka.Reader) {
	for ctx.Err() == nil {
		msg, err := r.FetchMessage(ctx)
		if err != nil {
			log.Printf("indexer: %v", err)
			continue
		}
		var ev events.ListingEvent
		if err := json.Unmarshal(msg.Value, &ev); err != nil {
			log.Printf("indexer: evento ilegible, se descarta: %v", err)
		} else {
			events.Retry(ctx, "indexer", func() error { return x.index(ctx, ev.Listing.ID) })
		}
		if err := r.CommitMessages(ctx, msg); err != nil {
			log.Printf("indexer: commit: %v", err)
		}
	}
}

func (x *Index) index(ctx context.Context, id string) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	l, err := x.Store.Listing(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil // evento de una base que ya se borró
	} else if err != nil {
		return err
	}
	return x.Upsert(ctx, l)
}

// Reindex borra el índice y lo reconstruye desde Postgres con la API bulk. Que
// esto sea posible es la razón por la que perder Elasticsearch no es grave.
// Mientras corre, la búsqueda puede devolver error o resultados parciales.
func (x *Index) Reindex(ctx context.Context) (int, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	all, err := x.Store.AllListings(ctx)
	if err != nil {
		return 0, err
	}
	var se *statusError
	if err := x.do(ctx, http.MethodDelete, "/listings", nil, nil); err != nil && !(errors.As(err, &se) && se.code == 404) {
		return 0, err
	}
	if err := x.Ensure(ctx); err != nil {
		return 0, err
	}
	if len(all) == 0 {
		return 0, nil
	}
	// Bulk: una línea de acción y una de documento por publicación (NDJSON).
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, l := range all {
		if err := enc.Encode(map[string]any{"index": map[string]string{"_id": l.ID}}); err != nil {
			return 0, err
		}
		if err := enc.Encode(l); err != nil {
			return 0, err
		}
	}
	var res struct {
		Errors bool `json:"errors"`
	}
	if err := x.do(ctx, http.MethodPost, "/listings/_bulk?refresh=true", buf.Bytes(), &res); err != nil {
		return 0, err
	}
	// Bulk responde 200 aunque fallen documentos sueltos: hay que mirar el flag.
	if res.Errors {
		return 0, errors.New("el bulk tuvo documentos con error")
	}
	return len(all), nil
}

type Params struct {
	Q             string
	Category      string
	MaxPriceCents int64
	Sort          string // relevance | price_asc | price_desc
}

// Query arma la consulta bool. "must" puntúa (afecta la relevancia); "filter"
// solo descarta, no puntúa y Elasticsearch lo puede cachear.
func Query(p Params) map[string]any {
	must := map[string]any{"match_all": map[string]any{}}
	if p.Q != "" {
		// Alcanza con que matchee una cláusula. La primera compara palabras
		// completas; la segunda completa la última palabra del título ("tecl").
		// Van las dos porque el prefijo no pasa por el stemming: "teclado" no es
		// prefijo del token indexado "teclad".
		must = map[string]any{"bool": map[string]any{"should": []any{
			map[string]any{"multi_match": map[string]any{
				"query":  p.Q,
				"fields": []string{"title^3", "description"}, // el título pesa el triple
			}},
			map[string]any{"match_phrase_prefix": map[string]any{"title": p.Q}},
		}}}
	}
	filter := []any{map[string]any{"term": map[string]any{"status": "active"}}}
	if p.Category != "" {
		filter = append(filter, map[string]any{"term": map[string]any{"category": p.Category}})
	}
	if p.MaxPriceCents > 0 {
		filter = append(filter, map[string]any{"range": map[string]any{"price_cents": map[string]any{"lte": p.MaxPriceCents}}})
	}
	sort := []any{"_score", map[string]string{"created_at": "desc"}}
	switch p.Sort {
	case "price_asc":
		sort = []any{map[string]string{"price_cents": "asc"}}
	case "price_desc":
		sort = []any{map[string]string{"price_cents": "desc"}}
	}
	return map[string]any{
		"size":  50,
		"query": map[string]any{"bool": map[string]any{"must": must, "filter": filter}},
		"sort":  sort,
		// Al ordenar por precio ES no calcula el score; lo pedimos para mostrarlo.
		"track_scores": true,
	}
}

type Hit struct {
	listing.Listing
	Score float64 `json:"score"`
}

func (x *Index) search(ctx context.Context, query map[string]any) ([]Hit, error) {
	body, err := json.Marshal(query)
	if err != nil {
		return nil, err
	}
	var res struct {
		Hits struct {
			Hits []struct {
				Score  float64         `json:"_score"`
				Source listing.Listing `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if err := x.do(ctx, http.MethodPost, "/listings/_search", body, &res); err != nil {
		return nil, err
	}
	hits := []Hit{}
	for _, h := range res.Hits.Hits {
		hits = append(hits, Hit{h.Source, h.Score})
	}
	return hits, nil
}

func (x *Index) Search(ctx context.Context, p Params) ([]Hit, error) {
	return x.search(ctx, Query(p))
}

// Suggest autocompleta: match_phrase_prefix trata la última palabra como un
// prefijo. Search usa lo mismo como segunda cláusula.
func (x *Index) Suggest(ctx context.Context, q string) ([]string, error) {
	titles := []string{}
	if q == "" {
		return titles, nil
	}
	hits, err := x.search(ctx, map[string]any{
		"size": 5,
		"query": map[string]any{"bool": map[string]any{
			"must":   map[string]any{"match_phrase_prefix": map[string]any{"title": q}},
			"filter": map[string]any{"term": map[string]any{"status": "active"}},
		}},
	})
	for _, h := range hits {
		titles = append(titles, h.Title)
	}
	return titles, err
}
