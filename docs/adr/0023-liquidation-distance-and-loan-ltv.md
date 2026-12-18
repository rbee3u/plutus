---
status: accepted
---

# Liquidation distance and loan LTV in the risk policy

[ADR 0020](./0020-three-risk-levels.md) deferred liquidation-distance and
borrow-LTV metrics because the data was not collected. Liquidation price is now
a retained platform-reported position measure, and Binance and OKX loan
positions now carry a reported LTV
([ADR 0022](./0022-loans-and-reported-ltv.md)). The owner asked for both to rate
accounts and to alert on the same two channels, with editable thresholds.

## Decision

The rating gains two metrics beside real leverage and the maintenance margin
ratio. Liquidation distance is the gap between a position's reported liquidation
price and its Mark, divided by Mark. A position at or past its reported price on
the losing side — a long whose liquidation price is at or above Mark, or a short
at or below it — has no distance left: it rates `HIGH` with a zero distance
however far past Mark the price moved. Otherwise the absolute gap is compared at
or below: `MEDIUM` at or below the medium threshold, `HIGH` at or below the high
one, and `NORMAL` otherwise. The account value is the smallest known distance
across its positions. A position without a positive Mark and a positive reported
liquidation price does not participate, and the closest position names the
factor. An unknown position side keeps the absolute gap, so a missing direction
cannot invent a crossing. Cross and portfolio margin report an account- or
risk-unit-level estimate, so the value is a reported gap, not a prediction; the
owner accepted occasional false `HIGH` readings from that estimate to avoid
missing a crossing.

Loan LTV is the platform-reported current LTV of a loan position, compared at or
above: `MEDIUM` at or above the medium threshold and `HIGH` at or above the high
one. The rating applies to selected `loans` accounts on Binance Flexible Loan
and OKX Flexible Loan. The account value is the highest known LTV across its
loan positions, and that position names the factor. A missing LTV does not
participate; a successful empty loan report rates the account `NORMAL`. The
portfolio's pair is shared across platforms, but it is not a comparison of
collateral bases: each reported LTV keeps its platform meaning, and no sum,
average, or portfolio LTV exists.

Both metrics fit the existing three levels, two channels, adjusted-equity rule,
stale-value rule, and factor model. A factor may name the position it read
(`reference`), which the Overview and Telegram messages display. Thresholds are
ratios: distance accepts 0.0001 to 10 with four decimals and defaults to 0.5 and
0.2, with the medium threshold strictly above the high one; LTV accepts the same
range and defaults to 0.7 and 0.8, with the medium threshold strictly below the
high one. Unknown or failed reads never rate. A failed position read leaves
distance unknown while the maintenance margin ratio and adjusted equity still
rate, and a failed loan read leaves LTV unknown.

## Consequences

- Accounts around 2x real leverage begin to show `MEDIUM` from the default
  distance threshold without the owner acting, because a 50% gap is the default
  medium line. The warning channel sends only after it is enabled.
- `loans` accounts gain a risk level and badge they did not have. A missing LTV
  is named in the read-side disclosure instead of silently normal.
- A per-position reported liquidation price is an estimate under cross and
  portfolio margin and can move with the rest of the account. The rating does
  not model shared collateral or liquidation order, so an estimate at or past
  Mark can rate `HIGH` while the exchange does not treat the position as
  liquidated. That false positive is accepted: a missed crossing is worse.
- The configuration API adds two required metric groups and the factor gains an
  optional `reference`. Both follow ADR 0020's no-compatibility-layer choice.

## Alternatives

Using only isolated positions would skip most accounts and hide cross-margin
risk. Treating a missing liquidation price as zero distance would invent a
liquidation; only a reported crossing is clamped, and only when the side is
known. Using the platform's own margin-call or liquidation LTV as the threshold
would remove the portfolio's thresholds and mix platform bases. Rating each loan
position separately would duplicate one account in alerts; the account level
with the highest reported position keeps one row per account. A portfolio-level
LTV would need a common collateral basis the platforms do not provide.

[Domain rules](../domain-rules.md#account-risk-levels) own rating behavior,
[presentation](../presentation.md#risk-configuration) owns display,
[glossary](../../GLOSSARY.md) owns terms, and
[ADR 0020](./0020-three-risk-levels.md) owns the level and channel model.
