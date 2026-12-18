-- +goose Up
-- A risk policy belongs to one portfolio: the eight thresholds move out of the
-- owner row into a portfolio row. The owner row keeps the two Telegram
-- channels, which stay one delivery configuration for every portfolio. Existing
-- saved thresholds are copied to every portfolio of that owner so the upgrade
-- does not change a rating; owners without a saved row keep the defaults.
CREATE TABLE portfolio_risk_thresholds (
    portfolio_id BINARY(16) NOT NULL,
    leverage_medium_threshold DECIMAL(8,2) NOT NULL DEFAULT 2,
    leverage_high_threshold DECIMAL(8,2) NOT NULL DEFAULT 3,
    mmr_medium_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.025,
    mmr_high_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.1,
    liquidation_distance_medium_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.5,
    liquidation_distance_high_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.2,
    ltv_medium_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.7,
    ltv_high_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.8,
    version BIGINT UNSIGNED NOT NULL,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (portfolio_id),
    CONSTRAINT chk_portfolio_risk_thresholds_leverage_medium CHECK (leverage_medium_threshold BETWEEN 0.1 AND 100),
    CONSTRAINT chk_portfolio_risk_thresholds_leverage_high CHECK (leverage_high_threshold BETWEEN 0.1 AND 100),
    CONSTRAINT chk_portfolio_risk_thresholds_mmr_medium CHECK (mmr_medium_threshold BETWEEN 0.0001 AND 10),
    CONSTRAINT chk_portfolio_risk_thresholds_mmr_high CHECK (mmr_high_threshold BETWEEN 0.0001 AND 10),
    CONSTRAINT chk_portfolio_risk_thresholds_liquidation_distance_medium CHECK (liquidation_distance_medium_threshold BETWEEN 0.0001 AND 10),
    CONSTRAINT chk_portfolio_risk_thresholds_liquidation_distance_high CHECK (liquidation_distance_high_threshold BETWEEN 0.0001 AND 10),
    CONSTRAINT chk_portfolio_risk_thresholds_ltv_medium CHECK (ltv_medium_threshold BETWEEN 0.0001 AND 10),
    CONSTRAINT chk_portfolio_risk_thresholds_ltv_high CHECK (ltv_high_threshold BETWEEN 0.0001 AND 10),
    CONSTRAINT chk_portfolio_risk_thresholds_version CHECK (version >= 1),
    CONSTRAINT fk_portfolio_risk_thresholds_portfolio FOREIGN KEY (portfolio_id) REFERENCES portfolios (id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

INSERT INTO portfolio_risk_thresholds (
    portfolio_id, leverage_medium_threshold, leverage_high_threshold,
    mmr_medium_threshold, mmr_high_threshold,
    liquidation_distance_medium_threshold, liquidation_distance_high_threshold,
    ltv_medium_threshold, ltv_high_threshold,
    version, created_at, updated_at
)
SELECT p.id,
       r.leverage_medium_threshold, r.leverage_high_threshold,
       r.mmr_medium_threshold, r.mmr_high_threshold,
       r.liquidation_distance_medium_threshold, r.liquidation_distance_high_threshold,
       r.ltv_medium_threshold, r.ltv_high_threshold,
       1, UTC_TIMESTAMP(6), UTC_TIMESTAMP(6)
FROM portfolios p
JOIN risk_settings r ON r.user_id = p.user_id;

ALTER TABLE risk_settings
    DROP CHECK chk_risk_settings_leverage_medium,
    DROP CHECK chk_risk_settings_leverage_high,
    DROP CHECK chk_risk_settings_mmr_medium,
    DROP CHECK chk_risk_settings_mmr_high,
    DROP CHECK chk_risk_settings_liquidation_distance_medium,
    DROP CHECK chk_risk_settings_liquidation_distance_high,
    DROP CHECK chk_risk_settings_ltv_medium,
    DROP CHECK chk_risk_settings_ltv_high;

ALTER TABLE risk_settings
    DROP COLUMN leverage_medium_threshold,
    DROP COLUMN leverage_high_threshold,
    DROP COLUMN mmr_medium_threshold,
    DROP COLUMN mmr_high_threshold,
    DROP COLUMN liquidation_distance_medium_threshold,
    DROP COLUMN liquidation_distance_high_threshold,
    DROP COLUMN ltv_medium_threshold,
    DROP COLUMN ltv_high_threshold;

-- +goose Down
-- Rolling back restores one owner-level threshold set with the documented
-- defaults because per-portfolio values cannot be merged without choosing one.
-- The Telegram channel columns and their constraints are left untouched.
ALTER TABLE risk_settings
    ADD COLUMN leverage_medium_threshold DECIMAL(8,2) NOT NULL DEFAULT 2,
    ADD COLUMN leverage_high_threshold DECIMAL(8,2) NOT NULL DEFAULT 3,
    ADD COLUMN mmr_medium_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.025,
    ADD COLUMN mmr_high_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.1,
    ADD COLUMN liquidation_distance_medium_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.5,
    ADD COLUMN liquidation_distance_high_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.2,
    ADD COLUMN ltv_medium_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.7,
    ADD COLUMN ltv_high_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.8;

ALTER TABLE risk_settings
    ADD CONSTRAINT chk_risk_settings_leverage_medium CHECK (leverage_medium_threshold BETWEEN 0.1 AND 100),
    ADD CONSTRAINT chk_risk_settings_leverage_high CHECK (leverage_high_threshold BETWEEN 0.1 AND 100),
    ADD CONSTRAINT chk_risk_settings_mmr_medium CHECK (mmr_medium_threshold BETWEEN 0.0001 AND 10),
    ADD CONSTRAINT chk_risk_settings_mmr_high CHECK (mmr_high_threshold BETWEEN 0.0001 AND 10),
    ADD CONSTRAINT chk_risk_settings_liquidation_distance_medium CHECK (liquidation_distance_medium_threshold BETWEEN 0.0001 AND 10),
    ADD CONSTRAINT chk_risk_settings_liquidation_distance_high CHECK (liquidation_distance_high_threshold BETWEEN 0.0001 AND 10),
    ADD CONSTRAINT chk_risk_settings_ltv_medium CHECK (ltv_medium_threshold BETWEEN 0.0001 AND 10),
    ADD CONSTRAINT chk_risk_settings_ltv_high CHECK (ltv_high_threshold BETWEEN 0.0001 AND 10);

DROP TABLE portfolio_risk_thresholds;
