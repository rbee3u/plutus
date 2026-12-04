-- +goose Up
-- Two risk levels per metric and two independent Telegram channels. The old
-- single leverage threshold becomes the high threshold, and the old Telegram
-- settings become the critical channel, so an upgrade keeps the existing alert.
-- The medium threshold is backfilled below the stored high threshold. The schema
-- minimum for both leverage thresholds is 0.1, so a stored high threshold of 0.1
-- has no room for a lower medium value; that one stored high value is raised to
-- 0.11 so the pair stays valid and the owner still alerts at about 1x.
-- MySQL refuses to rename a column a CHECK still names, so drop the old checks
-- first and add per-setting replacements after the new columns exist.
ALTER TABLE risk_settings
    DROP CHECK chk_risk_settings_threshold,
    DROP CHECK chk_risk_settings_enabled,
    DROP CHECK chk_risk_settings_delivery,
    DROP CHECK chk_risk_settings_token;

ALTER TABLE risk_settings
    CHANGE COLUMN leverage_threshold leverage_high_threshold DECIMAL(8,2) NOT NULL DEFAULT 3,
    CHANGE COLUMN telegram_enabled critical_telegram_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    CHANGE COLUMN telegram_chat_id critical_telegram_chat_id VARCHAR(64) NULL,
    CHANGE COLUMN telegram_token_ciphertext critical_telegram_token_ciphertext LONGBLOB NULL,
    CHANGE COLUMN telegram_token_nonce critical_telegram_token_nonce BINARY(12) NULL,
    CHANGE COLUMN telegram_token_key_version critical_telegram_token_key_version SMALLINT UNSIGNED NULL,
    CHANGE COLUMN telegram_token_set_at critical_telegram_token_set_at DATETIME(6) NULL;

ALTER TABLE risk_settings
    ADD COLUMN leverage_medium_threshold DECIMAL(8,2) NOT NULL DEFAULT 2,
    ADD COLUMN mmr_medium_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.025,
    ADD COLUMN mmr_high_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.1,
    ADD COLUMN warning_telegram_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN warning_telegram_chat_id VARCHAR(64) NULL,
    ADD COLUMN warning_telegram_token_ciphertext LONGBLOB NULL,
    ADD COLUMN warning_telegram_token_nonce BINARY(12) NULL,
    ADD COLUMN warning_telegram_token_key_version SMALLINT UNSIGNED NULL,
    ADD COLUMN warning_telegram_token_set_at DATETIME(6) NULL;

-- The medium assignment reads the old high threshold because MySQL evaluates
-- SET assignments left to right; the high bump follows it.
UPDATE risk_settings
SET leverage_medium_threshold = CASE
    WHEN leverage_high_threshold <= 2 THEN GREATEST(leverage_high_threshold / 2, 0.1)
    ELSE 2
END,
    leverage_high_threshold = GREATEST(leverage_high_threshold, 0.11);

ALTER TABLE risk_settings
    ADD CONSTRAINT chk_risk_settings_leverage_medium CHECK (leverage_medium_threshold BETWEEN 0.1 AND 100),
    ADD CONSTRAINT chk_risk_settings_leverage_high CHECK (leverage_high_threshold BETWEEN 0.1 AND 100),
    ADD CONSTRAINT chk_risk_settings_mmr_medium CHECK (mmr_medium_threshold BETWEEN 0.0001 AND 10),
    ADD CONSTRAINT chk_risk_settings_mmr_high CHECK (mmr_high_threshold BETWEEN 0.0001 AND 10),
    ADD CONSTRAINT chk_risk_settings_critical_enabled CHECK (critical_telegram_enabled IN (0, 1)),
    ADD CONSTRAINT chk_risk_settings_warning_enabled CHECK (warning_telegram_enabled IN (0, 1)),
    ADD CONSTRAINT chk_risk_settings_critical_delivery CHECK (
        critical_telegram_enabled = FALSE
        OR (
            critical_telegram_chat_id IS NOT NULL
            AND OCTET_LENGTH(critical_telegram_chat_id) BETWEEN 1 AND 64
            AND critical_telegram_token_ciphertext IS NOT NULL
        )
    ),
    ADD CONSTRAINT chk_risk_settings_warning_delivery CHECK (
        warning_telegram_enabled = FALSE
        OR (
            warning_telegram_chat_id IS NOT NULL
            AND OCTET_LENGTH(warning_telegram_chat_id) BETWEEN 1 AND 64
            AND warning_telegram_token_ciphertext IS NOT NULL
        )
    ),
    ADD CONSTRAINT chk_risk_settings_critical_token CHECK (
        (
            critical_telegram_token_ciphertext IS NULL
            AND critical_telegram_token_nonce IS NULL
            AND critical_telegram_token_key_version IS NULL
            AND critical_telegram_token_set_at IS NULL
        )
        OR (
            critical_telegram_token_ciphertext IS NOT NULL
            AND critical_telegram_token_nonce IS NOT NULL
            AND critical_telegram_token_key_version IS NOT NULL
            AND critical_telegram_token_key_version >= 1
            AND critical_telegram_token_set_at IS NOT NULL
        )
    ),
    ADD CONSTRAINT chk_risk_settings_warning_token CHECK (
        (
            warning_telegram_token_ciphertext IS NULL
            AND warning_telegram_token_nonce IS NULL
            AND warning_telegram_token_key_version IS NULL
            AND warning_telegram_token_set_at IS NULL
        )
        OR (
            warning_telegram_token_ciphertext IS NOT NULL
            AND warning_telegram_token_nonce IS NOT NULL
            AND warning_telegram_token_key_version IS NOT NULL
            AND warning_telegram_token_key_version >= 1
            AND warning_telegram_token_set_at IS NOT NULL
        )
    );

-- +goose Down
-- Rolling back restores the single threshold and Telegram setting. The medium
-- thresholds and the warning channel are dropped. A stored 0.1 high threshold
-- raised to 0.11 by the upgrade is not lowered again.
ALTER TABLE risk_settings
    DROP CHECK chk_risk_settings_warning_token,
    DROP CHECK chk_risk_settings_critical_token,
    DROP CHECK chk_risk_settings_warning_delivery,
    DROP CHECK chk_risk_settings_critical_delivery,
    DROP CHECK chk_risk_settings_warning_enabled,
    DROP CHECK chk_risk_settings_critical_enabled,
    DROP CHECK chk_risk_settings_mmr_high,
    DROP CHECK chk_risk_settings_mmr_medium,
    DROP CHECK chk_risk_settings_leverage_high,
    DROP CHECK chk_risk_settings_leverage_medium;

ALTER TABLE risk_settings
    DROP COLUMN warning_telegram_token_set_at,
    DROP COLUMN warning_telegram_token_key_version,
    DROP COLUMN warning_telegram_token_nonce,
    DROP COLUMN warning_telegram_token_ciphertext,
    DROP COLUMN warning_telegram_chat_id,
    DROP COLUMN warning_telegram_enabled,
    DROP COLUMN mmr_high_threshold,
    DROP COLUMN mmr_medium_threshold,
    DROP COLUMN leverage_medium_threshold,
    CHANGE COLUMN leverage_high_threshold leverage_threshold DECIMAL(8,2) NOT NULL DEFAULT 3,
    CHANGE COLUMN critical_telegram_enabled telegram_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    CHANGE COLUMN critical_telegram_chat_id telegram_chat_id VARCHAR(64) NULL,
    CHANGE COLUMN critical_telegram_token_ciphertext telegram_token_ciphertext LONGBLOB NULL,
    CHANGE COLUMN critical_telegram_token_nonce telegram_token_nonce BINARY(12) NULL,
    CHANGE COLUMN critical_telegram_token_key_version telegram_token_key_version SMALLINT UNSIGNED NULL,
    CHANGE COLUMN critical_telegram_token_set_at telegram_token_set_at DATETIME(6) NULL;

ALTER TABLE risk_settings
    ADD CONSTRAINT chk_risk_settings_threshold CHECK (leverage_threshold BETWEEN 0.1 AND 100),
    ADD CONSTRAINT chk_risk_settings_enabled CHECK (telegram_enabled IN (0, 1)),
    ADD CONSTRAINT chk_risk_settings_delivery CHECK (
        telegram_enabled = FALSE
        OR (
            telegram_chat_id IS NOT NULL
            AND OCTET_LENGTH(telegram_chat_id) BETWEEN 1 AND 64
            AND telegram_token_ciphertext IS NOT NULL
        )
    ),
    ADD CONSTRAINT chk_risk_settings_token CHECK (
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
    );
