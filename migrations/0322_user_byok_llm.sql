-- Bring-your-own-key: one OpenAI-compatible endpoint per account, set from the account
-- settings page. The API key is stored encrypted (internal/platform/tokencrypt); the
-- plaintext never reaches the database, the API responses or the logs. No row means the
-- account has no key of its own.
CREATE TABLE IF NOT EXISTS user_byok_llm (
    user_id     bigint      PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    base_url    text        NOT NULL,
    model       text        NOT NULL,
    api_key_enc text        NOT NULL,
    -- The last four characters of the key, so the page can show "ending 1234" without
    -- decrypting anything.
    key_hint    text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
