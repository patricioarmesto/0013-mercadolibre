-- Postgres es la fuente de verdad: lo que no está acá, no existe.
-- El índice de Elasticsearch y el cache de Redis salen de estas tablas.
CREATE TABLE listings (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    seller      text        NOT NULL,
    title       text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    category    text        NOT NULL,
    price_cents bigint      NOT NULL CHECK (price_cents > 0),
    -- Última red de seguridad contra la sobreventa: aunque alguien escriba mal
    -- un UPDATE, la base no acepta stock negativo.
    stock       int         NOT NULL CHECK (stock >= 0),
    status      text        NOT NULL DEFAULT 'active',
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE orders (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    listing_id  uuid        NOT NULL REFERENCES listings (id),
    buyer       text        NOT NULL,
    quantity    int         NOT NULL CHECK (quantity > 0),
    total_cents bigint      NOT NULL,
    status      text        NOT NULL CHECK (status IN ('confirmed', 'cancelled')),
    created_at  timestamptz NOT NULL DEFAULT now()
);

-- Seed: 12 publicaciones en 3 categorías. Los ids son fijos para que el backend
-- pueda anunciarlas en Kafka al arrancar y el indexer las cargue en el buscador.
INSERT INTO listings (id, seller, title, description, category, price_cents, stock) VALUES
('00000000-0000-4000-8000-000000000001', 'patricio', 'Teclado mecánico', 'Switches marrones, formato 75%', 'tecnologia', 8500000, 5),
('00000000-0000-4000-8000-000000000002', 'lucia', 'Mouse inalámbrico', 'Sensor óptico y batería recargable', 'tecnologia', 3200000, 12),
('00000000-0000-4000-8000-000000000003', 'martin', 'Monitor 27 pulgadas', 'Panel IPS 144 Hz, ideal para programar', 'tecnologia', 32000000, 3),
('00000000-0000-4000-8000-000000000004', 'lucia', 'Auriculares bluetooth', 'Cancelación de ruido y estuche, combinan con cualquier teclado', 'tecnologia', 9800000, 8),
('00000000-0000-4000-8000-000000000005', 'sofia', 'Cafetera de filtro', 'Jarra de vidrio de 1,2 litros', 'hogar', 4500000, 6),
('00000000-0000-4000-8000-000000000006', 'diego', 'Sartén de hierro', 'Sartén curada de 26 cm', 'hogar', 2800000, 10),
('00000000-0000-4000-8000-000000000007', 'sofia', 'Lámpara de escritorio', 'Luz cálida regulable, brazo articulado', 'hogar', 1900000, 15),
('00000000-0000-4000-8000-000000000008', 'martin', 'Silla ergonómica', 'Apoyo lumbar y apoyabrazos regulables', 'hogar', 18500000, 1),
('00000000-0000-4000-8000-000000000009', 'diego', 'Bicicleta de montaña', 'Rodado 29 con 21 velocidades', 'deportes', 42000000, 2),
('00000000-0000-4000-8000-000000000010', 'ana', 'Zapatillas para correr', 'Amortiguación media, talle 40', 'deportes', 11000000, 7),
('00000000-0000-4000-8000-000000000011', 'ana', 'Pelota de fútbol', 'Número 5, cosida a mano', 'deportes', 2500000, 20),
('00000000-0000-4000-8000-000000000012', 'patricio', 'Mancuernas ajustables', 'Par de 2 a 20 kg', 'deportes', 9500000, 4);
