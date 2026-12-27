// Package listing define los datos que comparten la API, el índice y los eventos.
package listing

import (
	"errors"
	"strings"
	"time"
)

type Listing struct {
	ID          string    `json:"id"`
	Seller      string    `json:"seller"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Category    string    `json:"category"`
	PriceCents  int64     `json:"price_cents"`
	Stock       int       `json:"stock"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}

type Order struct {
	ID         string    `json:"id"`
	ListingID  string    `json:"listing_id"`
	Buyer      string    `json:"buyer"`
	Quantity   int       `json:"quantity"`
	TotalCents int64     `json:"total_cents"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
}

// Topes para que price_cents * quantity nunca desborde un int64.
const (
	MaxPriceCents = 1_000_000_000_000
	MaxUnits      = 1_000_000
)

// Validate se corre en el servidor: lo que valide el formulario es solo
// comodidad, cualquiera puede llamar a la API con curl.
func (l *Listing) Validate() error {
	l.Title = strings.TrimSpace(l.Title)
	l.Seller = strings.TrimSpace(l.Seller)
	l.Category = strings.TrimSpace(l.Category)
	switch {
	case l.Title == "":
		return errors.New("title no puede estar vacío")
	case l.Seller == "" || l.Category == "":
		return errors.New("seller y category son obligatorios")
	case l.PriceCents <= 0 || l.PriceCents > MaxPriceCents:
		return errors.New("price_cents tiene que ser mayor a 0 y razonable")
	case l.Stock < 0 || l.Stock > MaxUnits:
		return errors.New("stock tiene que estar entre 0 y 1000000")
	}
	return nil
}
