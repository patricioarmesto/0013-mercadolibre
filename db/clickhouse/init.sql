-- ClickHouse es solo para reportes: es muy rápido sumando millones de filas y
-- muy malo actualizando una. Por eso nunca decide nada del negocio.
-- Guardamos una fila por cada cambio de una orden (confirmed, cancelled) y el
-- estado actual se calcula al consultar. Particionar por mes permite borrar
-- historia vieja de a un bloque.
CREATE TABLE IF NOT EXISTS mercadolibre.orders_report
(
    date        DateTime('UTC'),
    order_id    String,
    listing_id  String,
    category    LowCardinality(String),
    quantity    UInt32,
    total_cents Int64,
    status      LowCardinality(String)
)
ENGINE = MergeTree()
PARTITION BY toYYYYMM(date)
ORDER BY (date, category);
