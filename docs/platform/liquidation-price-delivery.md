# Liquidation price delivery: 2026-12-07

This delivery adds the platform-reported `Liq. price` column to every futures
position table and maps Kraken's `liquidation_threshold` from its
`open_positions` WebSocket feed. The price is never calculated. The previous
position table removed the column on 2026-10-19 to compact the table; the new
column is restored with an explicit source, missing-value, and cross-margin
story.

## Scope

- Holdings → Futures, Overview account expansion, and History valuation-point
  account expansion share `POSITION_COLUMNS` and the same disclosure.
- The column sits after `Mark price` and before `Unrealized PnL`. The visible
  header is `Liq. price`; its accessible name is `Liquidation price`.
- A positive reported value displays the shared price format. Hover, focus, or
  click discloses the source, the distance from the displayed Mark price, and a
  cross/portfolio-margin caveat.
- Zero, negative, malformed, and absent values display `—` with a platform and
  margin-mode reason. They do not enter Issues and do not make notional totals
  incomplete.
- Kraken reads `liquidation_threshold` from the authenticated `open_positions`
  feed and matches it to REST positions by instrument and signed `balance`. A
  zero or absent threshold is null. A failed feed read fails the futures
  account's position read and follows compatible stale history.
- No database, OpenAPI, or stored-report change was required; the API already
  exposed `liquidationPrice`.

## Automated verification

The ordered gates passed on 2026-12-07:

`make format && make web && make build && make test && make lint`

This includes all Go packages, 437 Vitest tests including the new liquidation
cases, TypeScript checking, ESLint, and golangci-lint. The full Playwright
Chromium suite passed with 117 tests. A Linux amd64 build passed:

`make build GOOS=linux GOARCH=amd64`

The ordered gates passed again on 2026-12-08 after the subscription
acknowledgement and account-redaction fixes.

Kraken synthetic coverage includes:

- flexible, inverse, and delivery positions matched by instrument and side;
- a zero threshold mapped to null;
- a REST position without a feed row keeping an unknown price;
- a failed feed read failing both wallet families once, with cached error;
- a malformed threshold failing only the affected wallet family;
- recording both the balances and open-positions WebSocket snapshots without a
  REST or Spot key;
- the subscription acknowledgement arriving before the snapshot;
- the integration harness serving the correct feed snapshot.

## Recorded evidence

A reviewed `ws_v1_open_positions` sample was recorded on 2026-12-08 with a
read-only Futures key and promoted to
[evidence](../../internal/platform/kraken/evidence/ws_v1_open_positions.json).
It holds one nonzero flexible short (`PF_HYPEUSD`, balance -148.1) with
`liquidation_threshold` 810.3802414127373. The REST read eight minutes later
matched instrument, side, size, and entry price; the account reference is
redacted. The owner confirmed the recorded threshold is expected.

The first live capture returned only the subscription acknowledgement: the
client accepted any message whose `feed` matched the snapshot name, and Kraken
repeats `open_positions` in the acknowledgement. The client now accepts only an
eventless data message as the snapshot, and the fake feed sends the
acknowledgement before the snapshot as a regression. Live coverage of Coin-M and
vanilla positions remains a gap. The evidence workflow and the platform
verification document own the promotion steps.

## Agent runtime coverage

The embedded SPA was exercised against `plutus_agent` on :8081 with its fake
walkthrough seed:

- Holdings → Futures showed 12 columns and 28 positions. A known Binance
  portfolio-margin position disclosed `23.14% above Mark` and the portfolio
  margin caveat; an OKX portfolio-margin row disclosed the missing-price reason.
  At 1440px the table wrapper measured 1188px against 1158px (30px of horizontal
  scroll); the Issues header was slightly clipped and the page did not overflow.
- Overview account expansion showed the compact nine-column table; keyboard
  focus opened the disclosure and Escape closed it.
- History valuation-point account expansion showed the same compact columns and
  disclosure.
- At 390px the page did not overflow horizontally; the table wrapper scrolled
  and the liquidation header remained reachable.

The runtime seed is synthetic. These checks do not establish live Kraken field
coverage, exchange-app reconciliation, or the recorded evidence listed above.

## Remaining real validation

- Confirm that the feed covers Coin-M/vanilla positions on a live account and
  compare one of those thresholds with the Kraken app; the recorded flexible
  threshold is owner-confirmed.
- Verify the 1280px flat-table scroll with real account aliases and long
  symbols; the review measured 7px at 1440 and 167px at 1280 for representative
  values.
- Migrate the Kraken Derivatives WebSocket feeds to the Unified WebSocket before
  the 2027-03-01 shutdown. The target is code completion by 2027-01-31 and
  verification by 2027-02-15; the Unified positions channel requires a Kraken
  Spot key and token, so futures-only identities need a credential decision.
