-- Risk settings are user-owned, so every statement keys on user_id alone.

-- name: GetRiskSettings :one
SELECT user_id, leverage_medium_threshold, leverage_high_threshold,
       mmr_medium_threshold, mmr_high_threshold,
       liquidation_distance_medium_threshold, liquidation_distance_high_threshold,
       ltv_medium_threshold, ltv_high_threshold,
       warning_telegram_enabled, warning_telegram_chat_id,
       warning_telegram_token_ciphertext, warning_telegram_token_nonce,
       warning_telegram_token_key_version, warning_telegram_token_set_at,
       critical_telegram_enabled, critical_telegram_chat_id,
       critical_telegram_token_ciphertext, critical_telegram_token_nonce,
       critical_telegram_token_key_version, critical_telegram_token_set_at,
       version, created_at, updated_at
FROM risk_settings
WHERE user_id = sqlc.arg(user_id);

-- name: InsertRiskSettings :exec
INSERT INTO risk_settings (
    user_id, leverage_medium_threshold, leverage_high_threshold,
    mmr_medium_threshold, mmr_high_threshold,
    liquidation_distance_medium_threshold, liquidation_distance_high_threshold,
    ltv_medium_threshold, ltv_high_threshold,
    warning_telegram_enabled, warning_telegram_chat_id,
    warning_telegram_token_ciphertext, warning_telegram_token_nonce,
    warning_telegram_token_key_version, warning_telegram_token_set_at,
    critical_telegram_enabled, critical_telegram_chat_id,
    critical_telegram_token_ciphertext, critical_telegram_token_nonce,
    critical_telegram_token_key_version, critical_telegram_token_set_at,
    version, created_at, updated_at
) VALUES (
    sqlc.arg(user_id), sqlc.arg(leverage_medium_threshold), sqlc.arg(leverage_high_threshold),
    sqlc.arg(mmr_medium_threshold), sqlc.arg(mmr_high_threshold),
    sqlc.arg(liquidation_distance_medium_threshold), sqlc.arg(liquidation_distance_high_threshold),
    sqlc.arg(ltv_medium_threshold), sqlc.arg(ltv_high_threshold),
    sqlc.arg(warning_telegram_enabled), sqlc.narg(warning_telegram_chat_id),
    sqlc.narg(warning_telegram_token_ciphertext), sqlc.narg(warning_telegram_token_nonce),
    sqlc.narg(warning_telegram_token_key_version), sqlc.narg(warning_telegram_token_set_at),
    sqlc.arg(critical_telegram_enabled), sqlc.narg(critical_telegram_chat_id),
    sqlc.narg(critical_telegram_token_ciphertext), sqlc.narg(critical_telegram_token_nonce),
    sqlc.narg(critical_telegram_token_key_version), sqlc.narg(critical_telegram_token_set_at),
    sqlc.arg(version), sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: UpdateRiskSettings :execrows
UPDATE risk_settings
SET leverage_medium_threshold = sqlc.arg(leverage_medium_threshold),
    leverage_high_threshold = sqlc.arg(leverage_high_threshold),
    mmr_medium_threshold = sqlc.arg(mmr_medium_threshold),
    mmr_high_threshold = sqlc.arg(mmr_high_threshold),
    liquidation_distance_medium_threshold = sqlc.arg(liquidation_distance_medium_threshold),
    liquidation_distance_high_threshold = sqlc.arg(liquidation_distance_high_threshold),
    ltv_medium_threshold = sqlc.arg(ltv_medium_threshold),
    ltv_high_threshold = sqlc.arg(ltv_high_threshold),
    warning_telegram_enabled = sqlc.arg(warning_telegram_enabled),
    warning_telegram_chat_id = sqlc.narg(warning_telegram_chat_id),
    warning_telegram_token_ciphertext = sqlc.narg(warning_telegram_token_ciphertext),
    warning_telegram_token_nonce = sqlc.narg(warning_telegram_token_nonce),
    warning_telegram_token_key_version = sqlc.narg(warning_telegram_token_key_version),
    warning_telegram_token_set_at = sqlc.narg(warning_telegram_token_set_at),
    critical_telegram_enabled = sqlc.arg(critical_telegram_enabled),
    critical_telegram_chat_id = sqlc.narg(critical_telegram_chat_id),
    critical_telegram_token_ciphertext = sqlc.narg(critical_telegram_token_ciphertext),
    critical_telegram_token_nonce = sqlc.narg(critical_telegram_token_nonce),
    critical_telegram_token_key_version = sqlc.narg(critical_telegram_token_key_version),
    critical_telegram_token_set_at = sqlc.narg(critical_telegram_token_set_at),
    version = version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE user_id = sqlc.arg(user_id) AND version = sqlc.arg(version);
