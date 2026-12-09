-- +goose Up
-- Loan positions are descriptive: balances carry their value. LTV and its
-- thresholds are platform-reported observations, never calculated columns.
CREATE TABLE loan_positions (
    portfolio_id BINARY(16) NOT NULL,
    report_id BINARY(16) NOT NULL,
    position_key VARCHAR(255) NOT NULL,
    ltv DECIMAL(65,30) NULL,
    margin_call_ltv DECIMAL(65,30) NULL,
    liquidation_ltv DECIMAL(65,30) NULL,
    assets_json JSON NOT NULL,
    PRIMARY KEY (portfolio_id, report_id, position_key),
    CONSTRAINT fk_loan_positions_report FOREIGN KEY (portfolio_id, report_id) REFERENCES account_reports (portfolio_id, id) ON DELETE RESTRICT,
    CONSTRAINT chk_loan_positions_position_key_bytes CHECK (OCTET_LENGTH(position_key) BETWEEN 1 AND 255),
    CONSTRAINT chk_loan_positions_ltv CHECK (ltv IS NULL OR ltv >= 0),
    CONSTRAINT chk_loan_positions_margin_call_ltv CHECK (margin_call_ltv IS NULL OR margin_call_ltv >= 0),
    CONSTRAINT chk_loan_positions_liquidation_ltv CHECK (liquidation_ltv IS NULL OR liquidation_ltv >= 0),
    CONSTRAINT chk_loan_positions_assets_object CHECK (JSON_TYPE(assets_json) = 'OBJECT')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- Existing identities gain the new selected account. New identities receive it
-- from the catalog; the NOT EXISTS keeps this safe on a replayed database.
INSERT INTO accounts (portfolio_id, id, identity_id, account_type, selected)
SELECT i.portfolio_id, UUID_TO_BIN(UUID()), i.id, 'loans', TRUE
FROM identities i
WHERE i.platform IN ('binance', 'okx')
  AND NOT EXISTS (
    SELECT 1 FROM accounts a
    WHERE a.portfolio_id = i.portfolio_id AND a.identity_id = i.id AND a.account_type = 'loans'
  );
