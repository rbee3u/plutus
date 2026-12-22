# Presentation

This guide owns current display and interaction rules.
[Product scope](./product-scope.md) defines offered views,
[domain rules](./domain-rules.md) define financial meaning, and
[architecture](./architecture.md) describes implementation. Display choices do
not change source facts, selection, or the portfolio boundary.

## Names and ordering

### Capitalization

Follow the shared [capitalization guide](./capitalization.md) for authored
labels, prose, accessible names, and preserved source content.

### Account aliases

Identity lists and creation forms use these compact labels without changing
canonical terms, API names, identifiers, or stored data:

| Platform | Account structure aliases                                     | Margin mode aliases                                                                                          |
| -------- | ------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| Binance  | `Classic trading` → `Classic`; `Portfolio margin` → `Unified` | None                                                                                                         |
| OKX      | `Unified account` → `Unified`                                 | `Spot mode` → `Spot`; `Futures mode` → `Futures`; `Multi-currency margin` → `MCM`; `Portfolio margin` → `PM` |
| Bybit    | `Unified Trading Account 2.0` → `Unified`                     | `Isolated margin` → `ISO`; `Cross margin` → `MCM`; `Portfolio margin` → `PM`                                 |
| Kraken   | `Separate wallets` → `Classic`; `Unified wallet` → `Unified`  | None                                                                                                         |

The list joins structure and mode with `·`, using `Unknown` while an OKX or
Bybit mode is unavailable. Known aliases render before the platform catalog
loads. Unknown identifiers use the catalog name when available, otherwise the
identifier. There is no full-name disclosure. The position margin disclosure
uses the account margin mode when the structure has one, otherwise the structure
alias; it renders Binance portfolio margin as `PM` instead of the identity-list
`Unified`. Position margin setting labels keep their own wording.

Compact names improve scanning at the cost of native names and version details.
Shared aliases imply neither identical account arrangements nor identical risk
models: Binance `Unified` is its supported portfolio margin structure; Bybit
`MCM` is its canonical cross margin mode.

### Catalog labels

Catalog uses `Assets` and `Futures` tabs, with `Asset` and `Symbol` as their
main column labels. Futures contains perpetual and delivery futures contracts.
Holdings retains `Balances` and `Futures` with `Asset` and `Symbol` columns.
Catalog asset filters provide `Platform`, `Search asset`, and `Status` (`All`,
`Active`, and `Excluded`) options.

Catalog, balances, and earn display asset symbol first. When its canonical asset
symbol differs, Catalog shows `asset → canonical asset` on one line to keep the
list compact and avoid adding height to mapped rows. Balances and earn show a
secondary `Canonical asset: ...` hint. Omit redundant mapping hints. Earn amount
units use asset symbol. Catalog and mapping dialogs omit full names. Mapping
dialogs label the source `Asset` and the target `Canonical asset`. Capital flow
inputs use `Asset`; the stored symbol still identifies the cross-platform
canonical asset. Capital flow tables present quantity and asset together under
`Amount`.

Catalog futures contract size uses native base units for linear contracts and
quote face amounts for inverse contracts. Binance linear quantities already use
base units, so an absent recorded size displays `1` with the known base symbol.
Digit-leading base symbols use `×` to separate amount from symbol, for example
`1 × 1000PEPE`; do not strip prefixes or apply another multiplier. Other missing
sizes stay `—`. This display convention does not rewrite observed terms.

### Ordering

Lists, groups, and selectors use platform, identity, then account order; views
with fewer dimensions use the corresponding part of that hierarchy.

- Platforms: Binance, OKX, Bybit, Kraken.
- Identities: case-insensitive display name, then immutable ID.
- Accounts: account type order within the declared account structure, then
  immutable ID. The [platform catalog](../internal/platform/adapter/catalog.go)
  owns type order; manual is last. Account names and margin mode do not affect
  order.
- Balances within an account: asset symbol, canonical asset symbol, asset ID.
- Futures within an account: base asset symbol; linear before inverse; perpetual
  before delivery within each family; delivery expiry nearest first, unknown
  last; native symbol; long before short; platform position reference. Missing
  base follows known bases and uses native symbol, side, and reference. Do not
  infer base from symbol or merge SHIB with 1000SHIB.
- Earn within an account: sorted invested asset symbol sequence, with canonical
  asset symbol breaking asset ties; flexible, fixed, bonded, timed, on-chain;
  maturity with unknown last; stable source reference. Multi-asset products stay
  together.
- Dual within an account: expiry with unknown last, then position reference.

Ordering precedes pagination and ignores value, freshness, and collection
arrival. Global and account-detail views share within-account order. History and
Activity timelines retain time order; their account details use the shared
hierarchy. There is no user-selectable column sorting.

This gives a predictable ownership path. Renaming an identity deliberately moves
it; renaming an account does not. Trading accounts precede funds and product
accounts; the Kraken `Derivatives holding` account is a holding wallet before
earn. Stable ties and explicit missing-metadata rules avoid inventing facts.

## Numeric presentation

Cards, tables, details, explanatory text, counts, and chart tooltips share this
policy. Select precision by absolute value and retain sign and unit. Limits are
maxima rather than padding requirements; `d` is the number of integer digits.

| Type                    | Absolute value at least 1         | Nonzero absolute value below 1 |
| ----------------------- | --------------------------------- | ------------------------------ |
| USD value               | 2 fractional digits               | 4 significant digits           |
| Asset quantity or price | `max(2, 6 - d)` fractional digits | 6 significant digits           |
| Unscaled ratio          | `max(2, 4 - d)` fractional digits | 4 significant digits           |
| Percentage or leverage  | 2 fractional digits               | 4 significant digits           |
| Count                   | Whole integer                     | Not applicable                 |

Round to nearest with midpoint ties away from zero. Remove fractional trailing
zeros, normalize negative zero, and group integer digits with English thousands
commas. Missing, invalid, and non-finite values display as `—`, never zero.
Known zero displays as `0` with its relevant unit.

After rounding, at least four consecutive leading fractional zeros use
zero-count shorthand: `0.00000444` becomes `0.0₅444`. The subscript counts all
zeros after the decimal point before the first nonzero digit and may have
multiple digits. There is no eight-place ceiling. A rounding carry can remove
shorthand: USD `0.000099999` becomes `0.0001`.

Fractional rates displayed as percentages scale by 100 before precision is
selected. IMR, MMR, and the reported account margin ratio remain unscaled;
leverage retains `x`. The reported ratio is labeled `Margin level` for Binance
classic cross margin, `UniMMR` for Binance portfolio margin, and `Margin ratio`
for OKX. Labels follow immutable account scope, including historical and stale
reports; these source ratios do not share one denominator. Source asset amounts
use quantity precision even for USD-equivalent assets; derived USD valuations
use USD precision. Price precision is independent of the quoting asset.

Supported account details append `Real leverage` after the platform's margin
metric: Binance portfolio margin, Binance classic USDⓈ-M futures, OKX unified
trading, Kraken unified main or separate Multi-M, and Bybit unified. The value
is absolute position notional divided by adjusted equity from the same displayed
account report. It is truncated at storage precision, never rounded above the
exact ratio, so a threshold entered from the displayed value still rates. The
measure appears only when every position notional and a positive adjusted equity
are known; otherwise it is omitted. A loaded empty position set shows `0x`.

Overview rates those scopes by real leverage, MMR, and liquidation distance, and
rates selected Loans accounts by their reported LTV; the level, factor, and
action copy belong to [Risk levels](#risk-levels). A known stale report can
still rate. An account whose position read failed keeps its real leverage,
liquidation distance, and any zero-equity exposure check unknown; a negative
adjusted equity or a known MMR can still rate. A failed loan read keeps its LTV
unknown. History and Activity never show a current level.

USD valuations, flows, and differences in summaries, tree nodes, signed badges,
and tooltips use `$`, `+$`, or `-$`. Tables put currency in headers such as
`Value (USD)` and use unadorned cells; never combine currency prefix and suffix.

Chart tooltips use source decimal strings and USD precision. Numeric axes are
the exception: values at least 1 use English compact notation whose fractional
precision adapts to the tick interval to prevent duplicate labels (one or two
fractional digits for narrow spans; uncompacted integers for increments below
10). Smaller nonzero ticks use four significant digits; rounded absolute values
below `0.0001` use scientific notation. A carry to 1 uses compact notation; zero
stays zero. Y-axis labels retain matching fractional precision for their tick
interval, including trailing zeros, and align right in tabular or monospace
type. For example, `191.0K` stays aligned with `191.4K`; the general trimming
rule does not apply to these axis labels.

Screen readers receive rounded ordinary decimals, not zero-count shorthand.
There is no full-precision disclosure or copy-value interaction. Position
disclosures retain units and terms using the same precision as the main display;
margin provenance and conversion diagnostics remain available in the API.

Inputs, submitted values, diagnostic JSON, API decimals, storage, calculations,
aggregation, and ordering retain source precision. Dates, identifiers, protocol
values, and versions are not numeric amounts. Format totals after aggregation;
adding rounded rows can differ from the displayed total.

Adaptive precision keeps small amounts visibly nonzero while favoring concise
display. It sacrifices fixed decimal alignment and reconstruction of exact
source values from the display. These are project preferences, not an industry
standard;
[Bybit Spot Cost](https://www.bybit.com/en/help-center/article/How-to-Calculate-View-or-Adjust-Spot-Cost-in-Unified-Trading-Account)
and
[Capital.com](https://help.capital.com/hc/en-us/articles/33093412785170-Why-do-some-crypto-prices-look-different)
are precedents for individual conventions, not this combined policy.

## Overview and navigation

Overview guides portfolios without identities to add one, even when an empty
valuation point already exists. Before the first valuation point, Overview and
all Holdings views guide portfolios with only archived identities to add one,
and portfolios with a non-archived identity to collect. These setup prompts use
a successful identity read, not an empty holdings tree or failed request.
Archiving identities does not replace retained valuations with setup prompts.

Overview shows metric cards, a recent-point chart, then the platform → identity
→ account tree. Each node shows its name and adjacent USD valuation; unknown
value is `—`. The nested disclosure list has no table headers or node counts.
Its whole node row is a native expansion button with an accessible name and
expanded state. Indentation and quiet guides express ownership; wide account
tables scroll locally inside their parent.

Platforms start expanded, identities and accounts collapsed. Keyboard-operable
controls exist at each level. Data updates preserve expansion; re-entering
Overview or changing portfolio resets it. Account details show known measures
and holdings directly. Unavailable measures are omitted without inventing
values; method, report ID, and source time remain in an initially collapsed
report details disclosure.

Account details contain failed, stale, and incomplete states with source times
and omissions. Cross-account Issues identify platform, identity, account, and
asset or contract where available, using metadata from the displayed view.
Overview's page-level Issues remain visible when nodes are collapsed; normal
connection labels and repeated ancestor badges do not occupy the tree. The risk
level badge is the deliberate exception: its ancestor badges identify a current
financial risk rather than repeat connection health. Balances always appear in
details. Futures, earn, dual, and loans sections hide only after a successful
empty read; loading, failed reads, and stale holdings stay explicit. Account
hiding follows the [confirmed-empty rule](./domain-rules.md#manual-balances).
The identity add action stays available when all accounts hide.

Summary and tree must describe one consistent valuation point; expanded details
must match the visible account report, apart from explicitly pending manual
additions described below. Failed or conflicting reads offer recovery, retain
compatible prior data, and expose its age through point/report times. Expanded
account reads request the displayed valuation point even after a newer
collection finishes. Unavailable or expired details offer recovery without
substituting another point's holdings.

Holdings has independent balances, futures, earn, dual investment, and loans
views, with balances as default and no options placeholder. The balance table
keeps its account-level risk exposure. Ownership totals belong in Overview,
while flat views support browsing distinct holding kinds. Each Holdings and Risk
exposure view remembers platform, identity, search, and pagination during the
application session, scoped by user and portfolio. Internal navigation saves
outgoing search drafts and restores the target view. Explicit URLs, browser
history, and reload take precedence; reload preserves only the current URL's
view state.

### Filters

Balances, futures, earn, dual investment, and loans filters live in their column
headers. Labels remain visible with their condition; opening one offers a
single-choice platform or identity list, or a symbol search. Account is
descriptive, not filterable, because account types differ across platforms and
structures. Dual uses Pair for its currency search. Headers remain interactive
during loading, failure, and empty results, with keyboard access and unclipped
popovers.

Platform and identity candidates are the portfolio's non-archived identities in
shared order. Platform is the top-level selector; selecting a platform unlocks
Identity to filter non-archived identities within that platform. When Platform
is All, Identity renders as a plain text header without dropdown controls.
Clearing or switching the platform resets Identity to All. Clear filters resets
all three. Filter changes restart pagination.

Symbol search is a case-insensitive literal substring with surrounding
whitespace ignored, applied before pagination without ranking or spelling
correction. Futures searches native contract symbol; balances searches asset and
canonical asset symbols; dual searches invested, base, and quote asset symbols.
Earn searches invested asset and canonical asset symbols, retaining a matching
multi-asset position as one whole row. Loans searches loan and collateral asset
symbols. Balance flat lists have no grouping option.

Successful candidate reads reconcile invalid URL selections to All. If an
identity is specified without a platform or conflicts with the selected
platform, clear identity to All while keeping the valid platform. Loading or
failed candidate reads cannot prove a selection invalid. Configured candidates
may yield no holdings, but stay stable during searches and collection failures;
URL correction can deliberately widen results.

The balances, futures, earn, and dual summaries follow platform, identity, and
symbol filters and sum every matching row before pagination. Earn symbol matches
retain all assets of the matching product; dual pair matches value the invested
principal asset. Their labels are `Total balance`, `Total notional`,
`Total holdings`, and `Total principal` respectively. Loans shows a position
count and platform names instead; see [Loans](#loans). Futures also splits its
total into `Linear` and `Inverse` absolute USD notionals under the headline
value. The split uses the same filtered scope, and the label becomes
`Filtered notional` when an applied platform, identity, or symbol filter narrows
the rows. All show USD amounts, independent completeness and freshness badges,
and the collected point's evaluation time. Row counts belong in the table
footer.

Balance totals sum collected balance values; pending manual additions have no
valuation and do not enter those totals. This is not Overview's account-equity
sum. Futures totals sum absolute USD notionals without netting long and short
positions. Earn totals value reported current holdings, including rewards only
when already incorporated into those amounts; separate rewards are not added.
Dual totals value outstanding principal without expected yield. Product totals
reuse the balance valuation's adopted prices and exclusions, including the
original prices of stale reports; they never use a new market quote.

Each summary is qualified only by its filtered account scope and matching
holdings. Missing reports remain omissions even when symbol search cannot
determine their contents. Unpriced holdings name their omitted assets. Known
values are summed and marked Incomplete when required values are unknown; no
known value in an incomplete total displays `—`. Confirmed empty results show
`$0`. Compatible carried-forward reports qualify the total as Stale, separately
from completeness. Optional product metadata does not make known value
incomplete. Filtering never changes the portfolio boundary. A holdings view
keeps its collected valuation point across filter changes, pagination, and
retries; re-entry, browser reload, or collection completion resolves it again.
Manual saves reset balance pagination while keeping the collected point.

### Manual editing

Overview identity and manual headings and global balances share an editor,
available before the first valuation point. Each dialog handles one addition,
edit, or deletion and reads the current quantity. Version conflicts require
explicit reload before another save; adding retains the draft on reload, while
editing reloads the latest quantity. Users remove amounts when they become
API-visible; collection time does not imply user reconfirmation.

Balance tables include current manual additions before collection, with prices,
USD values, and observation times unknown. Changes to collected records retain
their collected quantities and values until a cycle applies the change. Equity
uses a dotted disclosure for short pending-addition, pending-quantity, or
pending-removal hints, available on hover, focus, and touch. Pending removals
hide edit/delete actions; all other current records remain editable. Reverting
to the collected quantity clears the hint, and deleting an uncollected addition
removes its row immediately. Excluded manual records remain visible and
editable, with an Excluded hint and no valuation. There is no separate records
or pending-changes table. Current quantities keep their manual account visible;
accounts without a report display no invented valuation.

## Risk

### Exposure

`Risk > Exposure` is the portfolio-level signed coin quantity by canonical
asset. It is the default Risk view; `Risk > Config` follows it. The summary
shows the asset, long, short, and flat counts as secondary text, partial and
unknown counts, the three gross exposure values (`Stablecoins`,
`Non-stablecoins`, `Total`), a fourth amount, `Holding PnL`, completeness,
freshness, and the evaluated point. The three gross amounts each sum the
absolute value of each filtered row's reference value and are a display
composition, not a valuation, net worth, hedge, or liquidation measure.
`Holding PnL` is a signed estimate described below, separated from the three by
a hairline rule. `FILTERED GROSS EXPOSURE` replaces the label while any
platform, identity, or asset filter applies.

The three gross values are 14px tabular amounts under 12px labels, not a
headline numeral; the counts stay 12px secondary text. Each gross amount is
non-negative: a known zero is `$0`, and a class with no known value is `—`. No
profit or loss color is applied to them. `Holding PnL` is the same 14px tabular
amount but keeps its sign with a leading `+` for a gain, uses the app's profit
and loss colors, and shows `$0` in the neutral color. Its label carries a dotted
disclosure that defines the estimate. The four amounts sit in one row of four
columns; below 900px they reflow to two rows, and below 768px they stack as
label/value rows with the holding PnL after the rule. Below 1240px the evaluated
point moves below the amounts.

The summary is gross; the table is not. `Net exposure`, `Value (USD)`, and
`Holding PnL (USD)` keep their signs, and Total equals the sum of the absolute
`Value (USD)` column, not its signed sum. `Holding PnL` is the opposite: its
total is the signed sum of the rows it can compute, so long and short results
offset and it is never an absolute or gross figure. A row still nets across
accounts before the absolute value, so long and short quantities of the same
canonical asset on different accounts offset.

When a value is missing, a 12px note under the amounts begins
`Gross USD value is partial` and names unpriced assets, partial rows, missing
accounts, or unattributed positions. Its disclosure lists the causes that apply
among unpriced rows, partial rows, missing accounts, and unattributed positions,
and states that they leave totals incomplete while known inputs are still
summed. The `Incomplete` badge remains. The note is absent when the amounts are
complete.

A missing average cost never adds the `Incomplete` badge and never adds a note:
it is an unfilled estimate, not missing market data. The `Holding PnL`
disclosure states the estimate as
`(Current price − Average cost) × Net exposure`. There is no separate exposure
explanation dialog; the summary labels and row disclosures describe the gross
composition, parity rule, signed table values, and unknown/zero behavior.

Filters sit in the table header, so the summary and its account details share
one header and no separate filter bar or detail header. `Asset` uses a search
control; `Platform` and `Identity` use selects. `Identity` is plain until a
platform is selected. `Account` and `Issues` are display columns with no filter
control. All header labels keep the same color and type; the search or chevron
icon alone marks a filterable column. An active filter shows its condition in
the header accent. `Platform` and `Identity` narrow account contributions; the
asset search narrows rows by canonical or native symbol without dropping a
matching row's other contributions. Rows are sorted by absolute reference value
descending, with assets without a value last and canonical symbol breaking ties;
this release has no sort control. The summary follows the same filters and
changes `PORTFOLIO GROSS EXPOSURE` to `FILTERED GROSS EXPOSURE` while any filter
applies.

Columns are `Asset`, `Platform`, `Identity`, `Account`, `Net exposure`,
`Price (USD)`, `Value (USD)`, `Average cost (USD)`, `Holding PnL (USD)`, and
`Issues`. A summary row's `Asset` cell carries the disclosure chevron and the
state badges: `Partial` when known accounts are summed with unknown ones,
`Unknown` when no contribution is known, `Flat` for a complete zero, and `Stale`
when a contributing report is carried forward. Its `Platform`, `Identity`, and
`Account` cells show the distinct contributing counts, not names. Those three
headers and their summary counts share the column's right edge, and the counts
use tabular figures; the account count's disclosure names any unknown
contribution. Its `Net exposure` is the signed quantity, right aligned, with
quantity precision and no leading `+`; a known zero is `0` and a fully unknown
total is `—`. `Price (USD)` is the reference price; a dotted disclosure names
the contributing platform, native symbol, and whether it is a spot or contract
mark price, as `from <platform> <symbol> (spot)` or
`from <platform> <symbol> (contract mark)`. `Value (USD)` is the net quantity
times that reference price and keeps its sign without profit colors; a known
zero is `$0` and an unavailable value is `—`. `Average cost (USD)` is the
owner-entered price, right aligned, with a pencil affordance that appears on
hover or focus and stays visible on a coarse pointer; an asset without one shows
a muted `—` and the cell is still the edit trigger. The header disclosure reads
`Entered by hand and saved for this portfolio`. `Holding PnL (USD)` is
`(Price (USD) − Average cost) × Net exposure`, keeps its sign with a leading `+`
for a gain, and uses the app's profit and loss colors; a known zero is `$0` in
the neutral color, and an unavailable value is `—`. The header disclosure reads
`(Current price − Average cost) × Net exposure`; the summary's `Holding PnL`
label uses the same disclosure. `Issues` stays `—` when healthy and otherwise
discloses stale or unknown-input badges.

`Average cost` is the only editable exposure cell. Clicking or tapping it turns
the cell into a right-aligned decimal input with the current value selected.
Enter or blur saves one asset through one request; Escape cancels. An invalid
value keeps the editor open, marks the input invalid, and shows a short message
under it inside the cell, so the row grows only while the error is visible. A
saved value closes the editor and refreshes the row, the holding PnL, and the
summary without replacing the table. A value equal to the stored one closes
without a request, and an empty value or zero clears the stored cost. Each asset
has its own save: there is no page-level Save, and edits never reorder rows or
change any gross value.

A summary row expands in place into account contribution rows. They use the same
ten columns and header: `Asset`, `Price (USD)`, `Average cost (USD)`, and
`Holding PnL (USD)` are blank, while `Platform`, `Identity`, and `Account` show
the contribution's actual names, right aligned under the same three headers.
`Net exposure` is that account's signed quantity, and `Value (USD)` is its
quantity times the summary row's reference price. `Issues` names an unknown
input, a stale carried-forward report, another contribution issue, or a
contract-only account. The rows do not repeat the asset, price, average cost, or
holding PnL, add a detail header, or repeat a total; the summary row is the
total. The detail uses the same point and account filters as the row.

The table uses the same 13px body and 12px header type as Holdings and Balances.
Summary and detail rows share the same vertical padding and row height, so an
expanded asset does not change the table's rhythm. The ten columns stay in one
table at every viewport. The table keeps a 1128px minimum content width at
narrow viewports, and the asset disclosure and symbol remain one non-wrapping
line, as in the Overview tree. A narrow screen scrolls the table wrapper
horizontally rather than replacing it with cards or letting the page overflow.
The `Asset` column stays pinned to the wrapper's left edge while it scrolls, so
the row stays identifiable next to `Average cost` and `Holding PnL`. The summary
amounts stack as label/value rows on narrow screens, and the evaluated point
follows them.

Empty states distinguish no valuation point, an incomplete account set, no
filter match, and a complete absence of exposure. A partial or unknown row is
never replaced by a zero or hidden.

### Risk levels

Overview shows a portfolio risk banner above the holdings tree when any account
is `MEDIUM` or `HIGH`: a danger banner when any account is `HIGH`, a warning
banner for `MEDIUM` only, with the account counts and a link to `Risk > Config`.
The tree badges the account, identity, and platform rows with `High risk` or
`Medium risk` in the tone of the worst visible descendant; `NORMAL` is not
badged. The account detail colors each risk metric's chip, including
`Adjusted equity` for the adjusted-equity rule, and shows one line naming the
level and the factors:
`High risk · Real leverage 3.24x at or above 3x · MMR 0.031 at or above 0.025 (MEDIUM). Add margin or reduce position size.`
Liquidation distance and loan LTV have no account figure chip; they appear only
in that line, which renders even when the account has no reported figures (a
loans account):
`Medium risk · Loan LTV 74.2% at or above 70% (USDT/BTC). Watch this account; no action is required yet.`
A position factor appends the position reference, and a lower level shares the
parenthesis: `Liquidation distance 30% at or below 50% (BTCUSDT, MEDIUM)`. A
crossed position — a long whose reported liquidation price is at or above Mark,
or a short whose is at or below it — shows `0%` and rates `HIGH`, because the
losing side has no gap left; the position table still reports the raw
above/below-Mark gap. An unknown position side keeps the absolute gap. A factor
whose displayed value rounds to its threshold names the threshold instead of
claiming a higher value. A factor below the account level names that level. A
known empty zero-equity account is `NORMAL`, not a breach, while no metric
reaches a threshold; zero equity with known positive exposure is `HIGH`.

An account that could not be rated is named in a quiet notice in the tree, while
a rating check that failed shows one notice; a loans account with no reported
LTV is named for that input. History keeps the ratio chips and shows no current
level.

### Risk configuration

`Risk` joins the Portfolio navigation group beside `Holdings`, `History`, and
`Capital`. It has two subviews: `Exposure` (default) at
`/p/{portfolioId}/risk/exposure` and `Config` at `/p/{portfolioId}/risk/config`.

`Config` has two in-page tabs, `Portfolio thresholds` (default) and
`User alert channels`, remembered as `?tab=channels`. Thresholds belong to the
current portfolio; alert channels belong to the user and apply to every
portfolio. The help control beside the tabs states the active tab's scope, and
each tab loads and saves its own resource. Changing tabs keeps the unsaved draft
in each tab; an inactive tab with unsaved edits shows a dot. Each tab has its
own Save and version, and a version conflict blocks only that tab's Save and
offers Reload without discarding the other tab's draft.

`Portfolio thresholds` is a matrix with one row per metric (`Real leverage`,
`Maintenance margin ratio (MMR)`, `Liquidation distance`, `Loan LTV`) and two
columns (`Medium threshold`, `High threshold`). Each row places its comparison
direction (`at or above` or, for liquidation distance, `at or below`) beside the
metric name because the table mixes both directions. Leverage accepts 0.1 to 100
with at most two decimals and uses an `x` suffix. MMR, distance, and LTV are
entered as percentages with at most two decimals and a `%` suffix; the API still
stores the equivalent fractions, and the editor converts in both directions.
Rising metrics keep the medium value strictly below the high value; liquidation
distance keeps it strictly above. The two value columns are 105px wide, about
three quarters of their former 140px width, and fit `1000.00`. The table uses
the page content width with 67px gaps between columns, so both headers stay on
one line at the normal type size and keep clear space between them. Each metric
name opens help for its formula and accepted range. The legend names all three
levels and their channels. The adjusted-equity rule and the covered-scope list
are not shown in Config; Overview still names accounts that cannot be rated. The
Save action is `Save thresholds`.

`User alert channels` shows two cardless sections: `Warning channel` (`WARNING`,
`MEDIUM`) and `Critical channel` (`CRITICAL`, `HIGH`). Each heading opens help
for the channel's delivery description; `Bot token` and `Chat ID` are help
controls for their instructions. Each field places its label in a fixed left
column and its content to the right. The token status and the chat ID input
share one content width and right edge, and the labels are vertically centered
in their rows. A stored token renders as a `Configured` row with `Replace`; it
is never echoed, and replacing it requires the full new token. A switch controls
delivery only. Both channels may use the same token and chat ID. The test uses
the form's current values, saves nothing, works while the channel is off, and
reports the bot username, chat title, and message id. Validation errors appear
beside their field, and the first invalid field receives focus. The Save action
is `Save channels`.

Help panels share one 400px reading width on desktop and clamp to the viewport
on narrow screens. Their text wraps at word boundaries without manually inserted
line breaks, and their height follows the content. They open from pointer hover,
keyboard focus, or activation so the same help works on touch.

## Holding tables

Issue lists follow the [capitalization guide](./capitalization.md) and use
readable warning badges and explanations. Machine codes remain available in API
responses and diagnostic details. In account details, each holding section
places its own Issues after its table, matching the independent Holdings views.
Shared account-level issues can appear in each affected section; they are not
merged into one combined list. A holding section with issues remains visible
even when it has no rows. Without a compatible successful report, account
details describe holdings as unknown rather than empty and do not claim that
earlier holdings were retained.

Global and account tables share columns, units, numeric policy, and provenance.
Account and historical details omit ownership columns already established by
their context. In global tables, Account uses compact structure aliases with
their full names preserved in disclosures. Tables scroll horizontally where
needed. Pointer hover, keyboard focus, and click/touch disclosures expose the
same supporting information.

### Balances

Columns are `Platform`, `Identity`, `Account`, `Asset`, `Equity`, `Cash`,
`Price (USD)`, `Equity (USD)`, `Liability`, `Unrealized PnL`, `Risk exposure`,
and `Issues`. Account details start at `Asset`, which shows the native symbol
with a secondary mapping hint. Withdrawable and tradable remain source/API
fields rather than displayed columns.

Issues stays quiet (`—`) when healthy, exposing stale or data issue badges on
hover and disclosing carried-forward source observation times when applicable.
Missing-price hints and page-level Issues remain visible; balances do not add
position-style row issue counts.

Liability is the coin's total debt, so reported unpaid interest is disclosed on
pointer hover, keyboard focus, or click as
`Of which unpaid interest: <amount> <asset>`. It stays inside the liability
rather than adding a column: interest is a component, never a second amount to
add.

Cash is the coin amount held before unrealized profit and loss: `Equity` minus
`Unrealized PnL`. Debt a platform already deducts from equity stays deducted, so
a borrowed coin shows the net amount. It needs no price, so a missing price does
not make it unavailable. Every balances table shows the column, and each row
reads only its own two values: this is a display derivation, not a reported
availability, a withdrawable or tradable amount, or a new stored fact. Accounts
that report no per-asset unrealized PnL — spot, funding, earn, dual investment,
manual, and classic margin balances — show `—` with a disclosure naming the
reason, as does a row whose equity is unknown. A known zero is `0`. The value
keeps its sign without a leading `+`, uses quantity precision, and takes no
profit color. The `Cash` header is plain and has no definition disclosure.

Risk exposure shows the account-level signed coin quantity defined by the
[domain rule](./domain-rules.md#account-level-risk-exposure). It is right
aligned, uses quantity precision, and keeps its sign without a leading `+`; a
known zero is `0`. Profit colors do not apply. Unavailable values are `—` with a
disclosure naming the reason: not a unified account, platform pending, or
unavailable position inputs. The `Risk exposure` header is plain and has no
definition disclosure.

Known values disclose their USD value on pointer hover, keyboard focus, or
click/touch: the signed coin quantity multiplied by the row's displayed Price
(USD). The value is formatted like other USD amounts, preserves its sign, and
takes no profit color. A contract mark price fallback is identified as
`at contract mark price`; a missing or nonpositive price shows
`USD value unavailable: price is missing.` A known zero is `$0`, even without a
price. This is a display derivation, not a USD exposure metric; the column still
shows the signed coin quantity.

Rows for assets with contracts but no nonzero spot balance have zero Equity,
Liability, and Equity (USD) and disclose `Contract only` from the Asset symbol
on hover, focus, or click; their Unrealized PnL is the actual coin-settled
result, with a zero contribution from positions settled in another coin. A
contract mark price fallback is shown with a dotted disclosure on Price that
reads
`No spot price; mark price from <symbol>, shown for reference, not used for valuation.`

### Futures

Columns are `Platform`, `Identity`, `Account`, `Symbol`, `Side`, `Size`,
`Entry price`, `Mark price`, `Liq. price`, `Unrealized PnL`, `Margin`, and
`Issues`.

Entry price and mark price disclose their corresponding USD notional in a
`Notional: $...` popover on hover, focus, or click when their price is
available. Missing prices display a static `—` without popovers; unavailable
notionals display `Notional: —`.

Liquidation price is the platform-reported mark price at which a position or
account may be liquidated. It is displayed only when positive; zero, negative,
and absent values display `—` with a hover, focus, or click explanation. Plutus
never calculates this price.

A positive value's disclosure shows only its distance from the displayed Mark:
`12.4% above Mark`, `9.2% below Mark`, or `At Mark` when equal. The percentage
is a display derivation, not a risk score. The disclosure carries neither the
reported source nor cross or portfolio margin caveats. When Mark is missing or
nonpositive, the price stays plain text with no disclosure. The visible header
is `Liq. price`; its accessible name is `Liquidation price`. Missing values do
not enter Issues and do not make the notional totals incomplete. The compact
account table uses the same column and disclosure.

Symbol disclosures reuse the Catalog futures values in column order: base,
quote, settle, delivery expiry as a portfolio-local time without a timezone
label, then effective contract size and its currency. Linear/inverse payoff and
perpetual/delivery term stay in the header badges. Contract size already
includes any multiplier; a USD face amount is not a dimensionless multiplier.

One-way positions display `Both` with signed size; hedged positions display
`Long` or `Short` with positive size. Unknown historical mode keeps known
direction and positive size with a missing-mode issue. Source direction and
quantity remain unchanged.
[Contract rules](./domain-rules.md#contract-quantities-and-margin) own size,
margin, conversion, and leverage calculations.

Margin displays amount and settle currency on one line. Known amounts and `—`
share the same right edge; the content-sized column has no empty tag slot. The
amount is one keyboard target disclosing a short line such as
`1.88x isolated · PM`, `3x cross · MCM`, or `PM`. The line combines the position
margin setting and any reported or derived leverage with the account token from
[Account aliases](#account-aliases). Missing leverage leaves the known position
setting; an unknown position setting leaves the known account token; both
unknown show `margin mode unavailable`. Symbol details do not repeat leverage;
margin provenance, conversion facts, and unavailable reasons remain in the API.
Mode, leverage, and account token belong together while the visible row
prioritizes `Unrealized PnL` and the margin amount.

An eligible short linear perpetual's `Unrealized PnL` cell is also the target of
a dotted underline disclosure for single-coin leverage. The PnL value, unit,
sign, and profit/loss color do not change. Pointer hover, keyboard focus, and
click or touch open a tooltip with the label and value on one line separated by
one space, for example `Single-coin leverage 1.32x`, never a wide gap or
two-column row. An unavailable ratio shows muted `—` and a second short line
with its reason, such as `Collateral rate unavailable.`. A zero denominator
shows red `∞` without `x`; a negative denominator shows its signed red ratio
such as `-2.35x`. Long, inverse, delivery, and out-of-scope accounts keep the
plain PnL cell without an underline or tooltip.

History never shows the single-coin leverage underline or tooltip, including
when a historical point happens to match the latest stored factor. The same
account detail component suppresses it whenever `historical` is set. Other views
keep unavailable `—` with its reason where the API reports it.

Issues remains quiet (`—`) when healthy, exposing stale or data issue badges on
hover. Badges identify stale data and missing position mode, size, or USD
notional. Failures without rows remain in page-level Issues. Known notionals are
summed after filtering and before pagination; missing required notionals or
missing position-capable accounts make that total incomplete. Balance valuation
omissions alone do not make known contract notional incomplete.

The headline's `Linear` and `Inverse` figures split that total by contract
family. Linear contracts use the recorded mark price; inverse contracts use
their quote face amount, which needs no mark. Both figures are absolute sums
over the same rows, include perpetual and delivery contracts, and never net long
against short. Each family sums its known amounts independently: an unknown
linear notional leaves the linear figure as its known remainder while the shared
total stays incomplete. A family with no known value in an incomplete scope
displays `—`; a confirmed empty family displays `$0`. The split is a notional
reference, not a net position, valuation, or leverage measure.

### Earn and dual investment

Earn columns are `Platform`, `Identity`, `Asset`, `Type`, `Maturity`, `Rate`,
`Amount`, `Rewards`, `Subscribed`, `Status`, and `Issues`. Expanded earn
accounts share this table without repeated platform and identity columns;
balances remain independently visible. Both earn and dual put row-local stale or
data issues in the final Issues column. Status contains product phases only.

Earn type uses `Flexible`, `Fixed`, `Bonded`, `Timed`, and `On-chain`, with
names and lock or redemption rules in details. Count positions, not
subscriptions: rows can be individual positions or product/strategy aggregates.
Multi-asset products stay in one row with separate amounts and qualified
rewards. Failed collection carries forward compatible successful descriptions
with their original observation time; it never fabricates product rows from
balance sums.

Amount, rewards, rate, and maturity follow the
[earn semantic rules](./domain-rules.md#dual-investment-and-earn-completeness).
Show their reported basis and qualifiers; minimum lending preferences, rewards
with unverified scope, and delivery/redemption details belong in disclosures.
Source-unavailable fields remain quiet; metadata faults and stale reports stay
discoverable. A flexible position pledged as loan collateral states the pledged
amount in details, within an amount that already includes it. Platform mappings
own source-field interpretation.

### Loans

Loans has one summary bar and one table. The summary shows the number of
positions, the evaluated point and timezone, and any state badges. It has no
platform list, explanation disclosure, or USD total: Binance does not report a
loan USD value, and platform collateral bases are not comparable. Healthy
summaries show no badges; incomplete and stale states remain visible.

Columns are `Platform`, `Identity`, `Account`, `Loan amount`, `Loan asset`,
`Collateral amount`, `Collateral asset`, `LTV`, `Margin call LTV`,
`Liquidation LTV`, and `Issues`. Amounts and the three LTV percentages are right
aligned like the other numeric columns; asset symbols, ownership columns, and
`Issues` are left aligned. Headers follow their data. Columns are sized in
pixels to their labels and values: each amount ends at its column's right edge
and its asset begins after the asset column's inset, 62 pixels later in account
details and 52 in Holdings, so one row reads as a phrase (`16,250 USDT`).
`Loan asset`, `Collateral asset`, and `Issues` add a left inset (50 pixels in
account details, 40 pixels in Holdings) so their text clears the last column;
`Issues` takes the remaining width. Holdings narrows `Identity` and `Account`
below the other Holdings tables so every column keeps its stated width. Header
labels stay on one line. A multi-asset position keeps one row and one line per
asset in each amount/asset pair; lines align across the row. Platforms appear as
names, without letter marks. There are no row disclosures or detail rows.

LTV, margin call LTV, and liquidation LTV are shown as reported percentages. LTV
is the only current risk value; the other two are platform thresholds. A missing
value is `—`, never 0%. The table has no explanation disclosure. Values are not
colored by risk: the account row and the account-detail risk line carry the
level.

Expanded Loans accounts in Overview and History use the standard account-detail
Balances table and the same Loans table without the `Platform`, `Identity`, and
`Account` columns. The section has no custom header, LTV chip, position count,
or collateral note. Empty, incomplete, and stale states follow the other holding
sections. The table scrolls horizontally at narrow viewports rather than
becoming cards.

## Editing and conflicts

An open editor keeps its draft and the version of the data it presented
together. Background reads cannot replace the draft or advance its write
precondition. Deletion uses the version shown in the confirmation, without
fetching a newer version just before deleting. Successful saves accept the
returned data as the new baseline.

Portfolio settings, capital flow editing, and manual editing require explicit
reload after a version conflict before another save. Reload replaces editable
values with current data; manual additions retain their proposed new record as
defined [above](#manual-editing). Failed reloads retain the draft and blocked
save. Identity and Catalog conflicts close the editor and require reopening the
updated item. Capital flow deletion conflicts close the confirmation and require
reviewing the updated list before a new confirmation.

Capital flow time inputs show and interpret wall times in the portfolio's
timezone at minute-level precision (`YYYY-MM-DD HH:mm`) with a calendar picker,
with the timezone stated beside the input. Reject nonexistent or ambiguous
replacement times, as for [history windows](#history-windows-and-tables). Typed
drafts retain unfinished text. Complete input containing seconds is normalized
to minutes in both the displayed value and submitted draft. Unchanged times
preserve the stored instant and its precision, including during a clock
transition; editing another field does not reinterpret that instant.

## Browser refresh and scrolling

Ordinary iPhone Safari and Android Chrome tabs use native pull-to-refresh on all
mobile pages, including sign-in and settings. Desktop uses browser reload. A
reload reads existing data and never requests a collection cycle; Collect now is
the explicit collection action. There are no page-specific reload buttons or
periodic Overview/Activity list refreshes. Running collection progress,
completion reads, and reads after user mutations remain; scheduled backend
collection is independent.

URL-backed filters and pagination survive reload. Unsaved inputs, tree
expansion, and unshown view memory follow ordinary full reload behavior, without
draft storage or refresh interception. An open page can lag scheduled
collection; its displayed point time remains the reference. When separate reads
refer to different cycles, hide mismatched details and refresh related reads
before showing them together. Committed points themselves do not change.
Portfolio deletion progress polls its small status list until the marked
portfolio disappears; its switcher entry is disabled while deleting.

Page title and navigation stay visible during scrolling. Navigation drawers and
dialogs isolate background scrolling and restore its position after the last
overlay closes. Tables and overlay lists retain their own scrolling. Native
gestures and presentation are browser-controlled; embedded browsers and
home-screen installations are outside acceptance scope. Browser automation can
verify scrolling and reload semantics, but does not establish actual Safari or
Android browser-chrome coverage.

## History windows and tables

History views and capital views default to the rolling last week (seven days).
They expose 1D, 3D, 1W, 2W, 1M, 3M, and 6M shortcuts and populated From / To
controls in the portfolio timezone. Days and weeks are fixed elapsed durations;
months and years preserve local calendar time and clamp to the target month's
last day. Reject ambiguous or nonexistent manually entered wall times
explicitly.

Shortcuts apply immediately; manual edits apply together through Apply. Anchor a
relative window once for all reads while browsing: pagination, detail expansion,
and retries cannot move it. Reload resolves relative windows again; custom
absolute endpoints stay fixed. URLs retain the range, manually selected period,
and independent table pagination.

The portfolio chart uses Raw through three days, Hour through 45 days, and Day
for longer ranges. Hour and Day use the final actual point in each existing
timezone bucket; they never average or synthesize value. Raw points remain
individually accessible in a separate paginated table. Curves ascend in time;
History tables use newest first. Sampling is display-only, not retention or
stored preaggregation. Old raw summaries remain expandable after detail expiry;
show an explicit expiry message and a separate retained-snapshot action. Label
the selected snapshot with its actual timestamp and total, including cross-day
fallback. Never present another point's holdings under the original total.

An expanded point shows the same account detail as Overview: report measures,
balances, earn, dual investment, futures, and report details. Accounts use the
same platform → identity → account tree: platforms and identities start
expanded, account nodes start collapsed, and multiple accounts may stay open.
Account nodes show health badges; identity nodes add issue counts and mark
incomplete subtotals; platform nodes mark incomplete subtotals. Subtotals sum
known values and never treat unknown value as zero, and History omits percentage
badges. Activity cycle details reuse the tree without account-detail expansion;
their account badges keep pointer and keyboard disclosures. Confirmed-empty
accounts at that point are hidden like Overview; the Accounts metric still
counts them. Historical manual quantities come from the point's own reports, not
current edits, and current connection or archive labels do not replace point
facts.

Boundary events use newest collection cycles first, preserving the account order
within each cycle. Their time order is fixed, without a sorting control. Capital
flow and boundary event tables use server pages of 50 rows with Previous / Next
and the full filtered count. Range changes reset their offset; reload retains
URL pagination. Flow writes restart from the first page in the same window;
reads recover an offset that no longer contains rows. A series exceeding its
declared point budget shows an explicit recovery message; all original points
remain available in the raw table.

Capital flows columns are `Effective at`, `Platform`, `Identity`, `Account`,
`Direction`, `Amount`, `Value (USD)`, and `Note`. Unallocated flows display `—`
for platform, identity, and account. Amount combines quantity and canonical
asset symbol. The flow dialog's Account selector labels every option
`Platform · identity · account`, for example `Binance · main · Spot`, so
identities that share a display name across platforms stay distinct. A flow
whose account is no longer offered keeps its stored label, falling back to
`Current account` when the stored platform, identity, or account is unknown.
Boundary events columns are `Evaluated at`, `Platform`, `Identity`, `Account`,
`Direction`, `Value (USD)`, and `Issues`. Issues remains quiet (`—`) during
complete intervals, showing an `Incomplete` badge when incomplete.

The `Valuation points` view shows filters, the full-window chart,
`Period closes`, then raw points. Period closes shares the window. Both calendar
views initially use Day for day/week shortcuts, Week for 1M, and Month for 3M or
6M. Users can override the period; applying a custom window retains it. Calendar
reads calculate whole intersecting periods, not clipped intervals. Shared time
window filters provide shortcut presets and minute-level custom ranges
(`YYYY-MM-DD HH:mm`) with calendar pickers in the portfolio timezone.

Value changes places a range summary below the shared time filters, before its
chart and table. It updates automatically for the applied window, independently
of the calendar period and pagination. Show adjusted USD value change and its
percentage, start and end values with their actual point times, and capital and
boundary flows. There is no separate comparison form or Compute action.

Missing endpoints or two endpoints resolving to the same point show unknown
change and flows (`—`), with the reason visible. Keep the selected window; never
silently shorten it to available history. Known results with incomplete inputs
remain visible with an Incomplete badge. Keep limitations and boundary event
details collapsed until requested. Explain that calendar rows cover whole
periods and their changes may not sum to the range summary. Endpoint selection
and calculation rules belong to
[domain rules](./domain-rules.md#calendar-periods).

Period closes columns are `Period`, `Close (USD)`, `Change (USD)`, and `Issues`.
Raw valuation points columns are `Evaluated at`, `Total (USD)`, `Change (USD)`,
and `Issues`. Value changes columns are `Period`, `Value change (USD)`,
`Close (USD)`, `Flows`, and `Issues`. Point-to-point and period-to-period
movements display directional amounts and percentages. Change retains the
known-total difference when either endpoint valuation point is incomplete, with
an `Incomplete` badge identifying the previous and/or current point. An absent
endpoint displays `—`. Flows consolidates external capital and boundary
movements into compact descriptors. Across History tables, Issues stays quiet
(`—`) during complete intervals, opening badges and diagnostics for missing
periods, incomplete data, or stale accounts.

All three tables default to 20 rows with 10/20/50 choices and a numbered pager.
The page-size control and pager form a footer below their table. The first and
last pages stay visible, the current page keeps two neighbours on each side, and
a skipped run of two or more pages collapses to a static ellipsis; seven or
fewer pages show every page. Page changes keep focus on the pager and announce
the new page and row range through a polite status region. The pager keeps the
place the reader left it: a page change restores the footer's position on screen
by scrolling by the height the new rows add or remove, so the rows move and the
pager does not. Titles are not pinned and scroll out of view above it; rows keep
their heights, and the top one may be clipped by the pane. A server-paged read
keeps the previous page's rows in place, dimmed and marked busy, until the next
page arrives. A short last page keeps its own height instead of being padded to
the page size, so its footer sits directly under the rows. Narrow layouts keep
the numbered pager and drop the page-size control and visible row count, with
the same anchored footer; the status region still announces both. Range changes
reset pagination and open point details; period changes reset only that period
table. Expanding a point cannot reset a page. Raw points have unbounded count
and server pagination; calendar results use the 400-period ceiling and
independent browser pagination, preserving the complete value changes chart.
Read mechanisms belong in
[architecture](./architecture.md#history-windows-and-tables).
