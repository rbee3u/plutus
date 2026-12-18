---
status: accepted
---

# Single-coin short-hedge leverage

## Context

Holdings > Futures shows linear short positions beside the account's spot
balances, but account value and real leverage do not answer how much of a
short position the same coin's collateral can cover. Collateral factors are
account-specific, tiered by coin quantity or USD value, and change after
collection; a historical point cannot recover the factor that applied then
unless it was stored with every report.

## Decision

Unrealized PnL discloses one read-only ratio for an eligible short linear
perpetual in a supported unified account. The ratio is that position's short
notional divided by the same coin's collateral value plus the qualifying
short positions' unrealized PnL:

- `N = Σ |size| × mark price` over every qualifying short linear perpetual in
  the same account, same base asset, and same report.
- `Q = balance equity − balance unrealized PnL` for that coin and report; a
  successful report with no balance row for the coin has `Q = 0`.
- `C = Q × P × F` when `Q > 0`, `C = 0` when `Q = 0`, and `C = Q × P` when
  `Q < 0`. `P` is the report's adopted spot price, not a contract mark fallback;
  `F` is the account's effective collateral factor, already blended across the
  platform's quantity or value tiers.
- `D = C + Σ position unrealized PnL`, and the displayed ratio is `N / D`.

The supported accounts, USD-equivalent quote and settlement rule, linear
perpetual short scope, exact base-symbol matching, exclusion of long, inverse,
delivery and other accounts, and whole-group unknown handling are domain rules.
Filters, search, and paging never change the aggregation. A missing or stale
qualifying input makes the whole account+coin group unavailable rather than a
partial sum.

The adapter stores only the account's latest effective factor per account and
coin in `account_collateral_factors`, with the source report ID that produced
it. A successful report replaces the account's rows in the same transaction; a
failed report leaves them. The computed ratio is never stored. The service
reads the factor only when it belongs to the same report and account; an older
report therefore yields no factor instead of using a newer one.

History never presents the disclosure for a historical point, even when a
point happens to be the latest source report. The API may still carry the
result; History removes the underline and hover target so an old point cannot
suggest a historical factor exists.

## Consequences

- Old reports and History points do not reconstruct historical collateral
  factors. A future need for historical ratios requires storing factors per
  report, which this decision rejects for the current single display.
- Adapter collateral-rate reads are supplemental: a failed or malformed read
  leaves the factor absent and never fails the account report.
- Negative net coin equity is treated as a full-value liability, not discounted
  collateral. This is economically conservative for the displayed leverage and
  avoids inventing a negative-dollar discount policy.
- Per-report factor history and client-side calculation were considered and
  rejected: the former adds a growing table for a display-only value, while the
  latter would expose platform tier logic and report evidence to the browser.
