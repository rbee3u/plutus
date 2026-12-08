-- +goose Up
-- One hand-entered average cost per portfolio asset. It is user input, not an
-- exchange fact: it never changes valuation, exposure, or totals, and it has no
-- history. An absent row means the asset has no average cost. The positive
-- check keeps the PnL formula defined; clearing deletes the row.
CREATE TABLE exposure_average_costs (
    portfolio_id BINARY(16) NOT NULL,
    canonical_asset_symbol VARCHAR(64) NOT NULL,
    average_cost_usd DECIMAL(65,30) NOT NULL,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (portfolio_id, canonical_asset_symbol),
    CONSTRAINT fk_exposure_average_costs_portfolio FOREIGN KEY (portfolio_id) REFERENCES portfolios (id) ON DELETE RESTRICT,
    CONSTRAINT chk_exposure_average_costs_positive CHECK (average_cost_usd > 0),
    CONSTRAINT chk_exposure_average_costs_symbol_bytes CHECK (OCTET_LENGTH(canonical_asset_symbol) BETWEEN 1 AND 64)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- +goose Down
-- A rollback drops user-entered estimates only; the previous schema has no
-- reader for this table and the costs can be re-entered.
DROP TABLE IF EXISTS exposure_average_costs;
