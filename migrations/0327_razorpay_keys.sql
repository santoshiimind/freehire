-- Razorpay keys the operator sets from the admin dashboard, one set per mode. At most one is
-- switched on; with none, the RAZORPAY_* environment settings apply. Both secrets are stored
-- encrypted (internal/platform/tokencrypt).
CREATE TABLE IF NOT EXISTS razorpay_keys (
    mode               text        PRIMARY KEY CHECK (mode IN ('test', 'live')),
    key_id             text        NOT NULL,
    key_secret_enc     text        NOT NULL,
    webhook_secret_enc text        NOT NULL DEFAULT '',
    active             boolean     NOT NULL DEFAULT false,
    updated_by         bigint      REFERENCES users (id) ON DELETE SET NULL,
    updated_at         timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS razorpay_keys_one_active ON razorpay_keys (active) WHERE active;
CREATE INDEX IF NOT EXISTS razorpay_keys_updated_by ON razorpay_keys (updated_by);
