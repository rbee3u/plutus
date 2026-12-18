# Plutus

Plutus observes a user's selected exchange accounts and compares their value
over time. This glossary defines its shared language;
[domain rules](./docs/domain-rules.md) define behavior and
[product scope](./docs/product-scope.md) defines coverage.

Term definitions identify concepts; case follows the shared
[capitalization guide](./docs/capitalization.md).

## Language

### Ownership and access

**user**: A person authenticated by Plutus who owns independent portfolios.
_Avoid_: identity, account, exchange login.

**platform**: An exchange or financial service providing accounts and market
prices, such as Binance, OKX, Bybit, or Kraken.

**portfolio**: One user's ledger of selected accounts and capital flows,
organized by platform, identity, and account.

**identity**: One platform login belonging to exactly one platform and
portfolio. Main and sub-account logins are separate identities. _Avoid_: user,
account, API key, connection.

**account type**: A kind of wallet, trading account, or product account
available within an account structure, or the application-owned manual type.

**account**: One account type selected for an identity, including its fixed
manual account. _Avoid_: identity, connection.

**portfolio boundary**: The selected accounts under enabled identities whose
value belongs to a portfolio.

**account structure**: A platform's arrangement of an identity's accounts,
determining which account types exist. _Avoid_: account mode, account level,
margin mode.

**margin mode**: A platform's observed margin regime for a whole trading account
within an account structure. _Avoid_: account structure, position margin
setting.

**reported margin ratio**: An account-level margin ratio supplied by its
platform, with the meaning specific to that platform and account type. _Avoid_:
a universal risk ratio across platforms.

**connection**: An identity's read-only platform credentials, bound to an
external login after successful validation. _Avoid_: identity, account.

**manual account**: An identity's always-selected account for user-entered
signed quantities missing from the platform API.

### Collection and holdings

**collection cycle**: One scheduled or manual pass over a portfolio's enabled
identities, ending in one valuation point after collection and valuation.
_Avoid_: refresh, sync, snapshot.

**collection run**: The work for one connection within a collection cycle.

**observation**: A normalized platform fact obtained during a collection run,
with its platform observation time. _Avoid_: raw response, derived value.

**account report**: One account's aligned collection facts: outcome, reported
equity and account measures when available, balances, positions, earn positions,
dual positions, and loan positions. _Avoid_: equity, snapshot.

**balance**: An asset's equity in an account report, accompanied by
availability, liability, interest, and unrealized-profit measures where known.
_Avoid_: quantity, holding as synonyms for its equity measure.

**liability**: A balance's total debt in its asset: borrowed principal, unpaid
interest, and a negative balance the platform attributes to debt. _Avoid_:
principal or borrowed amount when interest is excluded.

**interest**: The accrued unpaid interest already included in a balance's
liability, reported separately only for disclosure. _Avoid_: fee, yield, an
amount to add to the liability.

**cash balance**: A balance's coin amount held before unrealized profit and
loss, displayed as `Equity` minus `Unrealized PnL`. Debt a platform already
deducts from equity stays deducted, so a borrowed coin shows the net amount.
_Avoid_: available balance, withdrawable or tradable amount, wallet balance.

**loans account**: A selected product account for outstanding collateralized
loans. It carries loan positions and the balances that represent their value.
_Avoid_: margin account, borrow balance.

**loan position**: One outstanding platform loan order or one platform-reported
aggregate, with its loan assets, collateral assets, current LTV, and optional
margin-call and liquidation LTVs. It is descriptive; its money is represented by
balances and never added again. _Avoid_: margin position, liability.

**loan collateral**: Assets pledged to a loan position, reported as coin
amounts. Depending on the platform they stay in another selected account or are
held outside it; the platform mapping owns that treatment. _Avoid_: margin
collateral, available balance.

**loan-to-value (LTV)**: A platform-reported ratio of a loan's current debt to
its collateral value. Its collateral basis is platform-specific; Plutus neither
calculates nor sums or averages it across positions, accounts, or platforms, and
one owner threshold pair does not make collateral bases comparable. The rating
uses the highest reported value within one loans account. _Avoid_: margin level,
margin ratio, health factor, debt-to-equity.

**margin call LTV**: A platform-reported warning threshold for a loan position.
At or above it the platform may ask for more collateral or repayment; it is not
forced liquidation. _Avoid_: margin call, liquidation LTV.

**liquidation LTV**: A platform-reported forced-liquidation threshold for a loan
position. At or above it the platform may sell collateral to repay the loan.
_Avoid_: liquidation price, margin level.

**price observation**: One stored market quote, retaining the requested
canonical asset, actual source market, retrieval time, and optional source time.
A cycle attempt stores one per platform and canonical asset; retrievals in other
cycles remain separate observations.

**position**: An open directional contract holding with side, size, prices, and
margin measures in an account report. _Avoid_: balance, earn position, dual
position.

**position mode**: Whether a contract position is one-way, with opposing trades
netted, or hedged, with separate long and short holdings. _Avoid_: direction,
margin mode.

**position margin setting**: Whether a position uses cross collateral or
isolated funds. _Avoid_: account margin mode, portfolio margin.

**position size**: Base quantity for a linear contract or quote face amount for
an inverse contract. _Avoid_: contract count, mark-derived settlement amount.

**position margin**: The initial requirement excluding orders for a cross
position, or allocated funds excluding unrealized PnL for an isolated position.
_Avoid_: shared collateral allocation, account margin requirement.

**liquidation price**: A mark price reported by a platform at which a position
or account may be liquidated. It may be an account- or risk-unit-level estimate
under cross or portfolio margin and is never calculated by Plutus. _Avoid_:
liquidation level, margin call price.

**liquidation distance**: The gap between a position's reported liquidation
price and its Mark, divided by Mark. A long whose reported liquidation price is
at or above Mark, or a short whose is at or below it, has zero distance and
rates `HIGH`; an unknown side keeps the absolute gap. It is a derived display
and rating value, never a prediction, and it is unknown when either price is
unknown or nonpositive. An account uses its closest reported position. _Avoid_:
distance to liquidation, liquidation buffer.

**real leverage**: An account-level display ratio for supported accounts: the
absolute USD notional of every open position divided by adjusted equity from the
same account report. Supported scopes are Binance portfolio margin, Binance
classic USDⓈ-M futures, OKX unified trading, Kraken unified main or separate
Multi-M, and Bybit unified. _Avoid_: a universal leverage measure, position
leverage, account margin ratio.

**single-coin short-hedge leverage**: A display-only ratio for eligible short
linear perpetuals in a supported unified account: short notional divided by the
same coin's collateral value plus those positions' unrealized PnL. It uses only
the latest effective collateral factor tied to the same report and is never
stored, rated, or shown in History. _Avoid_: real leverage, account leverage,
collateral ratio.

**maintenance margin ratio**: An account-level ratio of the maintenance margin
requirement to adjusted equity from the same account report, or a
platform-reported rate with that meaning. It is the share of equity already
committed to maintenance margin, not the platform-reported margin ratio.
_Avoid_: margin ratio, margin level, UniMMR.

**risk exposure**: One asset's signed coin quantity in one supported unified
account: balance equity plus the base quantity of open linear and inverse
contracts, with funding, earn, dual investment, other accounts, and uncollected
options excluded. _Avoid_: net delta, unhedged value, USD exposure.

**portfolio exposure**: The signed quantity of one canonical asset summed across
every selected account in a portfolio, across platforms, after netting each
account's balance equity and open contracts. Funding, earn, dual investment,
loans, and manual balances are included; excluded assets and pending manual
edits are omitted. _Avoid_: risk exposure as a synonym for the account-level
measure, net delta, USD exposure, liquidation measure.

**exposure value**: The gross USD reference value of portfolio exposure rows,
split into stablecoin and non-stablecoin amounts and their total. Each amount
sums absolute row values, so long and short rows do not offset; the table keeps
signed values. It is a display composition, not a valuation, net worth, hedge,
or liquidation measure. _Avoid_: net exposure value, portfolio value, net worth,
USD exposure, liquidation value.

**average cost**: One owner-entered USD price per portfolio canonical asset,
saved under Risk > Exposure and used only to estimate holding PnL. Empty and
zero mean no cost. _Avoid_: entry price, cost basis, break-even price.

**holding PnL**: The signed estimate
`(exposure reference price - average cost) x net quantity` for one canonical
asset, and the signed total of those estimates. A short position gains when the
price falls; fees, funding, and realized profit are excluded, so it is not
realized PnL, tax basis, or a valuation. _Avoid_: unrealized PnL, net PnL,
profit and loss total.

**stablecoin**: A canonical asset in the maintained USD-pegged set, counted
separately in exposure value. Classification is by canonical symbol; USD, USDT,
and USDC use 1 USD parity, while other stablecoins use their reference price.
_Avoid_: cash, fiat, USD equivalent.

**risk metric**: One account-level rating input: real leverage, the maintenance
margin ratio, liquidation distance, or loan LTV, each compared with a medium and
a high threshold. Liquidation distance alone is compared at or below its
thresholds. The adjusted-equity rule uses the `ADJUSTED_EQUITY` metric code
without a threshold comparison. _Avoid_: risk score, margin ratio.

**risk level**: The worse level across an account's known metrics and the
adjusted-equity rule: `NORMAL`, `MEDIUM`, or `HIGH`; a confirmed empty
zero-equity account is `NORMAL` without a metric. An account in a rated scope
with no known metric, no adjusted-equity rule, and no confirmed empty
zero-equity state is unrated and has no level. _Avoid_: risk score, margin call,
liquidation level.

**risk factor**: One `MEDIUM` or `HIGH` reason, carrying the metric code, the
value, the level, and the threshold reached. _Avoid_: warning reason, alert
cause.

**risk policy**: The medium and high thresholds for every risk metric for one
portfolio, edited under `Risk > Config` and applied only to that portfolio.
_Avoid_: risk settings, preferences, shared thresholds.

**risk channel**: One alert level's Telegram delivery: the warning channel for
`MEDIUM` and the critical channel for `HIGH`. Channels are independent and may
share a bot token and chat ID. They are user-owned and apply to every portfolio
of that user. _Avoid_: alert group, notification target.

**risk alert**: An optional Telegram message after a completed collection cycle
that lists the accounts at one alert level and the thresholds their factors
reached. It repeats each cycle, never includes another level's accounts, and is
not a margin call or a delivery guarantee. _Avoid_: margin call, liquidation
notice, alert history.

**complete set**: All balances, positions, earn positions, and dual positions
held by one account according to a successful account report.

**stale**: Value carried from an earlier successful account report with
compatible scope after collection fails. _Avoid_: missing, incomplete as
synonyms for freshness.

**earn position**: A descriptive holding in a selected earn account, at the
platform's supplied product, strategy, or individual-position granularity.

**dual investment**: A product accepting principal in one asset and settling in
that asset or its paired asset according to target price and expiry.

**dual position**: One outstanding dual investment subscription with its
principal and available product terms. _Avoid_: balance, futures position.

### Assets and valuation

**asset**: A unit of financial value recognized within one portfolio and
platform under its own symbol and mapped to a canonical asset. Assets on
different platforms remain distinct even when their symbols match. _Avoid_:
platform asset, asset listing, listing.

**canonical asset**: A financial identity across platforms within one portfolio,
identified by a normalized symbol, such as BTC or USDT. _Avoid_: asset as a
synonym.

**futures contract**: A portfolio-owned, platform-specific perpetual or delivery
contract: one symbol with one immutable set of observed terms, including
settlement asset, expiry, and contract size. Changed terms record another
futures contract under the same symbol; identical terms reuse it, including A →
B → A. Observation times do not establish when the platform made those terms
effective. _Avoid_: instrument, asset, trading pair, contract version.

**asset symbol**: An asset's code within its platform, which may differ from its
canonical asset symbol.

**canonical asset symbol**: The normalized code identifying a canonical asset
across platforms.

**futures symbol**: A futures contract's code within its platform. Contracts
with different terms can share it; it identifies neither an open position nor a
base/quote pair.

**valuation asset**: USD, the canonical asset used as the unit of all derived
financial values in Plutus.

**account valuation**: One account's USD value at a valuation point, qualified
by valuation method, freshness, and completeness. _Avoid_: unqualified equity,
balance total.

**valuation point**: A portfolio's total of account valuations at the end of one
collection cycle. _Avoid_: snapshot, projection, generation.

**incomplete**: A valuation or comparison for which required, non-excluded value
or another required input cannot be determined. _Avoid_: zero, stale as synonyms
for completeness.

**asset exclusion**: A reviewed, reversible portfolio rule excluding an asset's
balances from future calculated account valuations.

### Flows and periods

**capital flow**: A user-recorded contribution or withdrawal crossing the
portfolio boundary, expressed as canonical asset quantity at an effective time,
with an optional account. _Avoid_: internal transfer, balance change, manual
adjustment.

**boundary event**: An account entering or leaving the portfolio boundary
through selection, deselection, or identity archive.

**value change**: The absolute USD difference between observed valuation points
after accounting for capital flows and boundary events. _Avoid_: profit, P&L,
return, performance.

**period close**: The last valuation point within a calendar day, ISO week,
month, quarter, or year in the portfolio's timezone.

**daily snapshot**: The final whole valuation point retained for an older local
day when detail cleanup runs. Its cycle, timestamp, total, and source evidence
remain unchanged; timezone edits do not replace it.
