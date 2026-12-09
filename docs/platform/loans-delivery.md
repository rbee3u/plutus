# Loans delivery report

This delivery adds platform-reported collateralized loan positions and LTV to
Holdings, Overview, and History, and corrects the Binance Earn amount for
pledged Flexible Loan collateral. Recorded responses from both platforms now
settle the balance shape; automated results remain separate from that evidence.

## Scope

- Binance Classic and Portfolio margin: Flexible Loan v2 orders
  (`/sapi/v2/loan/flexible/ongoing/orders`), optional collateral thresholds
  (`/sapi/v2/loan/flexible/collateral/data`), and the pledged collateral that a
  Simple Earn flexible position reports as `collateralAmount`.
- OKX Unified account: Flexible Loan orders
  (`/api/v5/finance/flexible-loan/loan-info`).
- A selected `loans` account, loan positions, reported LTV and thresholds, the
  Holdings > Loans table and summary, and the Loans section in account details.
- A populated-database upgrade that adds the selected account to existing
  Binance and OKX identities.
- No LTV calculation, aggregation, or comparison at delivery. Bybit Crypto Loan
  and Kraken remain outside this delivery.
  [ADR 0023](../adr/0023-liquidation-distance-and-loan-ltv.md) later added the
  loan-LTV risk level and alert.

## Recorded evidence

Recorded on 2026-12-09 with read-only keys, one request per interface, with no
retries and no additional pages.

| Platform | Evidence                                                                                                                                                        | Observed                                                                                                            |
| -------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------- |
| Binance  | [orders](../../internal/platform/binance/evidence/sapi_v2_loan_flexible_ongoing_orders.json)                                                                    | One order: 2.0000132 USDT debt, 0.1 BNB collateral, `currentLTV` 0.04510202                                         |
| Binance  | [collateral](../../internal/platform/binance/evidence/sapi_v2_loan_flexible_collateral_data.json)                                                               | 117 collateral coins; BNB `marginCallLTV` 0.85 and `liquidationLTV` 0.91                                            |
| Binance  | [Earn position](../../internal/platform/binance/evidence/sapi_v1_simple_earn_flexible_position.json)                                                            | Seven flexible products; BNB `totalAmount` 1.91009022 with `collateralAmount` 0.1                                   |
| Binance  | [Earn wallet](../../internal/platform/binance/evidence/sapi_v1_asset_wallet_balance.json)                                                                       | Earn 16032.01 USD; `totalAmount` sums to 15989.87 USD and the pledged collateral adds 44.32 USD                     |
| OKX      | [loan info](../../internal/platform/okx/evidence/api_v5_finance_flexible_loan_loan_info.json)                                                                   | One order: 2.00000732 USDT debt, 0.00005545 BTC collateral, `curLTV` 0.7768, margin call 0.8795, liquidation 0.9795 |
| OKX      | [funding](../../internal/platform/okx/evidence/api_v5_asset_balances.json), [valuation](../../internal/platform/okx/evidence/api_v5_asset_asset_valuation.json) | BTC `bal` 0.00094455 with zero frozen; the 46.52 USD funding valuation matches that balance, not the pledged 0.001  |

The recordings settle the balance shape, and one of them changed the
implementation:

- Binance reports pledged collateral separately: `totalAmount` excludes it while
  the Earn wallet valuation includes it. The Earn mapping now carries
  `totalAmount` plus `collateralAmount`, and the Loans account keeps the debt
  only.
- OKX moves pledged collateral out of the funding account into the loan order.
  The Loans account carries both sides and the funding account does not count
  the collateral again, which confirms the existing treatment.

Both platforms report LTV as debt over collateral value scoped to one order.
Binance divides 2.0000132 USDT by 0.1 BNB at about 443 USD per coin; OKX's
`curLTV` equals its own `loanNotionalUsd` over `collateralNotionalUsd`. The
values are not comparable across platforms because each uses its own collateral
basis.

## Independent synthetic results

| Check                                 | Result                                                                                                          |
| ------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| `go test ./internal/platform/binance` | Pass; debt-only loan, pledged Earn collateral, missing LTV, duplicate pair, signed replay for the new endpoints |
| `go test ./internal/platform/okx`     | Pass; two-sided loan, multi-asset order, missing LTV, malformed LTV, malformed threshold                        |
| `go test ./internal/infra/mysql`      | Pass; Loans migration and the backfill over a populated pre-loans database                                      |
| `go test ./internal/seed`             | Pass; seeded loans, reported LTV, platform order                                                                |
| `go test -count 1 ./...`              | Pass                                                                                                            |
| `npm --prefix web run test`           | Pass; loan table columns, formatting, unknown LTV, account detail, view-state key                               |
| `npm --prefix web run test:chromium`  | Pass; Loans columns, multi-asset rows, unknown LTV and issue, filter memory                                     |
| `npm --prefix web run typecheck`      | Pass                                                                                                            |
| `make lint`                           | Pass                                                                                                            |
| `make build GOOS=linux GOARCH=amd64`  | Pass; `dist/plutus-linux-amd64`                                                                                 |

## Agent-environment coverage

On `:8081` with the walkthrough seed and this build, Holdings > Loans showed two
positions, one per platform. The Binance row showed 16,250 USDT debt against 0.5
BTC at LTV 50%, margin call 75%, and liquidation 83%. The OKX row kept two loan
and two collateral assets on one row at LTV 52.43%, margin call 73.74%, and
liquidation 83.74%. The summary showed `2 platforms · Binance, OKX`, the
evaluated point and timezone, and the `How it works` disclosure, with no
healthy-state badges. The expanded Binance Loans account in Overview showed the
standard balances table with the USDT liability followed by the same loan table
without ownership columns. The API reported the list as complete and fresh, and
the browser console reported no error after sign-in. Filters were not exercised
beyond the default view.

The walkthrough Binance identity also models the recorded relationship: its
flexible Earn wallet holds the pledged 0.5 BTC and the Earn position discloses
`Pledged as loan collateral`, so the demo counts the collateral once and shows
the disclosure. Only the two walkthrough identities carry a loan; the other demo
identities keep a selected Loans account with a successful empty report.

## Not covered

- Live pagination (one order), multiple loan orders, and a duplicate
  collateral-loan pair.
- Exchange-app reconciliation of debt, collateral, LTV, and thresholds.
- Bybit Crypto Loan (Spot-trade permission) and Kraken (no reported LTV).
- VIP, institutional, fixed-term, and non-USDT loan products.
- Threshold changes over time and a malformed live `curLTV`.
- An OKX or Binance account whose collateral mix changes while a collection
  runs.
