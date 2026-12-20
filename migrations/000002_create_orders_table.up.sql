CREATE TABLE orders (
    "id"           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    "user_id"      BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    "order_number" TEXT NOT NULL UNIQUE,
    "upload_time"  TIMESTAMPTZ NOT NULL DEFAULT now(),
    "status"       TEXT NOT NULL DEFAULT 'NEW',
    "accrual"      NUMERIC(12,2),
    CONSTRAINT orders_order_number_not_blank CHECK (btrim(order_number) <> ''),
    CONSTRAINT orders_status_valid CHECK (status IN ('NEW', 'PROCESSING', 'INVALID', 'PROCESSED'))
);

CREATE INDEX orders_user_id_upload_time_idx ON orders (user_id, upload_time DESC);
CREATE INDEX orders_pending_idx ON orders (status) WHERE status IN ('NEW', 'PROCESSING');