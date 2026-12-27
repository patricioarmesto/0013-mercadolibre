# ADR-004: Reindexación completa desde Postgres

Estado: aceptado.

## Contexto

El índice puede perderse, quedar desfasado o necesitar otro mapping (cambiar un
analyzer no afecta a lo ya indexado).

## Decisión

`POST /admin/reindex` borra el índice, lo crea con el mapping actual y carga todas
las publicaciones de Postgres con la API bulk. Mientras tanto, el indexer espera.

## Consecuencias

Cualquier problema del índice tiene una salida simple. Durante la reindexación la
búsqueda puede fallar o devolver resultados parciales, y la exclusión con el
indexer vale para una sola réplica del backend. En producción se indexa en un
índice nuevo y se cambia un alias; está fuera de alcance a propósito.
