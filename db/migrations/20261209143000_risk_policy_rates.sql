-- +goose Up
-- Two more risk metrics: the gap between Mark and the platform-reported
-- liquidation price, and the platform-reported loan LTV. Both are ratios in
-- the same 0.0001 to 10 range as the maintenance margin ratio. Existing rows
-- keep the documented defaults, so the "absent row means defaults" contract
-- still holds and no backfill is needed. Pair ordering stays service-owned,
-- like the leverage and MMR pairs.
ALTER TABLE risk_settings
    ADD COLUMN liquidation_distance_medium_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.5,
    ADD COLUMN liquidation_distance_high_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.2,
    ADD COLUMN ltv_medium_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.7,
    ADD COLUMN ltv_high_threshold DECIMAL(9,4) NOT NULL DEFAULT 0.8;

ALTER TABLE risk_settings
    ADD CONSTRAINT chk_risk_settings_liquidation_distance_medium CHECK (liquidation_distance_medium_threshold BETWEEN 0.0001 AND 10),
    ADD CONSTRAINT chk_risk_settings_liquidation_distance_high CHECK (liquidation_distance_high_threshold BETWEEN 0.0001 AND 10),
    ADD CONSTRAINT chk_risk_settings_ltv_medium CHECK (ltv_medium_threshold BETWEEN 0.0001 AND 10),
    ADD CONSTRAINT chk_risk_settings_ltv_high CHECK (ltv_high_threshold BETWEEN 0.0001 AND 10);

-- +goose Down
ALTER TABLE risk_settings
    DROP CHECK chk_risk_settings_ltv_high,
    DROP CHECK chk_risk_settings_ltv_medium,
    DROP CHECK chk_risk_settings_liquidation_distance_high,
    DROP CHECK chk_risk_settings_liquidation_distance_medium;

ALTER TABLE risk_settings
    DROP COLUMN ltv_high_threshold,
    DROP COLUMN ltv_medium_threshold,
    DROP COLUMN liquidation_distance_high_threshold,
    DROP COLUMN liquidation_distance_medium_threshold;
