---
status: accepted
---

# Exposure average cost and holding PnL

[ADR 0018](./0018-portfolio-risk-exposure.md) derives portfolio exposure from
retained point facts and adds no persisted table. The view still cannot answer
the question the owner asks next: is this position up or down? Exchange position
PnL exists only per contract and only for supported unified accounts, so it
cannot cover the canonical-asset rows that merge spot, funding, earn, dual
investment, classic margin and futures, Kraken wallets, and manual balances.

Add one hand-entered average cost per portfolio canonical asset. It is owner
input, not an exchange fact: it never enters valuation, exposure quantities,
account values, or totals, and it has no history or audit event because it is
display configuration rather than a retained financial fact. A missing row, an
empty value, and a zero all mean "no average cost"; clearing deletes the row.
The cost is scoped to one portfolio because two portfolios can hold the same
coin at different prices. Holding PnL is (reference price - average cost) x net
quantity, so the signed net quantity makes a short position gain when the price
falls. It ignores fees, funding, transfers, and realized profit, and it is an
estimate, not a valuation, tax basis, or liquidation measure.

The read stays point-scoped: a historical read uses that point's prices and
quantities with the current average cost, because the estimate is current
configuration rather than a point fact. The summary adds a signed total next to
the gross stablecoin, non-stablecoin, and total values. The two are different
measures: the gross values sum absolute row values and never offset, while
holding PnL sums signed row results and does offset. Rows without a cost, and
rows whose net quantity or reference price is unknown, are left out of the
total, so it can be partial. A missing cost never marks the exposure read
incomplete, because an unfilled estimate is not missing market data.

Rejected alternatives were per-platform or per-account costs (the view is one
row per canonical asset and the owner wants an approximate figure), storing cost
history (a table per estimate with no reader), treating a clear value as zero
(zero is a price; no price is not zero), deriving PnL from exchange position
entry prices (they exist only for supported contracts and would mix two
definitions), absolute PnL (it would hide direction and could not offset), and
letting a missing cost flip the completeness badge (the read would claim missing
data where the owner has simply not filled a field).

[Domain rules](../domain-rules.md#exposure-average-cost-and-holding-pnl) own
behavior, [presentation](../presentation.md#exposure) owns display, and
[architecture](../architecture.md#exposure-average-costs) owns persistence.
