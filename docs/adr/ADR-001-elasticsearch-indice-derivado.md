# ADR-001: Elasticsearch como índice derivado, con consistencia eventual

Estado: aceptado.

## Contexto

Buscar texto con relevancia, stemming en español y sugerencias es lo que mejor
hace Elasticsearch. Guardar datos con transacciones, no.

## Decisión

Postgres es la fuente de verdad. Cada alta o cambio se publica en
`listings.events` después del commit y un indexer hace upsert en Elasticsearch
usando el id de la publicación como id del documento. Del evento solo se usa el
id: el indexer relee la fila, así eventos desordenados no dejan un valor viejo.

## Consecuencias

La API no depende de Elasticsearch para escribir. Una publicación tarda un
instante en aparecer (hasta ~1 s por el refresh) y el stock de la búsqueda puede
estar atrasado: es informativo y nunca decide una compra. Si el proceso muere
entre el commit y la publicación, ese cambio no llega al índice hasta reindexar.
Evitarlo pide un Transactional Outbox, fuera de alcance a propósito.
