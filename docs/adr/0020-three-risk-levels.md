---
status: accepted
---

# Three risk levels and two alert channels

The owner could set one high-leverage threshold and one Telegram target
([ADR 0019](./0019-owner-risk-configuration.md)). A single threshold cannot
separate "watch this" from "act now", and the maintenance margin ratio — the
measure closest to liquidation — never alerted. The owner asked for three
account risk levels, two alert levels, and separate delivery per alert level.
Portfolios can hold different risk appetites, so thresholds must vary by
portfolio while the Telegram channels remain one user-level delivery concern.

## Decision

A supported account at a valuation point is rated `NORMAL`, `MEDIUM`, or `HIGH`
when a metric is known, an adjusted-equity rule applies, or a known empty
position set confirms zero equity and no exposure; otherwise it is unrated. The
rating uses real leverage (absolute position notional ÷ adjusted equity) and the
maintenance margin ratio (maintenance margin requirement ÷ adjusted equity, or a
platform-reported rate with that meaning).
[ADR 0023](./0023-liquidation-distance-and-loan-ltv.md) adds liquidation
distance and loan LTV on the same levels. Each metric has a medium and a high
threshold; the account takes the worse level. Negative adjusted equity is `HIGH`
immediately, because the ratios are undefined there and the account is past
liquidation. A zero-equity account with a known positive position notional is
`HIGH` for the same reason. A known empty zero-equity account is `NORMAL` while
no metric reaches a threshold: it has no exposure and no liability, so the rule
must not turn an empty wallet into a critical alert.

Each portfolio has its own threshold pair for every metric. Leverage thresholds
accept 0.1 to 100 with two decimals and default to 2 and 3; maintenance margin
ratio thresholds accept 0.0001 to 10 with four decimals and default to 0.025 and
0.1. The medium threshold must stay strictly below the high threshold. Binance
classic USDⓈ-M futures in both asset modes and Kraken's separate Multi-M wallet
join the rated scopes. Binance classic COIN-M reports no account-level equity or
maintenance margin, and classic spot cross-margin and isolated-margin wallets
report no maintenance margin requirement, so all three stay outside the rating
rather than being approximated. The stale-value and unknown-value rules are
unchanged. An account with a report is _not rated_ only when it has no known
metric, no adjusted-equity rule, and no confirmed empty zero-equity state; it
then carries no level, never alerts, and is named in a read-side disclosure. A
confirmed empty zero-equity account is rated `NORMAL` without a metric.

`MEDIUM` is delivered only to a warning channel and `HIGH` only to a critical
channel. The channels are independent, user-owned, and shared by every
portfolio; they may use the same bot token and chat ID, and each has its own
enable switch, write-only sealed token, chat ID, and delivery test. Alerts
repeat after every completed cycle while a level holds;
[ADR 0016](./0016-telegram-risk-alerts.md)'s no-dedup, no-delivery-state, and
best-effort trade-offs are unchanged. A channel sends one or more messages per
portfolio per cycle when the account list is long; each lists the accounts at
that level and the level and threshold each factor reached.

The Overview read returns each account's `riskLevel` and the known `riskFactors`
at `MEDIUM` or `HIGH`, so the warning and the Telegram alert share one
server-side predicate. Point-detail reads keep real leverage for display and
leave the level empty because History presents no current warning.

## Consequences

- An upgrade keeps the stored threshold as the high leverage threshold and
  backfills the medium threshold (2, or half a lower stored value; a stored 0.1
  high threshold becomes 0.11 with medium 0.1, because the schema minimum leaves
  no lower medium value); the old Telegram settings become the critical channel,
  and the warning channel starts off. Accounts at or above the backfilled medium
  threshold begin showing `MEDIUM` in Overview without the owner acting; the
  warning channel sends nothing until it is enabled, while `HIGH` alerts
  continue to the old chat through the critical channel.
- A negative adjusted equity now alerts as `HIGH` immediately, even though no
  ratio can be shown. Zero equity with a known positive position notional is
  also `HIGH`; a known empty zero-equity account stays `NORMAL` unless its
  maintenance margin ratio reaches a threshold. This is a report of a state
  already past the liquidation line, not a prediction.
- Classic Binance USDⓈ-M (both asset modes) and Kraken's separate Multi-M join
  the rated scopes. Classic COIN-M, spot cross margin, and isolated margin do
  not expose an account-level maintenance margin requirement and remain outside
  the rating rather than being approximated.
- Thresholds are portfolio-owned, so each portfolio can hold a different risk
  appetite. Alert channels stay user-owned, so one bot token and chat ID cover
  every portfolio; changing a channel affects every portfolio.
- Two channels can use the same bot and chat, but the token is entered per
  channel. Changing a shared token means replacing it twice.
- Thresholds and alert channels are separate configuration resources with
  independent edit versions. The configuration API and the Overview account
  fields are breaking changes; there is no compatibility layer.
- The rating is not a margin call, liquidation prediction, or delivery
  guarantee. Options remain uncollected and can hide exposure.

## Alternatives

Keeping one threshold and deriving `MEDIUM` from a fraction of it would hide the
policy and could not express the maintenance margin ratio. Per-portfolio alert
channels would duplicate tokens and split one delivery configuration;
per-account thresholds would split a portfolio's risk appetite further than the
owner's portfolio boundary. Sending `HIGH` to both channels would duplicate
messages whenever the owner uses one group for both. Change-only notifications
with recovery messages need per-account delivery state and were deferred.

[Domain rules](../domain-rules.md#account-risk-levels) own rating and delivery
behavior, [presentation](../presentation.md#risk-configuration) owns display,
[development](../development.md#telegram-risk-alerts) owns setup, and
[deployment](../deployment.md#telegram-alerts) owns upgrades.
