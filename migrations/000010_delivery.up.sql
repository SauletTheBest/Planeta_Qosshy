-- Delivery: who receives the order, where, and what the delivery costs.
-- Stored ON the order as a snapshot, like order_items.title/unit_price_tiyn: if the
-- customer moves later, old orders still show where they were really sent.
--
-- ADD COLUMN ... DEFAULT <constant> is instant in PostgreSQL 11+: the default is kept in
-- the table's description, existing rows are NOT rewritten (no long lock on a big table).
ALTER TABLE orders
    ADD COLUMN delivery_method   TEXT   NOT NULL DEFAULT '',  -- '' = placed before delivery existed
    ADD COLUMN recipient_name    TEXT   NOT NULL DEFAULT '',
    ADD COLUMN phone             TEXT   NOT NULL DEFAULT '',  -- E.164: +77011234567
    ADD COLUMN city              TEXT   NOT NULL DEFAULT '',
    ADD COLUMN address           TEXT   NOT NULL DEFAULT '',  -- street/house/flat, or the pickup point
    ADD COLUMN delivery_comment  TEXT   NOT NULL DEFAULT '',
    ADD COLUMN delivery_fee_tiyn BIGINT NOT NULL DEFAULT 0;   -- already included in total_tiyn

-- The application checks all of this too; the database is the last line of defence
-- (a bug or a hand-written UPDATE can't store an order the courier can't deliver).
ALTER TABLE orders
    ADD CONSTRAINT orders_delivery_method_check CHECK (delivery_method IN ('', 'courier', 'pickup')),
    ADD CONSTRAINT orders_delivery_fee_check    CHECK (delivery_fee_tiyn >= 0),
    ADD CONSTRAINT orders_courier_address_check CHECK (delivery_method <> 'courier' OR (city <> '' AND address <> '')),
    ADD CONSTRAINT orders_delivery_phone_check  CHECK (delivery_method = '' OR phone <> '');

-- The admin finds an order by the customer's phone ("кто звонил?").
-- Partial: old orders without a phone are not in the index at all.
CREATE INDEX idx_orders_phone ON orders (phone) WHERE phone <> '';
