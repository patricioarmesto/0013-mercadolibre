# ADR-002: Descuento de stock atómico contra la sobreventa

Estado: aceptado.

## Contexto

Dos personas pueden comprar la última unidad al mismo tiempo. Leer el stock,
compararlo y después escribir deja una ventana en la que las dos compras pasan.

## Decisión

Un único `UPDATE listings SET stock = stock - $1 WHERE id = $2 AND stock >= $1`
dentro de la transacción que crea la orden. Si no actualiza filas, 409 y no hay
orden. Cancelar hace el camino inverso en una transacción y solo sobre órdenes
`confirmed`. `CHECK (stock >= 0)` queda como red de seguridad.

## Consecuencias

No hacen falta locks explícitos ni locks distribuidos: el lock de fila de
Postgres serializa a los compradores de un mismo producto. Un producto muy
demandado concentra esperas en una fila; resolverlo (reservas, stock
particionado) está fuera de alcance a propósito. No hay `Idempotency-Key`:
repetir un POST crea otra orden si queda stock.
