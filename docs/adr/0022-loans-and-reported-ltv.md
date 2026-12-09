---
status: accepted
---

# Loans and platform-reported LTV

Binance and OKX report a current LTV for their collateralized loan products. The
portfolio showed the loan debt as an ordinary liability but did not collect the
loan orders, so it could not show collateral, thresholds, or LTV. Adding LTV as
a calculated ratio would mix platform collateral bases, and treating margin
levels or Bybit's deprecated `accountLTV` as LTV would change the measure's
meaning. [ADR 0020](./0020-three-risk-levels.md) left borrow-LTV metrics outside
the rating because the data was not collected; this record supplies the data and
[ADR 0023](./0023-liquidation-distance-and-loan-ltv.md) owns the rating.

## Decision

A `loans` account type sits beside Earn and Dual investment. It is selected by
default for new identities and added to existing Binance and OKX identities by
an append-only migration. Each loan position carries the platform's loan and
collateral assets, current LTV, and optional margin-call and liquidation LTVs.
LTV is passed through exactly as reported. Plutus does not calculate, convert,
sum, or average it, and the UI has no USD loan total.
[ADR 0023](./0023-liquidation-distance-and-loan-ltv.md) owns its threshold
comparison and the highest-value selection within one loans account.

The platform mapping owns the balance shape. Binance Flexible Loan collateral is
pledged from Simple Earn, whose flexible position reports it as
`collateralAmount` separately from `totalAmount`; the Earn account carries the
sum and the Loans account carries only the debt. OKX collateral leaves the
funding account for the loan order, so the Loans account carries both sides.
Neither treatment adds value twice. Loan positions never add value; balances do.
Recorded Flexible Loan responses from 2026-12-09 confirmed both treatments; see
the [delivery report](../platform/loans-delivery.md).

Only platform-reported loan products are collected: Binance Flexible Loan v2 and
OKX Flexible Loan. Margin and unified-account borrowings stay in their existing
liability rows without an LTV. Bybit Crypto Loan is deferred because its read
endpoint requires Spot-trade permission, and Kraken publishes no LTV. VIP,
institutional, and fixed-term products are outside this scope.

A missing LTV is unknown, not zero: the position remains, receives a display
issue, and shows `—`. A malformed present LTV fails normalization. Thresholds
are optional metadata. Successful empty reports remove positions and rate their
loans account `NORMAL`; failed reads retain compatible stale positions and their
reported values. Historical reads use the point's stored values. Loans rating
belongs to ADR 0023 and never changes another account's level.

## Consequences

- Binance and OKX gain a new selected account and a database migration. Existing
  identities enter the Loans account at the next collection, producing a normal
  boundary event.
- The Loans tab is a count summary and a position table; balances and LTV are
  separate facts. This avoids implying a comparable portfolio-wide loan total.
- Binance's debt-only account can show a negative value while its collateral is
  in Earn. The account-detail balance table and the loan position table together
  disclose the two sides without a bespoke warning. A pledged amount is counted
  by the Earn account, which must be selected; deselecting Earn while keeping
  Loans understates the collateral.
- Bybit support requires a credential-permission exception; Kraken needs a
  future platform-reported LTV that does not exist today.
- Synthetic fixtures and replay tests are independent of exchange-app
  validation. The product remains unvalidated until recorded evidence and
  reconciliation exist.
