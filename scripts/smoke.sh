#!/usr/bin/env bash
# Prueba de punta a punta contra el stack levantado. Uso: bash scripts/smoke.sh
set -euo pipefail
BASE=${BASE:-http://localhost:${FRONTEND_PORT:-3000}}

fail() { echo "FALLA: $*" >&2; exit 1; }
status() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
field() { sed -n "s/.*\"$1\":\"\{0,1\}\([^\",}]*\).*/\1/p"; }
# eventually <patrón> <url>: reintenta hasta 10s, porque hay consistencia eventual.
eventually() {
  for _ in $(seq 50); do
    curl -s "$2" | grep -q "$1" && return 0
    sleep 0.2
  done
  fail "no apareció $1 en $2"
}

eventually 'Teclado mec' "$BASE/search?q=teclado"
eventually 'Teclado mec' "$BASE/search?q=tecl"
[ "$(status "$BASE/health")" = 200 ] || fail health
[ "$(status -d '{"seller":"a","title":"","category":"hogar","price_cents":1,"stock":1}' "$BASE/listings")" = 400 ] || fail "título vacío"

token="smoke$(date +%s)"
id=$(curl -s -d "{\"seller\":\"smoke\",\"title\":\"Producto $token\",\"category\":\"hogar\",\"price_cents\":1500,\"stock\":1}" "$BASE/listings" | field id)
[ -n "$id" ] || fail "no se creó la publicación"
eventually "$id" "$BASE/search?q=$token"
curl -s -D- -o /dev/null "$BASE/listings/$id" | grep -qi 'x-cache: miss' || fail "esperaba MISS"
curl -s -D- -o /dev/null "$BASE/listings/$id" | grep -qi 'x-cache: hit' || fail "esperaba HIT"

# 10 compras en paralelo por 1 unidad: exactamente una tiene que ganar.
codes=$(for i in $(seq 10); do status -d "{\"listing_id\":\"$id\",\"buyer\":\"b$i\",\"quantity\":1,\"total_cents\":1}" "$BASE/orders" & echo; done; wait)
[ "$(grep -o 201 <<<"$codes" | wc -l | tr -d ' ')" = 1 ] || fail "sobreventa: $codes"
[ "$(grep -o 409 <<<"$codes" | wc -l | tr -d ' ')" = 9 ] || fail "esperaba 9 conflictos: $codes"
curl -s "$BASE/listings/$id" | grep -q '"stock":0' || fail "no se invalidó el cache"
eventually '"stock":0' "$BASE/search?q=$token"

order=$(curl -s "$BASE/orders" | tr '{' '\n' | grep "$id" | field id)
curl -s "$BASE/orders" | grep -q '"total_cents":1500' || fail "el total no salió del precio de la base"
eventually '"category":"hogar"' "$BASE/api/stats?by-category"
[ "$(status -X POST "$BASE/orders/$order/cancel")" = 200 ] || fail cancelar
[ "$(status -X POST "$BASE/orders/$order/cancel")" = 409 ] || fail "doble cancelación"
curl -s "$BASE/listings/$id" | grep -q '"stock":1' || fail "no volvió el stock"
eventually '"count":' "$BASE/api/stats?by-day"

curl -s -X POST "$BASE/admin/reindex" | grep -q '"indexed":' || fail reindex
eventually "$id" "$BASE/search?q=$token"
echo OK
