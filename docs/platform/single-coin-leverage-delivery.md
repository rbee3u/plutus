# Single-coin leverage delivery

This delivery adds the display-only single-coin short-hedge leverage disclosure
to Holdings > Futures and shares the position row with Overview and History.
History hides the disclosure. The account's latest effective collateral factor
is stored per account and coin; no computed ratio or factor history is stored.
See [ADR 0024](../adr/0024-single-coin-short-hedge-leverage.md).

## Recorded evidence

Three new live responses were recorded on 2026-12-18 UTC with read-only
credentials and reviewed before promotion. The Binance request sent only
`X-MBX-APIKEY`; the OKX and Bybit requests are public. One request was sent per
interface with no retry or additional page.

| Platform | Evidence                                                                                                           | Observed                                                                                                     |
| -------- | ------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------ |
| Binance  | [retail collateral rate](../../internal/platform/binance/evidence/sapi_v2_portfolio_retail_collateralRate.json)    | HTTP 200; 533 asset rows, each with one tier; BTC collateral rate 0.95 and cap 99999999999; key-only request |
| OKX      | [BTC discount rate](../../internal/platform/okx/evidence/api_v5_public_discount_rate_interest_free_quota.btc.json) | HTTP 200; 83 contiguous finite BTC tiers; last cap 2430 BTC at 0.8; `disCcyEq` matches the weighted blend    |
| Bybit    | [BTC collateral ratio](../../internal/platform/bybit/evidence/v5_spot_margin_trade_collateral.btc.json)            | HTTP 200; one 0.98 tier with empty `maxQty`                                                                  |

The Binance response retains all 533 rows and has no identity fields. The OKX
and Bybit responses are public and contain no identity fields. No secret or IP
pattern is present in the promoted files. The OKX 25 BTC row reports `disCcyEq`
24.4875, matching 20 × 0.98 + 5 × 0.9775, which confirms the weighted tier blend
used by the adapter.

No new Kraken endpoint is called for this feature. The reviewed 2026-10-01
unified balance snapshot already supplies the per-currency haircut.

## Independent synthetic results

The ordered gates passed on 2026-12-18:

`make format && make web && make build && make test && make lint`

All Go packages passed, 463 frontend tests passed, and lint reported zero
issues. `make build GOOS=linux GOARCH=amd64` also passed.

Feature-specific tests cover the weighted tier blend, account scope and symbol
eligibility, missing and malformed factors, latest-report persistence, the
zero-net-equity spot-price path, out-of-scope missing metadata, grouping across
shorts before filters, zero and negative denominators, and History suppression.
The platform synthetic fixtures remain separate from the recorded evidence.

## Agent runtime coverage

The fake-seeded `plutus_agent` instance on `127.0.0.1:8081` was exercised with
the latest build. The Positions API returned 28 rows: 21 computed disclosures
and 7 out-of-scope rows. The account report API returned the same value for a
sampled position. On the embedded SPA, Holdings > Futures rendered 21
disclosures, and hovering a computed row showed `Single-coin leverage 0.6837x`.
The session-started process was stopped and `:8081` was released. The human
`:8080` instance was not used.

## Not covered

- Exchange-app reconciliation of the displayed ratio on Binance, OKX, Bybit, or
  Kraken.
- Live multi-tier schedules: the Binance recording had one tier per observed
  asset, Bybit had one BTC tier, and OKX was recorded only for BTC.
- OKX holdings above the final 2430 BTC tier; the current adapter reports the
  factor as unavailable instead of extrapolating.
- Browser interaction with a historical account's hidden disclosure; History
  suppression is covered by component tests.
- Multi-currency rate-limit behavior and concurrent accounts on OKX and Bybit.
