// Package report consume orders.events, avisa al vendedor y arma los reportes en
// ClickHouse. ClickHouse es solo para reportes: recibe datos con atraso y en
// lotes, así que nada del negocio (stock, estado de una orden) se lee de acá.
package report

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/segmentio/kafka-go"

	"github.com/patricioarmesto/0013-mercadolibre/internal/events"
)

type ClickHouse struct{ URL, User, Password string }

func (c ClickHouse) query(ctx context.Context, sql string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	q := req.URL.Query()
	q.Set("database", "mercadolibre")
	q.Set("query", sql)
	// Sin esto ClickHouse devuelve los enteros de 64 bits como strings.
	q.Set("output_format_json_quote_64bit_integers", "0")
	req.URL.RawQuery = q.Encode()
	req.SetBasicAuth(c.User, c.Password)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	out, err := io.ReadAll(res.Body)
	if err == nil && res.StatusCode != http.StatusOK {
		err = fmt.Errorf("clickhouse %d: %s", res.StatusCode, out)
	}
	return out, err
}

type row struct {
	Date       string `json:"date"`
	OrderID    string `json:"order_id"`
	ListingID  string `json:"listing_id"`
	Category   string `json:"category"`
	Quantity   int    `json:"quantity"`
	TotalCents int64  `json:"total_cents"`
	Status     string `json:"status"`
}

// Run junta eventos y los inserta en lote: ClickHouse rinde con pocos inserts
// grandes y sufre con muchos inserts de una fila. El offset se confirma recién
// después del insert, así que ante una caída un evento se puede repetir (nunca
// perder); las consultas de abajo toleran esas filas repetidas.
func (c ClickHouse) Run(ctx context.Context, r *kafka.Reader) {
	for ctx.Err() == nil {
		first, err := r.FetchMessage(ctx)
		if err != nil {
			log.Printf("reportes: %v", err)
			continue
		}
		batch := []kafka.Message{first}
		window, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		for len(batch) < 100 {
			m, err := r.FetchMessage(window)
			if err != nil {
				break
			}
			batch = append(batch, m)
		}
		cancel()

		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		for _, m := range batch {
			var ev events.OrderEvent
			if err := json.Unmarshal(m.Value, &ev); err != nil {
				log.Printf("reportes: evento ilegible, se descarta: %v", err)
				continue
			}
			o := ev.Order
			// Acá iría un mail o una push. En el ejercicio, un log.
			log.Printf("aviso al vendedor %s: orden %s %s, %d unidad(es)", ev.Seller, o.ID, o.Status, o.Quantity)
			if err := enc.Encode(row{o.CreatedAt.UTC().Format(time.DateTime), o.ID, o.ListingID, ev.Category, o.Quantity, o.TotalCents, o.Status}); err != nil {
				log.Printf("reportes: %v", err)
			}
		}
		if buf.Len() > 0 {
			events.Retry(ctx, "insert en clickhouse", func() error {
				_, err := c.query(ctx, "INSERT INTO orders_report FORMAT JSONEachRow", buf.Bytes())
				return err
			})
		}
		if err := r.CommitMessages(ctx, batch...); err != nil {
			log.Printf("reportes: commit: %v", err)
		}
	}
}

// Una orden puede tener varias filas (confirmed, cancelled, repetidas). Primero
// reducimos a una fila por orden: si alguna dice cancelled, está cancelada. Sin
// este paso, un WHERE status = 'confirmed' seguiría sumando órdenes canceladas.
const perOrder = `(SELECT order_id, any(date) AS date, any(category) AS category,
  any(total_cents) AS total_cents,
  if(countIf(status = 'cancelled') > 0, 'cancelled', 'confirmed') AS status
  FROM orders_report GROUP BY order_id)`

// Stats responde GET /api/stats?by-category y ?by-day.
func (c ClickHouse) Stats(w http.ResponseWriter, r *http.Request) {
	var sql string
	switch {
	case r.URL.Query().Has("by-category"):
		sql = `SELECT category, sum(total_cents) AS total_cents FROM ` + perOrder +
			` WHERE status = 'confirmed' GROUP BY category ORDER BY category`
	case r.URL.Query().Has("by-day"):
		sql = `SELECT toString(toDate(date)) AS day, count() AS count FROM ` + perOrder +
			` WHERE status = 'confirmed' GROUP BY day ORDER BY day`
	default:
		http.Error(w, `{"error":"usá ?by-category o ?by-day"}`, http.StatusBadRequest)
		return
	}
	out, err := c.query(r.Context(), sql+" FORMAT JSON", nil)
	var res struct {
		Data json.RawMessage `json:"data"`
	}
	if err == nil {
		err = json.Unmarshal(out, &res)
	}
	if err != nil {
		log.Printf("stats: %v", err)
		http.Error(w, `{"error":"reportes no disponibles"}`, http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	// ClickHouse devuelve el JSON indentado; lo compactamos antes de responder.
	var compact bytes.Buffer
	if err := json.Compact(&compact, res.Data); err != nil {
		log.Printf("stats: %v", err)
	}
	w.Write(compact.Bytes())
}
