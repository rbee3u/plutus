-- Risk thresholds are portfolio-owned. An absent row means the documented
-- defaults, so only the first save inserts a row.

-- name: GetPortfolioRiskThresholds :one
SELECT portfolio_id, leverage_medium_threshold, leverage_high_threshold,
       mmr_medium_threshold, mmr_high_threshold,
       liquidation_distance_medium_threshold, liquidation_distance_high_threshold,
       ltv_medium_threshold, ltv_high_threshold,
       version, created_at, updated_at
FROM portfolio_risk_thresholds
WHERE portfolio_id = sqlc.arg(portfolio_id);

-- name: InsertPortfolioRiskThresholds :exec
INSERT INTO portfolio_risk_thresholds (
    portfolio_id, leverage_medium_threshold, leverage_high_threshold,
    mmr_medium_threshold, mmr_high_threshold,
    liquidation_distance_medium_threshold, liquidation_distance_high_threshold,
    ltv_medium_threshold, ltv_high_threshold,
    version, created_at, updated_at
) VALUES (
    sqlc.arg(portfolio_id),
    sqlc.arg(leverage_medium_threshold), sqlc.arg(leverage_high_threshold),
    sqlc.arg(mmr_medium_threshold), sqlc.arg(mmr_high_threshold),
    sqlc.arg(liquidation_distance_medium_threshold), sqlc.arg(liquidation_distance_high_threshold),
    sqlc.arg(ltv_medium_threshold), sqlc.arg(ltv_high_threshold),
    sqlc.arg(version), sqlc.arg(created_at), sqlc.arg(updated_at)
);

-- name: UpdatePortfolioRiskThresholds :execrows
UPDATE portfolio_risk_thresholds
SET leverage_medium_threshold = sqlc.arg(leverage_medium_threshold),
    leverage_high_threshold = sqlc.arg(leverage_high_threshold),
    mmr_medium_threshold = sqlc.arg(mmr_medium_threshold),
    mmr_high_threshold = sqlc.arg(mmr_high_threshold),
    liquidation_distance_medium_threshold = sqlc.arg(liquidation_distance_medium_threshold),
    liquidation_distance_high_threshold = sqlc.arg(liquidation_distance_high_threshold),
    ltv_medium_threshold = sqlc.arg(ltv_medium_threshold),
    ltv_high_threshold = sqlc.arg(ltv_high_threshold),
    version = version + 1,
    updated_at = sqlc.arg(updated_at)
WHERE portfolio_id = sqlc.arg(portfolio_id) AND version = sqlc.arg(version);
