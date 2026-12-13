-- Razorpay payments: one row per order created at checkout. The row is what makes fulfilment
-- idempotent: the browser callback and the webhook both try to credit the same order, and
-- only the first one to flip status to 'paid' extends the user's Pro.
CREATE TABLE IF NOT EXISTS razorpay_payments (
    order_id     text        PRIMARY KEY,
    user_id      bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    plan_interval text       NOT NULL CHECK (plan_interval IN ('month', 'year')),
    amount_paise integer     NOT NULL CHECK (amount_paise > 0),
    status       text        NOT NULL DEFAULT 'created' CHECK (status IN ('created', 'paid')),
    payment_id   text,
    created_at   timestamptz NOT NULL DEFAULT now(),
    paid_at      timestamptz
);

CREATE INDEX IF NOT EXISTS razorpay_payments_user_idx ON razorpay_payments (user_id, created_at DESC);
