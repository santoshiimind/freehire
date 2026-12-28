-- Model endpoints the operator sets from the admin dashboard, and what was spent through them.
-- At most one is active; with none, calls use the LLM_* environment settings as before. The
-- API key is stored encrypted (internal/platform/tokencrypt).
CREATE TABLE IF NOT EXISTS site_ai_keys (
    id           bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name         text        NOT NULL,
    base_url     text        NOT NULL,
    model        text        NOT NULL,
    api_key_enc  text        NOT NULL,
    key_hint     text        NOT NULL DEFAULT '',
    -- US dollars per million tokens, as the provider lists them; 0 leaves cost unestimated.
    input_price  double precision NOT NULL DEFAULT 0,
    output_price double precision NOT NULL DEFAULT 0,
    active       boolean     NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS site_ai_keys_one_active ON site_ai_keys (active) WHERE active;

-- One row per model call made on a site key. user_id is null for a visitor who is not signed
-- in. cost_usd is priced when the call is made, so later price changes do not rewrite it.
CREATE TABLE IF NOT EXISTS site_ai_calls (
    id            bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id       bigint      REFERENCES users (id) ON DELETE CASCADE,
    input_tokens  bigint      NOT NULL DEFAULT 0,
    output_tokens bigint      NOT NULL DEFAULT 0,
    cost_usd      double precision NOT NULL DEFAULT 0,
    -- False when the provider reported no token counts for the call.
    counted       boolean     NOT NULL DEFAULT true,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS site_ai_calls_created_at ON site_ai_calls (created_at);
CREATE INDEX IF NOT EXISTS site_ai_calls_user_id ON site_ai_calls (user_id);
