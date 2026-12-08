-- Average costs are user input keyed by one portfolio asset. Every statement
-- keys on portfolio_id, and a cleared value is a deleted row, never a zero.

-- name: ListExposureAverageCosts :many
SELECT canonical_asset_symbol, average_cost_usd
FROM exposure_average_costs
WHERE portfolio_id = sqlc.arg(portfolio_id);

-- name: UpsertExposureAverageCost :exec
INSERT INTO exposure_average_costs
    (portfolio_id, canonical_asset_symbol, average_cost_usd, created_at, updated_at)
VALUES (?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE average_cost_usd = VALUES(average_cost_usd),
    updated_at = VALUES(updated_at);

-- name: DeleteExposureAverageCost :execrows
DELETE FROM exposure_average_costs
WHERE portfolio_id = ? AND canonical_asset_symbol = ?;

-- name: DeletePortfolioExposureAverageCosts :execrows
DELETE FROM exposure_average_costs WHERE portfolio_id = ? LIMIT 1000;

-- A canonical symbol is valid for a portfolio when any catalog asset maps to it.
-- name: GetPortfolioCanonicalAsset :one
SELECT id FROM assets
WHERE portfolio_id = ? AND canonical_asset_symbol = ?
LIMIT 1;
