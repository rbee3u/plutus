---
status: superseded
---

# Telegram high-leverage alerts

> Superseded by [ADR 0020](./0020-three-risk-levels.md), which rates three
> levels from two metrics and delivers each alert level to its own channel.

Overview already marks a supported unified account whose known real leverage is
strictly above the configured threshold, which defaults to 3. The owner asked
for the same risk to arrive without keeping a browser open, so the server
optionally sends it to a Telegram group.

## Decision

After a successful valuation point commits, the collection runner invokes an
optional notifier with the portfolio and cycle. The notifier reads the point's
account valuations and each supported account's stored positions and applies the
same predicate as Overview: a known source report, positive adjusted equity,
every position notional known, and an unrounded ratio strictly above the
configured threshold (default 3). A stale known value qualifies; an unknown
value does not. One plain-text message per portfolio lists every affected
account without a parent ratio.

The alert repeats after every completed cycle while the condition holds. There
is no deduplication, delivery state, outbox, or recovery message. A send failure
is logged and never changes the cycle result; the next cycle naturally retries.

The bot token and chat id are owner settings stored in the database and edited
in the browser under `Risk > Config`; the threshold is configured there too.
[ADR 0019](./0019-owner-risk-configuration.md) records the move. Telegram has
its own explicit `[telegram.proxy]` policy with the same validation as
`collection.proxy`, defaulting to direct; it never reads proxy environment
variables. The high-leverage decision now lives server-side: Overview returns
each supported account's real leverage and warning flag, so the rule is
implemented once in Go, covered by boundary tests, and exercised end to end by
an integration test.

## Consequences

- The owner receives a proactive message even when no browser is open.
- Every cycle is independent, so a persistent breach produces a message every
  cycle (normally every 30 minutes). Restarts and cycle replays can duplicate a
  message; a failed send is simply retried by the next cycle.
- The notification is not a margin call, liquidation prediction, monitoring
  service, or durable delivery record.
- One server-side predicate now supplies both the Overview warning and the
  alert, so boundary and integration tests cover one implementation instead of
  two.
- The local deterministic `leverage-warning` seed sends real messages when the
  feature is configured, so development should use a test group or turn alerts
  off.

## Alternatives

A transactional outbox with a drainer would provide durable at-least-once
delivery, and a state table could suppress repeated reminders. Both add a
migration, retention, and retry machinery that the owner deferred for this first
version. A browser-triggered alert would miss the case where the page is closed.
