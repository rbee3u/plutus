# Domain rules

These are the current business rules for Plutus. [Glossary](../GLOSSARY.md)
defines terms, [product scope](./product-scope.md) defines offered accounts,
[presentation](./presentation.md) defines display behavior, and
[ADRs](./adr/README.md) explain decisions. Technical mechanisms belong in
[architecture](./architecture.md).

## Ownership and the portfolio boundary

Each user owns independent, unshared portfolios. Each identity belongs to one
platform and portfolio. Assets, mappings, contract terms, prices, policies,
financial history, and audit records are portfolio-owned. Equal symbols or login
references in different portfolios establish no shared resource. User sessions
and the user-scoped idempotency retry window are the only shared lifetimes. Main
and sub-account logins use separate connections; a main-account key does not
collect sub-accounts. Identities cannot move between portfolios after
observations exist.

User creation creates a portfolio named `default` that remains undeletable after
renaming. Other portfolios can be deleted with their scoped data.

Only selected accounts under enabled identities belong to the portfolio
boundary. Every identity has one fixed, always-selected manual account. View
filters do not change the boundary; disabled or invalid connections can prevent
collection without removing their accounts.

## Account structure, margin mode, and connection

Account structure is declared at identity creation and immutable. Validation and
every collection run check it where platform interfaces permit. A mismatch fails
explicitly; compatible successful history can still supply stale values. The
enabled connection stays enabled and scheduled. Switching structure on the
platform requires a new identity and archiving the old one. Platform-specific
check limitations belong in the [mapping guides](../README.md#documentation).

Margin mode is observed, never chosen in Plutus, and may change between runs.
Only some structures have one. It determines available account report measures;
unknown modes fail explicitly and unavailable measures remain unknown. A
position's cross or isolated setting is distinct from the account regime.

A connection's first successful validation binds its identity to an external
login reference. Replacing credentials preserves the identity and accounts;
credentials for another login are refused. Authentication and authorization
failures invalidate the connection; account-level product failures do not
automatically invalidate it. Within one portfolio and platform, active
identities cannot bind the same login. Disablement and credential clearing
retain the binding; archival releases the active unique key. Reusing a login in
another portfolio is allowed. An enabled connection requires credentials and a
nonempty stable login reference.

## Collection and account reports

A collection cycle records success or failure for every account in its boundary,
including skipped accounts whose connections cannot collect. Private collection
uses enabled connections; manual accounts do not require a usable connection.
Infrastructure failures may interrupt a cycle before its valuation point exists.

Each account report aligns reported equity, fixed Plutus-defined account
measures, and holdings. Measures are mapped by meaning; unsupported values
remain unknown. Observations are immutable source facts, distinct from raw
platform responses and derived results.

Each holding carries availability, liability, interest, and unrealized-profit
measures where its platform reports them. Liability is the coin's total debt:
borrowed principal, unpaid interest, and a negative balance the platform
attributes to debt, as its mapping defines. Interest is the accrued unpaid part
already included in that liability; it is disclosed, never added again. A
mapping that drops a debt component understates the liability, so each mapping
states its total-debt formula and its known gaps.

Only a successful account report establishes a complete set. Absent holdings are
no longer held; failure cannot clear them. A failed account uses its latest
earlier successful report for the same account, retaining its observation time
and age. Account structure and product account types are immutable scope.
Without compatible history it is missing and its value is unknown.

Freshness and completeness are independent: stale value can be known, while a
fresh report can lack prices. Platform reads are not atomic snapshots; accounts
and interfaces can observe different instants, including settlement gaps or
double counts.

### Loans and reported LTV

A `loans` account is a selected product account for outstanding collateralized
loan orders. Each loan position carries its loan assets, collateral assets, and
the platform-reported current LTV and optional margin-call and liquidation LTVs.
The position is descriptive: its values are represented by balances, possibly in
another selected account, and it never adds value again.

The platform mapping owns the balance shape. Binance Flexible Loan collateral is
pledged from Simple Earn, whose flexible position reports it as
`collateralAmount` separately from `totalAmount`; the Earn account therefore
carries the sum and the Loans account carries only the debt. OKX collateral
leaves the funding account for the loan order, so the Loans account carries both
collateral and debt. A mapping that adds collateral twice, or omits debt,
misstates the portfolio and violates the complete-set rule.

LTV is always the platform's reported value. Plutus does not divide debt by
collateral, does not convert a margin level or debt-to-equity ratio, and does
not sum, average, or rank LTVs across accounts or platforms. Platforms use
different collateral bases, haircuts, and aggregation scopes; the field is
displayed with its platform meaning. A missing LTV is unknown: the position and
its balances remain, the row carries a display issue, and the UI shows `—`. A
present but malformed LTV fails normalization. Missing thresholds stay unknown;
a present but malformed optional threshold is ignored as unknown and does not
fail the account.

Loan LTV rates its own loans account under the owning portfolio's thresholds:
each reported LTV is compared with the same threshold pair, and the highest
known value in that account supplies the level and names the position. The
comparison never combines LTVs into a sum, average, or portfolio ratio, and a
missing LTV neither lowers nor raises the level.
[ADR 0023](./adr/0023-liquidation-distance-and-loan-ltv.md) owns that rule;
[ADR 0020](./adr/0020-three-risk-levels.md) owns the levels.

A successful empty loan report establishes that no loan positions remain and
hides its section. It also rates that account `NORMAL`: it owes nothing. Failure
uses the latest compatible successful report as stale, retaining its reported
LTV, thresholds, and observation time; current prices never recompute it.
Historical reads use the point's stored values.

### Contract quantities and margin

Opposing long and short positions remain separate. A position never adds a
balance row; its unrealized result is part of the settlement currency's balance
equity where the platform reports margins that way, and each platform mapping
states the source. Linear position size is base quantity; inverse size is quote
face amount. Source contract counts require the futures contract's effective
per-contract size exactly once; normalized quantities do not. Mark price does
not change size.

Cross position margin means the initial requirement excluding orders. Isolated
margin means allocated funds excluding unrealized PnL. Requirements follow
platform conventions, including reported fees and hedge treatment. Preserve
source amount, currency, and basis; calculated amounts remain distinguishable.
Missing allocation stays unknown. Unsupported optional measures stay unknown
without a core-data alarm. Portfolio margin does not itself make an individual
initial requirement unavailable, and shared collateral or risk-unit requirements
are never allocated across positions.

Liquidation price is an optional platform-reported measure; it is never
calculated. A positive reported value is displayed; zero, negative, and absent
values are unknown. Cross and portfolio margin may report an account- or
risk-unit-level estimate, except an actual isolated position. Missing values do
not make position notional, margin, or totals incomplete and never become zero.
Kraken reports it from its open-positions feed; a failed position feed follows
the failed position read and compatible stale rules. Source mapping and
deprecation status belong to the platform mapping.

Liquidation distance is a display and rating derivation from that reported price
and the position's Mark: the absolute gap divided by Mark. A long whose reported
liquidation price is at or above Mark, or a short at or below it, is on the
losing side of that price: the rating treats it as zero distance and `HIGH`
however far past Mark the price moved. An unknown side keeps the absolute gap.
The derivation is not a liquidation prediction, never replaces the reported
price, and stays unknown when either price is unknown or nonpositive. The
account rating uses the smallest known distance across its positions; a position
without both prices does not participate. An account whose positions all lack a
usable price loses only the distance metric: another known metric still rates it
and the read does not name the missing distance separately. The factor names the
closest position and shows zero for a crossing.
[ADR 0023](./adr/0023-liquidation-distance-and-loan-ltv.md) owns the rating use.

A verified platform-specific calculation may supply a missing requirement; there
is no universal notional/leverage formula. Source interpretation and supported
calculations belong in the provenance mappings:
[Binance](./platform/binance/mapping.md#position-presentation-provenance),
[OKX](./platform/okx/mapping.md#position-presentation-provenance),
[Bybit](./platform/bybit/mapping.md#position-presentation-provenance), and
[Kraken](./platform/kraken/mapping.md#position-presentation-provenance).

Margin and unrealized PnL are presented in settle currency. USD-equivalent
amounts convert at 1:1; base settle with USD-equivalent quote can use positive
mark. Unsupported conversions and ambiguous source units remain unknown.

Displayed cross leverage is reported position leverage, including portfolio
margin when the platform reports one. Displayed isolated leverage is absolute
USD notional divided by the USD value of allocated margin, using source decimals
before rounding. Missing inputs leave leverage unknown. Actual isolated takes
precedence over account portfolio margin for the multiplier. The position margin
setting and the account margin mode or structure are separate facts; the
position margin disclosure names both, independent of each other. Display
derivations do not overwrite source leverage or margin, and current identity
settings cannot establish a historical report's regime.

Real leverage is an account-level display derivation for supported accounts:
Binance portfolio margin, Binance classic USDⓈ-M futures, OKX unified trading,
Kraken unified main or separate Multi-M, and Bybit unified. It is the sum of
every open position's absolute USD notional divided by the same account report's
adjusted equity. It includes linear and inverse positions, cross and isolated
margin, and both sides without netting. A non-positive adjusted equity or any
unknown position notional leaves it unknown; it is never a partial sum. Binance,
OKX, and Kraken report adjusted equity after collateral discounts where their
account scope supplies it; Bybit derives it from the available balance and total
initial margin. Kraken's coin_m wallet is a separate single-collateral wallet
and is excluded. Binance classic USDⓈ-M exposes the account totals in
multi-asset and single-asset modes; the adapter retains them when the response
supplies them. This is not a universal notional or leverage formula, and it does
not change position margin or reported account measures.

The maintenance margin ratio is the maintenance margin requirement divided by
adjusted equity from the same account report. Bybit's platform-reported
`accountMMRate` supplies a rate with that meaning. The platform-reported margin
ratio (`uniMMR`, `marginLevel`, `mgnRatio`) is a different, platform-specific
quantity and never substitutes for it. Binance classic spot cross-margin,
isolated-margin, and COIN-M wallets do not expose an account-level maintenance
margin requirement and stay outside this rating.

### Account-level risk exposure

Risk exposure is one asset's signed coin quantity in one supported unified
account. It is the balance's net equity plus the net base quantity of open
linear and inverse contracts in the same account. Linear contracts contribute
base quantity; inverse contracts contribute quote face divided by their positive
mark price. Long is positive and short is negative. Cross and isolated margin,
one-way and hedged sides, and perpetual and delivery contracts net. A position
never changes a source balance quantity or PnL.

The supported scopes are Binance portfolio margin, OKX unified trading, Bybit
unified, and Kraken unified main. Kraken coin_m and derivatives holding are
separate accounts and do not enter main's account-level exposure. Funding, earn,
dual investment, manual balances, and other accounts are excluded. Options are
not collected and do not contribute; Binance PM does not fetch them, while OKX,
Bybit, and Kraken fail a report that contains an option row. Platform enablement
is explicit: a supported scope without an enabled calculation is unknown, never
zero. Every supported scope currently computes: Binance portfolio margin, OKX
unified trading, Bybit unified, and Kraken unified main.

Balance equity is the spot leg. It includes coin-denominated unrealized PnL and
futures collateral and is net of debt, so liability is not subtracted again.
Contract-only assets with no spot balance row appear as rows with zero equity,
zero liability, zero equity USD, and the actual coin-settled position result.
Positions settled in another coin contribute zero to that row; unknown
contributing PnL is unknown. Any unconvertible position size, contract size, or
inverse mark makes the whole asset exposure unknown. It is never a partial sum.

A row without an adopted spot price may display a contract mark price for
reference when the same report's positions supply one. The fallback changes
neither equity USD nor valuation completeness, and it never rewrites a committed
point. Historical reads use the point's retained balances, positions, contract
terms, and marks, never current prices. Contract base assets are recognized in
the catalog; multiplier-prefixed contracts such as 1000PEPE remain distinct from
PEPE.

Account-level exposure is not portfolio-level aggregation, a USD risk value, or
a liquidation measure. Portfolio-level exposure is defined separately in
[portfolio-level risk exposure](#portfolio-level-risk-exposure); the
account-level measure does not change balance totals, account values, or real
leverage. Source fields and exclusions belong in the platform mappings.

### Single-coin short-hedge leverage

Single-coin short-hedge leverage is a display-only ratio on an eligible short
linear perpetual in a supported unified account. The supported accounts are the
same four as [account-level risk exposure](#account-level-risk-exposure):
Binance portfolio margin, OKX unified trading, Bybit unified, and Kraken unified
main. The position must be a linear perpetual short with a base asset, a USD,
USDT, or USDC quote, and a USD, USDT, or USDC settlement. Long, inverse, and
delivery positions, positions outside those accounts, and accounts of another
structure do not participate and show the ordinary Unrealized PnL cell. Base
matching is exact after symbol normalization, so `1000PEPE` and `PEPE` remain
different coins.

Every qualifying short linear perpetual in the same account, base asset, and
report participates, including one-way and hedged rows. Filters, search, and
paging do not change the group. Let:

- `N = Σ |size| × mark price` over the group's qualifying positions;
- `Q = balance equity − balance unrealized PnL` for that coin in the same
  account report, or `Q = 0` when the successful report has no balance row for
  the coin;
- `P` be the same report's adopted spot price for the coin, never a contract
  mark fallback;
- `F` be the account's latest effective collateral factor for the coin, matched
  to the same report; and
- `D = C + Σ position unrealized PnL`, where `C = Q × P × F` for `Q > 0`,
  `C = 0` for `Q = 0`, and `C = Q × P` for `Q < 0`.

The ratio is `N / D`. A positive denominator displays the computed ratio, zero
displays infinity, and a negative denominator displays the signed negative
ratio. `F` is already blended across the platform's quantity or value tiers;
zero is a valid factor. A negative `Q` is a liability at full value and is not
discounted. `P` is required whenever `Q` is nonzero; a known `Q = 0` needs
neither a price nor a factor. A zero displayed balance equity can still leave
nonzero `Q` after removing its balance unrealized PnL; the spot price is then
resolved from the same report's prices, never from a contract mark.

Unknown input is never zero or a partial sum. Any qualifying position in the
group with unknown size, mark price, or unrealized PnL, any unknown balance
equity or coin PnL, any unknown or excluded adopted price, any missing or
mismatched collateral factor for positive `Q`, or unknown contract metadata for
a short linear perpetual makes the whole account+coin group unavailable.
Failures outside the qualifying group do not affect the ratio. The ratio changes
no balance, position, total, valuation, risk level, or source field.

### Portfolio-level risk exposure

Portfolio exposure is one canonical asset's signed coin quantity summed across
every selected account in the portfolio boundary, across platforms. Each account
contributes its balance equity for the asset plus the net base quantity of its
open linear and inverse contracts in that same account. Linear contracts
contribute base quantity; inverse contracts contribute quote face divided by
their positive mark price. Long is positive and short is negative. Cross and
isolated margin, one-way and hedged sides, and perpetual and delivery contracts
net.

Every selected account type participates: unified accounts, spot, funding, earn,
dual investment, loans, classic cross and isolated margin, classic USDⓈ-M and
COIN-M futures, Kraken separate and unified wallets, and manual. This is
intentionally broader than the
[account-level rule](#account-level-risk-exposure), which remains limited to one
supported unified account and does not change. Funding, earn, dual investment,
and loan balances are already represented by their accounts; dual and loan
positions are descriptive and never add their assets again. Unsettled dual
principal therefore counts in its purchase coin, never in the settlement coin.
Balance equity is already net of debt, so liability is not subtracted again.

Accounts are summed by canonical asset. The same coin on two platforms nets; a
multiplier-prefixed contract such as 1000PEPE stays distinct from PEPE.
Positions settled in another coin still contribute their base quantity; their
coin-settled result belongs to the settlement coin's balance row. A contract
base with no balance row contributes from zero equity.

An account's contribution to one asset is unknown when any position size, side,
inverse mark price, or balance quantity is unconvertible. Known accounts still
sum, the row is partial, and the unknown accounts are named; when no account
contribution is known the row is unknown and is never shown as zero. A missing
account report makes the filtered list incomplete and is named at list level
because it cannot be attributed to one asset. A position whose base asset has no
catalog mapping is named and makes the list incomplete instead of disappearing.
Stale accounts contribute their compatible successful report and mark the row
stale. A known zero is a zero exposure, not an unknown.

An excluded platform asset is omitted from both its balance and contract
contribution and is counted for disclosure; exclusion does not make the list
incomplete. Exclusion is recorded on balance valuations, so a contract-only
position whose base has no balance valuation has no point-level exclusion
evidence; its contract contribution is included rather than guessed excluded.
Collected manual balances participate; pending manual edits do not and take
effect at the next collection. Options are not collected. Binance portfolio
margin does not fetch them, while OKX, Bybit, and Kraken fail a report that
contains an option row.

A row's reference price is the price of the known contribution with the largest
absolute quantity, with account order breaking ties. It is the balance's adopted
spot price or that contribution's display-only contract mark fallback. Value
(USD) is the row's net quantity multiplied by that reference price: a known zero
is zero even without a price, a nonzero quantity without a price is unknown, and
the value is a display reference, never a valuation or liquidation value.

### Exposure USD composition

The portfolio exposure list also reports a gross USD composition of its filtered
rows: stablecoin exposure value, non-stablecoin exposure value, and their total.
Each amount sums the absolute value of each known row's net quantity times its
reference price, using the row value defined above. Long and short rows do not
offset, so the total equals the sum of the absolute row values and is a gross
display reference, never a valuation, net worth, hedge, or liquidation measure,
and it does not change valuation, account values, or totals.

The amounts are absolute even though a row's Value (USD) keeps its sign. A
signed net composition would understate gross risk by letting offsetting rows
reduce the displayed total; the table keeps the signed values so the distinction
stays visible. Rows remain net across accounts before the absolute value, so a
long and a short quantity of the same canonical asset on different accounts
still offset.

Stablecoins are USD-pegged canonical assets in the maintained set: BUSD, DAI,
FDUSD, FRAX, GUSD, LUSD, PYUSD, RLUSD, TUSD, U, USD, USD1, USDC, USDD, USDE,
USDG, USDP, USDS, USDT, and USDTB. Classification is explicit by canonical
symbol; price proximity never classifies an asset. USD, USDT, and USDC value at
one USD; the other listed stablecoins use their reference price, so a de-peg is
visible. Unlisted assets, including EUR-pegged stablecoins, yield wrappers, and
bridged variants, count as non-stablecoins.

Known row values sum as absolute amounts. A row without a USD value is omitted
from the amounts and counted; the affected class and total are partial and the
omitted rows are named. A class with rows but no known value is unknown, never
zero; a class with no rows is zero when coverage is complete and unknown when
coverage is incomplete. The total is the sum of known absolute values and is
partial when any row value, missing account report, or unattributed position is
unknown. A known zero is zero. Filters apply to the composition, and the summary
covers every filtered row before pagination. Excluded assets are omitted by
policy and disclosed without making the composition incomplete.

The composition is a display derivation over the same point-scoped read. It adds
no persisted table or history.

Portfolio exposure is a read over one valuation point's retained reports,
positions, terms, marks, and prices. It never changes valuation, account values,
balance totals, capital flows, or the balance table's account-level risk
exposure. It is not a liquidation, margin, or hedge measure; cross-platform
netting can offset positions that cannot collateralize one another.

### Exposure average cost and holding PnL

The portfolio exposure view also carries one owner-entered average cost per
canonical asset and derives a holding PnL from it. Average cost is USD per unit,
saved for one portfolio, and applies to every platform and account holding that
canonical asset. It is owner input, not an exchange fact: it never changes
exposure quantities, valuation, account values, capital flows, or totals. Two
portfolios keep independent costs for the same canonical asset.

Holding PnL is `(row reference price - average cost) x net quantity`. The signed
net quantity makes a short position gain when the price falls. A known zero net
quantity is zero even when no price is known. The result is a signed display
estimate, not a realized result: fees, funding, transfers, and realized profit
are not included, and it is not a valuation, tax basis, margin, or liquidation
measure.

An asset shows an average cost and PnL only when the owner entered a positive
value. Empty and zero both mean no cost and are shown as `—`; a row with a cost
but an unknown net quantity or reference price keeps its cost and shows `—` for
PnL. A partial row derives PnL from the known net quantity and stays partial.
Assets without a cost are left out of the total; the omission never marks the
exposure read incomplete, because an unfilled estimate is not missing market
data.

The summary reports a signed holding PnL total, so long and short results
offset. It is a different measure from the gross stablecoin, non-stablecoin, and
total values, which sum absolute row values and never offset. A missing account
report or an unattributed position leaves the total partial. Filters apply to
the total. The read is point-scoped, so a historical read uses that point's
prices and quantities with the current average cost.

## Account risk levels

A supported account at a valuation point is rated `NORMAL`, `MEDIUM`, or `HIGH`
when a risk metric is known, an adjusted-equity rule applies, or a known empty
position set confirms zero equity and no exposure; otherwise it is unrated. The
rating uses four metrics. Real leverage and the maintenance margin ratio are
compared at or above their thresholds; liquidation distance is compared at or
below, because a small gap to the reported liquidation price is the risky end,
and a position at or past its reported price on the losing side has zero
distance and rates `HIGH`; loan LTV is compared at or above. Each metric has a
medium and a high threshold: reaching the high one is HIGH, reaching the medium
one is MEDIUM, and otherwise NORMAL. The account level is the worse known metric
level. Negative adjusted equity is HIGH immediately, with an `ADJUSTED_EQUITY`
factor at threshold zero, because both ratios are undefined and the account is
past the liquidation line. A zero-equity account with a known positive position
notional is HIGH for the same reason. A known empty zero-equity account is
NORMAL when its maintenance margin ratio is unknown or below the medium
threshold: it has no exposure and no liability, so it must not send an alert.

Each portfolio has its own threshold pair for every metric. Leverage accepts 0.1
to 100 with two decimals. The maintenance margin ratio, liquidation distance,
and loan LTV accept 0.0001 to 10 with four decimals. A rising metric keeps its
medium threshold strictly below the high one; liquidation distance keeps it
strictly above. Defaults are 2 and 3 for leverage, 0.025 and 0.1 for the ratio,
0.5 and 0.2 for the distance, and 0.7 and 0.8 for the LTV.

A successful or stale source report supplies the inputs, and a stale known value
still rates. Loan LTV rates selected `loans` accounts on Binance Flexible Loan
and OKX Flexible Loan. An account in a rated scope with a report but no known
metric, no adjusted-equity rule, and no confirmed empty state is unrated: it has
no level and never alerts, and the read names it and the missing input. A known
empty loans account with no loan positions is NORMAL. Accounts outside the rated
scopes are not rated and are not omissions, because their risk is outside this
measure. The rating never aggregates into a portfolio ratio, and one LTV
threshold pair is not a cross-platform comparison of collateral bases.

MEDIUM maps to a WARNING alert and HIGH to a CRITICAL alert. Each alert level
has its own channel: switch, write-only bot token, and chat ID. Channels are
independent, user-owned, and may share a token and chat ID across every
portfolio. A channel sends its accounts in one or more messages per portfolio
per cycle, each listing the accounts at that level and the level and threshold
each factor reached. Thresholds and channels are read from the database after
every completed cycle, so a saved change needs no restart.

Alerts repeat while a level holds; there is no deduplication, delivery state, or
recovery message. Unknown values and unrated accounts never alert, while a stale
known value does. A failed position read leaves that account's real leverage,
liquidation distance, and any zero-equity exposure check unknown; a known
maintenance margin ratio and a negative adjusted equity still rate. A failed
loan read leaves loan LTV unknown. A failed send is logged, never changes the
cycle, and creates no delivery record. The alert is not a margin call or a
liquidation prediction. A test message is not an alert and creates no delivery
state.

## Manual balances

Manual supplements quantities missing from an identity's platform API; external
bank assets are outside scope. It remains selected with disabled, invalid, or
unconfigured connections. Identity archive removes it from the boundary while
retaining its history and current records.

Each new manual account starts with empty revision 1 and no modification time.
One normalized asset code has one current signed quantity. Duplicate addition
requires editing; zero clears it. Negative quantities represent liabilities or
offsets. Revisions are immutable. Changing an asset code requires deleting and
creating a record. Saving takes effect at the next collection cycle that reads
manual inputs afterward; its recorded reports remain fixed across retries.
Manual complete-set reports are distinct from exchange observations; collection
time is separate from the last user modification time. A successful manual
report does not count as successful private identity collection.

Each effective user edit audits the changed asset, its previous and new
quantity, actor, and time. An absent entry remains distinct from a stored
quantity. This evidence survives cleanup of the referenced manual revisions;
no-op edits create neither a revision nor an audit event. Audits follow the
ten-year historical retention window.

Manual uses calculated valuation and eligible own-platform public prices,
including assets held only in manual. Each manual report references the
immutable revision it reported. A new point uses current portfolio mappings for
both manual and platform reports; committed points never change or admit future
prices. Asset exclusions apply; excluded current records remain editable.
Missing prices retain signed quantities, name omissions, and make totals
incomplete.

Effective quantity changes mark comparisons crossing their valuation point
incomplete while retaining the calculated difference. They do not create capital
flows. No-op edits, price changes, and edits reverted before collection do not
mark adjustments. For identities already represented at the preceding valuation
point, first manual recording uses zero continuity rather than a boundary
contribution; a first nonzero quantity still marks an adjustment. New identity
entry and archive retain signed boundary rules. Users clear or adjust manual
when the API includes settled amounts; Plutus does not infer settlement or
prevent double counting.

Current editable and pending quantities remain distinct from collected values.
An account hides from Overview after a fresh successful complete zero valuation
confirms no nonzero balances or holdings of any kind, and no current manual
quantities remain. History point details apply the same test to the point's own
report and manual quantities; current manual quantities never keep a
historically empty account visible. Stale, failed, unknown, and offsetting
holdings remain visible. Hiding changes neither selection nor the portfolio
boundary, history, or account counts.

## Assets and valuation

Assets are identified by portfolio, platform, and normalized asset symbol. Each
maps to a canonical asset, automatically by normalized symbol unless the user
overrides it. Equal canonical asset symbols do not merge asset records,
holdings, or exclusions. Different canonical asset symbols remain distinct even
when economically related; USD and USDT share valuation, not identity. Futures
contracts are discovered from positions; perpetual and delivery contracts remain
distinct from each other and from assets.

USD is the only valuation asset. USD, USDT, and USDC count as exactly 1 USD;
Plutus does not detect stablecoin de-pegs. Other canonical assets, including
other stablecoins, require prices. Source quantities and prices remain
available.

Eligible prices belong to the account's portfolio and own platform. Only USD,
USDT, or USDC quotes are stored; other quotes leave the asset unpriced. A cycle
attempt stores at most one price per platform and canonical asset, shared by
that platform's identities; later cycles store new observations. Both retrieval
time and source price time must be at or before the source report's recording
time; source price time must be no more than 24 hours old at that cutoff.
Without a source timestamp, retrieval time is price time. Eligibility is
filtered before selecting the latest price, breaking ties by retrieval time and
observation ID. Stale valuation retains the source report's cutoff.
Cross-platform fallback is not permitted.

Each position references the futures contract whose terms it observed, including
currencies, kind, expiry, and contract size. Changed terms under a symbol record
another futures contract; repeated identical terms reuse it, including A → B →
A. Observation bounds do not claim exchange-effective dates, and newer terms do
not rewrite older positions.

| Report source                                    | Valuation method       | Result                                             |
| ------------------------------------------------ | ---------------------- | -------------------------------------------------- |
| Successful report with equity                    | Reported               | Use the platform's account equity                  |
| Successful report without equity                 | Calculated             | Sum balance values and explicit source adjustments |
| Failed report with compatible successful history | Source report's method | Value the compatible report as stale               |
| Failed report without compatible history         | Missing                | Unknown account value; incomplete portfolio total  |

Balance breakdowns, positions, earn positions, and dual positions describe value
already represented in reported equity and never add it again. Calculated and
portfolio totals sum known value and name omissions, including missing accounts
and balances without equity or prices. A missing account's own value is unknown.
Unknown is never zero or silently omitted.

### Asset exclusions and mapping changes

An asset exclusion requires an auditable reason and applies to cycles created
after the change. It removes the asset from calculated values and ordinary
balance reads without inventing a zero price. Observations remain stored;
reported equity, positions, and capital flows are unaffected. The Catalog and
audit trail expose the rule and reason.

Exclusions do not rewrite existing points. Valuation uses the policy effective
at each cycle's creation: the highest policy version whose effective time is
strictly earlier than cycle creation wins. Value change is incomplete when a
relevant asset's treatment differs between endpoint cycles; exclusion and
restoration between endpoints with matching treatment do not alone make it
incomplete. Policy changes are neither capital flows nor boundary events.

Mapping changes affect subsequent points in their owning portfolio. An actual
adopted mapping change for a nonzero calculated asset marks comparisons crossing
that point incomplete, retaining the calculated amount. A change of calculation
version has the same effect. No-op mappings, unadopted changes reverted before
collection, and descriptive mappings on reported accounts create no marker. The
asset must have a nonzero, non-excluded calculated balance at both adjacent
points. Reappearance after an absent or excluded point creates no mapping
marker. Adopted A-to-B-to-A changes remain two events. These are changes of
valuation policy, not capital flows. Exceptional historical corrections require
deliberate operator reconciliation; there is no automatic rebuild or repair
workflow.

## Dual investment and earn completeness

Earn descriptions retain source granularity: product aggregate, strategy
aggregate, or individual position. An aggregate is not an invented subscription;
a multi-asset product remains one earn position. Amount is reported principal,
total holdings, or allocated holdings, matching value already in balances.

Rates preserve APR/APY, estimated ranges, tiers, and additional-reward meaning.
A configured minimum lending rate is a preference, not a reported return.
Rewards retain asset and cumulative, pending, estimated, or other reported
scope; they are neither added together nor added to account valuation. Do not
convert compounding conventions or reconstruct original principal.

Subscription, maturity, delivery, and redemption-stage times are distinct. A
missing date is never calculated from a duration. Product status describes
reported lifecycle phases only. Optional invalid metadata retains known amounts
with a display issue; normal source unavailability is not a core-data alarm.
Successful earn reports include normalized product descriptions consistent with
their balances. Only a successful empty report establishes an empty product set.
Optional descriptive omissions do not invalidate known account equity. Current
product data or evidence files cannot invent source facts.

Binance, OKX, and Bybit expose dual investment as an account selected separately
from ordinary earn. This product boundary does not imply a separate transferable
wallet. Each subscription remains a distinct dual position. Principal is grouped
by invested currency into balances and priced normally; expected yield is
excluded. Target, expiry, and annualized rate describe principal without adding
value. Available and withdrawable amounts are not invented.

Missing optional terms remain unknown with display issues. Missing subscription
identity, missing or nonpositive principal, and contradictory terms fail
normalization. Principal stays held in the running states defined by each
[platform mapping](../README.md#documentation). Only a successful report removes
a settled subscription. Bybit pending orders without positions are not guessed
into holdings; settlement and payout reads may temporarily disagree.

Selecting either earn or dual reads both product groups once for a combined
completeness check; only selected accounts emit reports and contribute value.
Selecting neither reads neither. Necessary auxiliary failures or unexplained
aggregate gaps fail both selected dependents; unrelated accounts retain failure
isolation.

The check compares combined principal with the platform's earn aggregate before
asset exclusions. A shortfall greater than
`max(1% of the absolute platform total, 1 USD)` fails explicitly. Missing prices
skip the comparison; selected unpriced balances retain normal omissions.
Binance's dedicated dual aggregate is optional diagnostics, not reported equity
or a runtime dependency.

## Capital flows, boundary events, and value change

Users record contributions and withdrawals across the portfolio boundary.
Internal transfers and balance changes are not capital flows. Select an account
before funding it: funding an unselected account leaves the boundary and must be
recorded manually.

Boundary entry contributes the account's first valued amount; exit withdraws its
last. Unknown amounts create named omissions. The first valuation point has no
preceding boundary and creates no boundary events.

```text
Value change = end value - start value - contributions + withdrawals
```

Flows enter the calculation during `(start.evaluatedAt, end.evaluatedAt]`. The
user can supply an explicit nonnegative USD value. Otherwise USD-equivalent
quantities value at 1 USD; other canonical assets require a price at or before
the flow's effective time, no more than 24 hours old. Use the selected account's
platform, or an explicitly selected pricing platform for portfolio-level flows.
Without one, non-USD value remains unknown. Store the pricing method, adopted
price, latest pricing attempt time, and calculation version. Changes to
automatically priced inputs revalue the flow; an explicit USD amount remains
until explicitly replaced or cleared. Note-only edits preserve value and
provenance. Later prices do not automatically repair an unvalued flow; missing
values make affected value changes incomplete and name the flow.

## Calendar periods

Periods use the portfolio's IANA timezone; ISO weeks start Monday. Each period
covers `[start, end)`, so a point at its end belongs to the next period. Without
points its close is unknown with an explicit reason. Calendar lists start with
the period containing the portfolio's first retained valuation point; earlier
periods are omitted, and an empty history has no calendar rows. Missing periods
after that start remain explicit, including gaps before the query's first point.
A larger period missing days is incomplete even if it has a closing point; days
before the first retained point's local day are outside its coverage.

Calendar value change selects the latest point strictly before each period
boundary. Custom ranges select the latest point at or before each requested
endpoint. Calculations use observed points, never invented endpoint values.
Missing endpoints, incomplete source values, unvalued flows or boundaries, and
relevant policy changes remain explicit. Calendar results also report missing
days for periods larger than a day; custom comparisons do not apply that rule.
Changing timezone changes query boundaries without changing committed points.

## Historical detail retention

Every committed valuation point's summary, completeness counts, manual
adjustment markers, adopted policy-change markers, and boundary events remain
for ten calendar years. Collection defaults to 30 minutes; every committed cycle
remains, including additional manual collections. Summary retention does not
downsample or merge points. Named omissions and account issues follow detail
retention. Commit is atomic and final; a retained result never recalculates.

Keep all detailed snapshots for at least 14 days. For older complete local days
inside the ten-year window, keep the final whole point, including incomplete or
stale points. Use the portfolio timezone at cleanup to choose anchors, and never
replace an archived anchor after a timezone edit. Cleanup does not alter
retained totals or completeness. The default seven-day history window is a read
range; it does not shorten detail retention.

A historical snapshot request selects the latest retained full point inside the
window before the requested day's end, falling back across days if needed.
Return its actual cycle, evaluation time, total, and holdings together. Charts,
period closes, and value change continue to use every retained summary. They do
not substitute daily anchors for their endpoints.

The rolling historical boundary is the start of the portfolio-local day ten
calendar years before maintenance, with February 29 clamped to February's last
day when necessary. Once advanced, the boundary cannot move backward after a
clock or timezone change. Historical lists omit older internal dependencies;
comparisons requested before the boundary report a missing endpoint rather than
using incomplete remnants. A comparison starting at the boundary can use the
last preceding point as its opening value.

Expired history is removed in bounded background batches, including daily
snapshots, summaries, comparison evidence, completed cycles, audit events and
capital flows. Preserve the opening snapshot, each asset's state at that point,
and policy versions adopted at the start of every retained cycle, including a
cycle that starts before the window and finishes inside it. Flows between the
opening point and the window still contribute to its first interval and remain.
Retained exclusion audits pin the exact policy versions they describe.

Retained snapshots preserve their source reports, holdings, contract terms, and
adopted prices. Last-good sources remain available even for unselected accounts.
Current manual revisions and revisions referenced by retained reports remain;
the latest committed manual report still establishes applied state after its
summary expires. Current mappings and exclusion rules remain even if configured
more than ten years ago. Unreferenced old contracts and default, unconfigured
asset catalog entries can expire.

Unreferenced old prices retain one eligible daily quote per portfolio, platform,
and canonical asset within the historical window. Older anchors can expire once
retained valuations, capital flows and last-good source windows release them.
Ordinary same-platform, nonfuture, 24-hour eligibility still applies. A retained
daily quote does not guarantee a price for every arbitrary historical instant.

Retention bounds time-driven history growth under fixed workload; it is not a
hard quota on user-created configuration, pinned dependencies or metadata size.
Missing detail is distinct from a missing point or an unknown value.
