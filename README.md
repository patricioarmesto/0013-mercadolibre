# 0013-mercadolibre — ¿Cómo funciona Mercado Libre?

Ejercicio 0013 del curso "¿Cómo funciona...?", nivel Inicial, track E-commerce /
Pagos · repo `patricioarmesto/0013-mercadolibre`.

## Qué se construye

Un mini marketplace en localhost: publicar, buscar con relevancia, comprar sin
sobreventa, cancelar y ver reportes. El código está comentado en español
rioplatense, explicando el porqué de cada decisión.

## Cómo correrlo

```bash
docker compose up
```

Abrir http://localhost:3000. La primera vez tarda por la descarga de imágenes.

- Después de cambiar código: `docker compose up --build`.
- Si un puerto está ocupado: `FRONTEND_PORT=3009 ES_PORT=9209 docker compose up`.
- Para borrar todos los datos: `docker compose down -v`.
- Elasticsearch necesita cerca de 1 GB de RAM libre en Docker.

## Arquitectura en texto

```
Navegador ── :3000 ──> nginx (frontend React)
                          │
                          v
                    backend (Go, :8080)
  POST /listings, /orders ──> Postgres (fuente de verdad)
  GET /listings/:id ──> Redis ──(miss)──> Postgres
  GET /search ──> Elasticsearch (índice derivado)

  listings.events ──> indexer ──(relee Postgres)──> Elasticsearch
  orders.events   ──> reporter ──> aviso al vendedor (log) + ClickHouse
                                                     └─> GET /api/stats
```

El backend es un solo binario; API, indexer y reporter corren como goroutines.

| Pieza | Código |
|---|---|
| HTTP, cache y órdenes | `internal/api` |
| SQL y stock atómico | `internal/store` |
| Mapping, consultas, indexer y reindex | `internal/search` |
| Consumer de órdenes y reportes | `internal/report` |
| Kafka | `internal/events` |

### Endpoints

| Método y ruta | Respuestas |
|---|---|
| `POST /listings` | 201, 400 |
| `GET /listings/:id` (header `X-Cache`) | 200, 404 |
| `GET /search?q=&category=&max_price_cents=&sort=` | 200, 400 |
| `GET /search/suggest?q=` | Hasta 5 títulos |
| `POST /admin/reindex` | `{"indexed": n}` |
| `POST /orders` `{listing_id, buyer, quantity}` | 201, 400, 409 |
| `GET /orders` | Últimas 50 |
| `POST /orders/:id/cancel` | 200, 404, 409 |
| `GET /api/stats?by-category`, `?by-day` | Agregados desde ClickHouse |
| `GET /health` | 200 |

## Alcance y decisiones de diseño

- Elasticsearch es un índice derivado y se reconstruye desde Postgres
  ([ADR-001](docs/adr/ADR-001-elasticsearch-indice-derivado.md),
  [ADR-004](docs/adr/ADR-004-reindexacion-desde-postgres.md)).
- El stock se descuenta en un solo `UPDATE` condicional
  ([ADR-002](docs/adr/ADR-002-stock-atomico.md)).
- El detalle se cachea 60 s en Redis y se invalida al cambiar el stock
  ([ADR-003](docs/adr/ADR-003-cache-detalle-redis.md)).
- `orders_report` guarda una fila por cambio de estado. Los reportes reducen a una
  fila por orden antes de agrupar, así las canceladas no suman y un evento
  repetido no cuenta dos veces. "Ventas por día" cuenta órdenes no canceladas.
- Además de título, precio y stock, se exigen `seller` y `category`, y hay topes
  de precio y unidades para que el total no desborde.
- No hay autenticación: los puertos 3000 y 9200 escuchan solo en `127.0.0.1`.

## Qué queda fuera a propósito

Pagos reales, envíos, reputación, preguntas al vendedor, subastas,
recomendaciones con ML, cluster de Elasticsearch, tuning de shards, sinónimos,
búsqueda vectorial, Idempotency-Key, reservas de stock, Transactional Outbox, DLT,
Exactly-Once, Schema Registry, manejo fino de rebalancing y monitoreo de
producción. Están **fuera de alcance a propósito**: el objetivo es entender
publicar, buscar y comprar.

## Cómo probar

1. Abrí http://localhost:3000, buscá `teclado` y activá el modo didáctico para ver
   el score.
2. En **Cómo romperlo** probá: texto parcial, la demora hasta aparecer en la
   búsqueda, comprar más que el stock y comprar el último producto dos veces.
3. Abrí un producto dos veces: `X-Cache` pasa de `MISS` a `HIT`. Comprá y vuelve a
   `MISS`.
4. En **Dashboard** cancelá una orden: vuelve el stock.
5. Mirá el aviso al vendedor con `docker compose logs -f backend`.
6. Rompé el índice y reconstruilo:
   ```bash
   curl -X DELETE localhost:9200/listings
   curl -X POST localhost:3000/admin/reindex
   curl 'localhost:9200/listings/_search?pretty'
   ```
7. De punta a punta, con el stack levantado: `bash scripts/smoke.sh`.
8. Tests: `go test ./...` y `cd frontend && npm ci && npm run build`.
