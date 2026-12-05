-- name: GetUserBYOKLLM :one
-- The account's own model endpoint, with the key still encrypted. NO ROWS means the account
-- has not set one.
SELECT user_id, base_url, model, api_key_enc, key_hint, updated_at
FROM user_byok_llm
WHERE user_id = $1;

-- name: UpsertUserBYOKLLM :exec
INSERT INTO user_byok_llm (user_id, base_url, model, api_key_enc, key_hint)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (user_id) DO UPDATE
SET base_url = EXCLUDED.base_url,
    model = EXCLUDED.model,
    api_key_enc = EXCLUDED.api_key_enc,
    key_hint = EXCLUDED.key_hint,
    updated_at = now();

-- name: DeleteUserBYOKLLM :exec
DELETE FROM user_byok_llm WHERE user_id = $1;
