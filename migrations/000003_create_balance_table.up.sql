CREATE TABLE balances (
    "user_id"   BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    "current"   NUMERIC(12,2) NOT NULL DEFAULT 0,
    "withdrawn" NUMERIC(12,2) NOT NULL DEFAULT 0,
    CONSTRAINT balances_current_non_negative CHECK (current >= 0),
    CONSTRAINT balances_withdrawn_non_negative CHECK (withdrawn >= 0)
);

CREATE TABLE withdrawals (
    "id"           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    "user_id"      BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    "order_number" TEXT NOT NULL UNIQUE,
    "sum"          NUMERIC(12,2) NOT NULL,
    "processed_at" TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT withdrawals_sum_positive CHECK (sum > 0)
);

CREATE INDEX withdrawals_user_id_processed_at_idx ON withdrawals (user_id, processed_at DESC);