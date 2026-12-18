-- +goose Up
-- One effective collateral factor per account and coin: the factor for the
-- account's latest successful report, never a per-report history. Report id
-- ties the row to that report so a historical point with another source report
-- reads no factor. The adapter blends the platform's quantity or value tiers
-- into the stored factor; unknown factors are absent, never zero.
CREATE TABLE account_collateral_factors (
    portfolio_id BINARY(16) NOT NULL,
    account_id BINARY(16) NOT NULL,
    asset_id BINARY(16) NOT NULL,
    report_id BINARY(16) NOT NULL,
    factor DECIMAL(65,30) NOT NULL,
    PRIMARY KEY (portfolio_id, account_id, asset_id),
    KEY idx_account_collateral_factors_account_report (portfolio_id, account_id, report_id),
    KEY idx_account_collateral_factors_report (portfolio_id, report_id),
    KEY idx_account_collateral_factors_asset (portfolio_id, asset_id),
    CONSTRAINT fk_account_collateral_factors_account FOREIGN KEY (portfolio_id, account_id) REFERENCES accounts (portfolio_id, id) ON DELETE RESTRICT,
    CONSTRAINT fk_account_collateral_factors_asset FOREIGN KEY (portfolio_id, asset_id) REFERENCES assets (portfolio_id, id) ON DELETE RESTRICT,
    CONSTRAINT fk_account_collateral_factors_report FOREIGN KEY (portfolio_id, account_id, report_id) REFERENCES account_reports (portfolio_id, account_id, id) ON DELETE RESTRICT,
    CONSTRAINT chk_account_collateral_factors_range CHECK (factor >= 0 AND factor <= 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- +goose Down
DROP TABLE account_collateral_factors;
