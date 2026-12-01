-- Risk settings are user-owned, so every statement keys on user_id alone.

-- name: GetRiskSettings :one
SELECT user_id, leverage_threshold, telegram_enabled, telegram_chat_id,
       telegram_token_ciphertext, telegram_token_nonce, telegram_token_key_version,
       telegram_token_set_at, version, created_at, updated_at
FROM risk_settings
WHERE user_id = sqlc.arg(user_id);

-- name: InsertRiskSettings :exec
INSERT INTO risk_settings (
    user_id, leverage_threshold, telegram_enabled, telegram_chat_id,
    telegram_token_ciphertext, telegram_token_nonce, telegram_token_key_version,
    telegram_token_set_at, version, created_at, updated_at
) VALUES (
    sqlc.arg(user_id), sqlc.arg(leverage_threshold), sqlc.arg(telegram_enabled),
    sqlc.narg(telegram_chat_id), sqlc.narg(telegram_token_ciphertext), sqlc.narg(telegram_token_nonce),
    sqlc.narg(telegram_token_key_version), sqlc.narg(telegram_token_set_at),
    sqlc.arg(version), sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: UpdateRiskSettings :execrows
UPDATE risk_settings
SET leverage_threshold = sqlc.arg(leverage_threshold),
    telegram_enabled = sqlc.arg(telegram_enabled),
    telegram_chat_id = sqlc.narg(telegram_chat_id),
    telegram_token_ciphertext = sqlc.narg(telegram_token_ciphertext),
    telegram_token_nonce = sqlc.narg(telegram_token_nonce),
    telegram_token_key_version = sqlc.narg(telegram_token_key_version),
    telegram_token_set_at = sqlc.narg(telegram_token_set_at),
    version = version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE user_id = sqlc.arg(user_id) AND version = sqlc.arg(version);
