-- name: InsertLoanPosition :exec
INSERT INTO loan_positions (portfolio_id, report_id, position_key, ltv, margin_call_ltv, liquidation_ltv, assets_json)
VALUES (sqlc.arg(portfolio_id), sqlc.arg(report_id), sqlc.arg(position_key), sqlc.narg(ltv), sqlc.narg(margin_call_ltv), sqlc.narg(liquidation_ltv), sqlc.arg(assets_json));

-- name: ListLoanPositionsByReport :many
SELECT * FROM loan_positions WHERE portfolio_id = sqlc.arg(portfolio_id) AND report_id = sqlc.arg(report_id)
ORDER BY position_key;

-- name: ListLoanPositionsByCycle :many
SELECT sqlc.embed(p), cur.account_id, COALESCE(src.source_observed_at, src.collected_at) AS observed_at,
       a.identity_id, a.account_type, a.account_type AS account_name,
       i.platform, i.display_name AS identity_name
FROM account_reports cur
JOIN account_valuations v ON v.portfolio_id = cur.portfolio_id AND v.cycle_id = cur.cycle_id AND v.account_id = cur.account_id
JOIN account_reports src ON src.portfolio_id = cur.portfolio_id AND src.id = v.source_report_id
JOIN loan_positions p ON p.portfolio_id = src.portfolio_id AND p.report_id = src.id
JOIN accounts a ON a.portfolio_id = cur.portfolio_id AND a.id = cur.account_id
JOIN identities i ON i.portfolio_id = a.portfolio_id AND i.id = a.identity_id
WHERE cur.portfolio_id = sqlc.arg(portfolio_id) AND cur.cycle_id = sqlc.arg(cycle_id)
ORDER BY cur.account_id, p.position_key;
