package listing

import "testing"

func TestValidate(t *testing.T) {
	ok := Listing{Seller: "ana", Title: "Mate", Category: "hogar", PriceCents: 1}
	for name, c := range map[string]struct {
		mutate func(*Listing)
		valid  bool
	}{
		"stock cero es válido": {func(*Listing) {}, true},
		"título en blanco":     {func(l *Listing) { l.Title = "  " }, false},
		"precio cero":          {func(l *Listing) { l.PriceCents = 0 }, false},
		"precio enorme":        {func(l *Listing) { l.PriceCents = MaxPriceCents + 1 }, false},
		"stock negativo":       {func(l *Listing) { l.Stock = -1 }, false},
		"sin vendedor":         {func(l *Listing) { l.Seller = "" }, false},
	} {
		l := ok
		c.mutate(&l)
		if (l.Validate() == nil) != c.valid {
			t.Errorf("%s: resultado inesperado", name)
		}
	}
}
