package search

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestQuery(t *testing.T) {
	body := func(p Params) string {
		b, err := json.Marshal(Query(p))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	full := body(Params{Q: "teclado", Category: "tecnologia", MaxPriceCents: 100, Sort: "price_desc"})
	for _, want := range []string{`"title^3"`, `"match_phrase_prefix":{"title":"teclado"}`, `"category":"tecnologia"`, `"lte":100`, `"status":"active"`, `"price_cents":"desc"`} {
		if !strings.Contains(full, want) {
			t.Errorf("falta %s en %s", want, full)
		}
	}
	empty := body(Params{})
	if !strings.Contains(empty, "match_all") || strings.Contains(empty, "range") || !strings.Contains(empty, `"_score"`) {
		t.Errorf("sin parámetros: %s", empty)
	}
}
