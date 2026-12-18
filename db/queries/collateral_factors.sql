-- name: DeleteAccountCollateralFactors :exec
DELETE FROM account_collateral_factors WHERE portfolio_id = sqlc.arg(portfolio_id) AND account_id = sqlc.arg(account_id);

-- name: InsertAccountCollateralFactor :exec
INSERT INTO account_collateral_factors (portfolio_id, account_id, asset_id, report_id, factor)
VALUES (sqlc.arg(portfolio_id), sqlc.arg(account_id), sqlc.arg(asset_id), sqlc.arg(report_id), sqlc.arg(factor));

-- name: ListAccountCollateralFactorsByReports :many
SELECT account_id, asset_id, report_id, factor
FROM account_collateral_factors
WHERE portfolio_id = sqlc.arg(portfolio_id) AND report_id IN (sqlc.slice('report_ids'));
