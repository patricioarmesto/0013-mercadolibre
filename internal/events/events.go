// Package events envuelve Kafka: los topics, los mensajes y cómo se consumen.
package events

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/segmentio/kafka-go"

	"github.com/patricioarmesto/0013-mercadolibre/internal/listing"
)

const (
	ListingsTopic = "listings.events"
	OrdersTopic   = "orders.events"
)

type ListingEvent struct {
	Type    string          `json:"type"` // listing.created | listing.updated
	Listing listing.Listing `json:"listing"`
}

type OrderEvent struct {
	Type     string        `json:"type"` // order.confirmed | order.cancelled
	Order    listing.Order `json:"order"`
	Category string        `json:"category"`
	Seller   string        `json:"seller"`
}

type Publisher struct{ w *kafka.Writer }

func NewPublisher(broker string) *Publisher {
	return &Publisher{&kafka.Writer{
		Addr:         kafka.TCP(broker),
		Balancer:     &kafka.Hash{}, // misma key, misma partición: se conserva el orden
		RequiredAcks: kafka.RequireAll,
		// El default junta mensajes durante 1 segundo; acá queremos ver que la
		// publicación aparece en la búsqueda casi al instante.
		BatchTimeout: 10 * time.Millisecond,
	}}
}

// Publish se llama DESPUÉS del commit en Postgres. Si falla, el dato ya está
// guardado, así que solo lo logueamos: la búsqueda se arregla con
// POST /admin/reindex. Garantizar el envío pide un Transactional Outbox, que
// está fuera de alcance a propósito.
func (p *Publisher) Publish(ctx context.Context, topic, key string, event any) {
	// Si el cliente corta la conexión, el evento tiene que salir igual.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	body, err := json.Marshal(event)
	if err == nil {
		err = p.w.WriteMessages(ctx, kafka.Message{Topic: topic, Key: []byte(key), Value: body})
	}
	if err != nil {
		log.Printf("no se pudo publicar en %s (key %s): %v", topic, key, err)
	}
}

func NewReader(broker, group, topic string) *kafka.Reader {
	return kafka.NewReader(kafka.ReaderConfig{
		Brokers:     []string{broker},
		GroupID:     group,
		Topic:       topic,
		StartOffset: kafka.FirstOffset,
		MaxBytes:    10e6,
		// Con el default (10s) cada lectura pendiente demora el apagado todo ese rato.
		MaxWait: 500 * time.Millisecond,
	})
}

// Retry insiste hasta que fn ande. El consumidor no confirma el offset mientras
// tanto, así que si el destino está caído no se pierde nada: se atrasa.
func Retry(ctx context.Context, what string, fn func() error) {
	for ctx.Err() == nil {
		err := fn()
		if err == nil {
			return
		}
		log.Printf("%s: %v (reintento en 2s)", what, err)
		time.Sleep(2 * time.Second)
	}
}
