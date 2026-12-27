// Package store es el acceso a Postgres, la fuente de verdad de publicaciones y
// órdenes. Si Redis, Elasticsearch o ClickHouse se pierden, se reconstruyen
// desde acá (o se vuelven a llenar); al revés no.
package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/patricioarmesto/0013-mercadolibre/internal/listing"
)

var (
	ErrNotFound     = errors.New("no existe")
	ErrNoStock      = errors.New("stock insuficiente o publicación no disponible")
	ErrNotConfirmed = errors.New("solo se puede cancelar una orden confirmed")
)

type Store struct{ DB *sql.DB }

const (
	listingCols = `id, seller, title, description, category, price_cents, stock, status, created_at`
	orderCols   = `id, listing_id, buyer, quantity, total_cents, status, created_at`
)

type scanner interface{ Scan(...any) error }

func scanListing(row scanner) (l listing.Listing, err error) {
	err = row.Scan(&l.ID, &l.Seller, &l.Title, &l.Description, &l.Category, &l.PriceCents, &l.Stock, &l.Status, &l.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return l, err
}

func scanOrder(row scanner) (o listing.Order, err error) {
	err = row.Scan(&o.ID, &o.ListingID, &o.Buyer, &o.Quantity, &o.TotalCents, &o.Status, &o.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return o, err
}

func (s *Store) CreateListing(ctx context.Context, l listing.Listing) (listing.Listing, error) {
	return scanListing(s.DB.QueryRowContext(ctx,
		`INSERT INTO listings (seller, title, description, category, price_cents, stock)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+listingCols,
		l.Seller, l.Title, l.Description, l.Category, l.PriceCents, l.Stock))
}

func (s *Store) Listing(ctx context.Context, id string) (listing.Listing, error) {
	return scanListing(s.DB.QueryRowContext(ctx, `SELECT `+listingCols+` FROM listings WHERE id = $1`, id))
}

func (s *Store) AllListings(ctx context.Context) ([]listing.Listing, error) {
	// shortcut: trae toda la tabla a memoria; paginar por id cuando haya miles.
	rows, err := s.DB.QueryContext(ctx, `SELECT `+listingCols+` FROM listings ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []listing.Listing{}
	for rows.Next() {
		l, err := scanListing(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, l)
	}
	return list, rows.Err()
}

// Buy descuenta stock y crea la orden en una sola transacción.
//
// El punto clave es el UPDATE: la condición (stock >= cantidad) y el descuento
// son UNA sola operación. Si dos personas compran la última unidad a la vez,
// Postgres bloquea la fila para el primer UPDATE; el segundo espera, vuelve a
// evaluar el WHERE contra el valor ya descontado y no actualiza nada.
//
// La versión ingenua (SELECT stock; if stock >= q; UPDATE) tiene una ventana
// entre leer y escribir donde los dos ven stock = 1 y los dos compran.
func (s *Store) Buy(ctx context.Context, listingID, buyer string, quantity int) (listing.Order, listing.Listing, error) {
	var order listing.Order
	var none listing.Listing
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return order, none, err
	}
	defer tx.Rollback()

	l, err := scanListing(tx.QueryRowContext(ctx,
		`UPDATE listings SET stock = stock - $1
		 WHERE id = $2 AND stock >= $1 AND status = 'active' RETURNING `+listingCols,
		quantity, listingID))
	if errors.Is(err, ErrNotFound) {
		return order, none, ErrNoStock
	} else if err != nil {
		return order, none, err
	}
	// El total sale del precio que está en la base. Si lo mandara el cliente,
	// podría comprar un monitor por un centavo.
	order, err = scanOrder(tx.QueryRowContext(ctx,
		`INSERT INTO orders (listing_id, buyer, quantity, total_cents, status)
		 VALUES ($1, $2, $3, $4, 'confirmed') RETURNING `+orderCols,
		listingID, buyer, quantity, l.PriceCents*int64(quantity)))
	if err != nil {
		return order, none, err
	}
	return order, l, tx.Commit()
}

// Cancel cambia el estado y devuelve el stock en la misma transacción: o pasan
// las dos cosas o ninguna. El WHERE status = 'confirmed' impide que dos clicks
// en "cancelar" devuelvan el stock dos veces.
func (s *Store) Cancel(ctx context.Context, orderID string) (listing.Order, listing.Listing, error) {
	var none listing.Listing
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return listing.Order{}, none, err
	}
	defer tx.Rollback()

	order, err := scanOrder(tx.QueryRowContext(ctx,
		`UPDATE orders SET status = 'cancelled' WHERE id = $1 AND status = 'confirmed' RETURNING `+orderCols, orderID))
	if errors.Is(err, ErrNotFound) {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM orders WHERE id = $1)`, orderID).Scan(&exists); err != nil {
			return order, none, err
		}
		if exists {
			return order, none, ErrNotConfirmed
		}
		return order, none, ErrNotFound
	} else if err != nil {
		return order, none, err
	}
	l, err := scanListing(tx.QueryRowContext(ctx,
		`UPDATE listings SET stock = stock + $1 WHERE id = $2 RETURNING `+listingCols, order.Quantity, order.ListingID))
	if err != nil {
		return order, none, err
	}
	return order, l, tx.Commit()
}

type OrderRow struct {
	listing.Order
	Title string `json:"title"`
}

func (s *Store) Orders(ctx context.Context) ([]OrderRow, error) {
	// shortcut: últimas 50 sin paginar, alcanza para la demo.
	rows, err := s.DB.QueryContext(ctx,
		`SELECT o.id, o.listing_id, o.buyer, o.quantity, o.total_cents, o.status, o.created_at, l.title
		 FROM orders o JOIN listings l ON l.id = o.listing_id ORDER BY o.created_at DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []OrderRow{}
	for rows.Next() {
		var o OrderRow
		if err := rows.Scan(&o.ID, &o.ListingID, &o.Buyer, &o.Quantity, &o.TotalCents, &o.Status, &o.CreatedAt, &o.Title); err != nil {
			return nil, err
		}
		list = append(list, o)
	}
	return list, rows.Err()
}
