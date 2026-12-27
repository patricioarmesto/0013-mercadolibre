# ADR-003: Cache del detalle en Redis con invalidación

Estado: aceptado.

## Contexto

El detalle de una publicación se lee muchas más veces de lo que cambia.

## Decisión

Cache-aside con clave `listing:{id}` y TTL de 60 s. Al comprar o cancelar, se
borra la clave después del commit. Si Redis falla, se lee de Postgres.

## Consecuencias

Hay una carrera posible: una lectura que hizo MISS antes de una compra puede
guardar el valor viejo después del borrado. Dura como mucho 60 s y no afecta las
compras, que siempre validan contra Postgres. Cerrarla pide versionar las
entradas, fuera de alcance a propósito.
