// El backend es un solo binario: API HTTP, indexer de búsqueda y consumer de
// reportes. Se comunican por Kafka y las bases, así que separarlos en procesos
// distintos sería mover estas goroutines a tres main.
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"

	"github.com/patricioarmesto/0013-mercadolibre/internal/api"
	"github.com/patricioarmesto/0013-mercadolibre/internal/events"
	"github.com/patricioarmesto/0013-mercadolibre/internal/report"
	"github.com/patricioarmesto/0013-mercadolibre/internal/search"
	"github.com/patricioarmesto/0013-mercadolibre/internal/store"
)

func env(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("falta la variable %s", key)
	}
	return v
}

func main() {
	// Con SIGTERM (docker compose down / restart) se cancela el contexto.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := sql.Open("postgres", env("POSTGRES_DSN"))
	if err != nil {
		log.Fatal(err)
	}
	st := &store.Store{DB: db}
	broker := env("KAFKA_BROKER")
	pub := events.NewPublisher(broker)
	index := &search.Index{URL: env("ELASTICSEARCH_URL"), Store: st}
	ch := report.ClickHouse{URL: env("CLICKHOUSE_URL"), User: env("CLICKHOUSE_USER"), Password: env("CLICKHOUSE_PASSWORD")}

	events.Retry(ctx, "crear índice", func() error { return index.Ensure(ctx) })
	indexer := events.NewReader(broker, "indexer", events.ListingsTopic)
	reporter := events.NewReader(broker, "reporter", events.OrdersTopic)
	go index.Run(ctx, indexer)
	go ch.Run(ctx, reporter)

	// Anunciamos en Kafka lo que ya está en Postgres (la primera vez, el seed)
	// para que el indexer lo cargue. Repetirlo en cada arranque no hace daño: el
	// upsert por id es idempotente.
	listings, err := st.AllListings(ctx)
	if err != nil {
		log.Fatal(err)
	}
	for _, l := range listings {
		pub.Publish(ctx, events.ListingsTopic, l.ID, events.ListingEvent{Type: "listing.created", Listing: l})
	}

	a := &api.API{Store: st, Redis: redis.NewClient(&redis.Options{Addr: env("REDIS_ADDR")}), Pub: pub, Index: index}
	mux := http.NewServeMux()
	a.Routes(mux)
	mux.HandleFunc("GET /api/stats", ch.Stats)

	log.Print("backend escuchando en :8080")
	srv := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()
	// Cerrar los readers saca a este consumidor del grupo. Si el proceso muere sin
	// avisar, Kafka espera ~30s antes de darle las particiones al siguiente y la
	// búsqueda se queda atrasada todo ese rato.
	timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(timeout); err != nil {
		log.Printf("shutdown: %v", err)
	}
	for _, r := range []*kafka.Reader{indexer, reporter} {
		if err := r.Close(); err != nil {
			log.Printf("kafka: %v", err)
		}
	}
	log.Print("backend apagado: consumidores fuera del grupo")
}
