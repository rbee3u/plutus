-- +goose Up
-- Per-user risk settings. One row per user; an absent row means the defaults
-- (threshold 3, alerts off, nothing configured), so upgrading changes no
-- behavior until the owner saves. The bot token is write-only and sealed with
-- the instance master key, mirroring connection credentials. The threshold is
-- DECIMAL(8,2) so the schema itself enforces the two-decimal contract.
CREATE TABLE risk_settings (
    user_id BINARY(16) NOT NULL,
    leverage_threshold DECIMAL(8,2) NOT NULL DEFAULT 3,
    telegram_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    telegram_chat_id VARCHAR(64) NULL,
    telegram_token_ciphertext LONGBLOB NULL,
    telegram_token_nonce BINARY(12) NULL,
    telegram_token_key_version SMALLINT UNSIGNED NULL,
    telegram_token_set_at DATETIME(6) NULL,
    version BIGINT UNSIGNED NOT NULL,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (user_id),
    CONSTRAINT chk_risk_settings_threshold CHECK (leverage_threshold BETWEEN 0.1 AND 100),
    CONSTRAINT chk_risk_settings_enabled CHECK (telegram_enabled IN (0, 1)),
    CONSTRAINT chk_risk_settings_delivery CHECK (
        telegram_enabled = FALSE
        OR (
            telegram_chat_id IS NOT NULL
            AND OCTET_LENGTH(telegram_chat_id) BETWEEN 1 AND 64
            AND telegram_token_ciphertext IS NOT NULL
        )
    ),
    CONSTRAINT chk_risk_settings_token CHECK (
        (
            telegram_token_ciphertext IS NULL
            AND telegram_token_nonce IS NULL
            AND telegram_token_key_version IS NULL
            AND telegram_token_set_at IS NULL
        )
        OR (
            telegram_token_ciphertext IS NOT NULL
            AND telegram_token_nonce IS NOT NULL
            AND telegram_token_key_version IS NOT NULL
            AND telegram_token_key_version >= 1
            AND telegram_token_set_at IS NOT NULL
        )
    ),
    CONSTRAINT chk_risk_settings_version CHECK (version >= 1),
    CONSTRAINT fk_risk_settings_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- +goose Down
-- A rollback removes owner risk settings; the previous schema has no reader for
-- this table and the values can be re-entered under Risk > Config.
DROP TABLE IF EXISTS risk_settings;
