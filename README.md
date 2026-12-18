# Plutus

Plutus is a personal, read-only portfolio observation tool. It collects exchange
balances, positions, and account reports, values them in USD, and shows how the
total changed over time after excluding the owner's transfers in and out.

A user owns one or more portfolios. Each portfolio organizes exchange accounts
as `platform -> identity -> account`; each identity represents one exchange
login with its own read-only credentials.

## Current status

The portfolio application is implemented end to end with a deterministic fake
adapter. Live Binance, OKX, Bybit, and Kraken adapters are also implemented, but
**none has been validated against its exchange app on the test environment**. No
exchange integration is complete yet.

Implemented capabilities:

- Authentication, multiple portfolios, selected accounts, and encrypted
  read-only connections.
- Scheduled and on-demand collection, USD valuation, compatible stale history,
  and explicit incomplete totals.
- Overview ownership tree; balances, futures, earn, dual investment, and loans
  tables; manual balances for API-uncovered quantities. Overview rates a
  supported account as normal, medium, or high risk from real leverage, the
  maintenance margin ratio, liquidation distance, and loan LTV when a metric is
  known, and names accounts it cannot rate; the level shows on the account and
  its visible identity and platform rows. Negative adjusted equity, and zero
  equity with a known open position, is high immediately; a known empty
  zero-equity account stays normal unless a metric reaches a threshold.
- Portfolio risk thresholds under Risk > Config > Portfolio thresholds: medium
  and high thresholds for all four metrics. User alert channels under Risk >
  Config > User alert channels: two independent channels (warning for medium,
  critical for high), each with a sealed, write-only bot token, its chat id, and
  a real delivery test.
- Per-asset risk exposure on supported unified-account balance rows;
  contract-only coins appear as zero-spot rows.
- Holdings > Futures discloses single-coin short-hedge leverage on eligible
  Unrealized PnL cells for supported unified accounts. It uses the account's
  latest effective collateral factor per coin; History hides the disclosure. The
  factor mapping and rate reads have synthetic tests plus 2026-12-18 live
  recordings of the Binance, OKX, and Bybit rate endpoints; exchange-app
  reconciliation remains pending.
- Risk > Exposure shows portfolio exposure by canonical asset across every
  selected account and platform, including funding, earn, dual investment,
  loans, classic margin and futures, Kraken wallets, and manual; partial,
  unknown, stale, missing, and excluded coverage is disclosed. Values are
  reference coin quantities, and a gross USD composition reports stablecoin,
  non-stablecoin, and total exposure value. A hand-entered average cost per
  canonical asset yields a signed holding PnL estimate beside the gross values;
  assets without a cost are left out and the estimate can be partial. None of it
  is a valuation, net-worth total, or liquidation measure.
- Optional Telegram risk alerts deliver each level to its own channel after each
  completed collection cycle.
- Historical points, calendar comparisons, manual capital flows, asset mapping,
  asset exclusions, and audit history.
- Rotating application, access, and SQL logs, plus a deterministic
  [development dataset](./docs/seeds.md).

Remaining work is exchange-app reconciliation and unexercised structures, modes,
and products. Portfolio exposure is covered by unit and temporary-database
tests; it is not yet reconciled against an exchange app. Synthetic tests and
recordings are separate evidence. Coverage:
[Binance](./docs/platform/binance/verification.md),
[OKX](./docs/platform/okx/verification.md),
[Bybit](./docs/platform/bybit/verification.md), and
[Kraken](./docs/platform/kraken/verification.md).

Kraken dual investment remains unsupported; manual can record API-uncovered
principal. See the
[contract review and observed omission](./docs/platform/kraken/verification.md#dual-investment-contract-review).

Loans show platform-reported LTV for Binance Flexible Loan and OKX Flexible
Loan. Recorded responses from 2026-12-09 cover the pledged collateral, the debt,
the reported LTV, and the thresholds; exchange-app reconciliation is still
pending. Binance counts pledged Simple Earn collateral in the Earn account, and
OKX carries it in the Loans account, so neither side is counted twice. Bybit
Crypto Loan is deferred because its read endpoint requires Spot-trade
permission, and Kraken reports no LTV.

The prelaunch database baseline separates immutable observations from derived
valuations. Summaries retain ten years at the default 30-minute collection
interval. Detailed snapshots keep 14 full days and daily archives within that
window; bounded cleanup preserves current and opening-boundary dependencies. See
[the schema decision](./docs/adr/0015-prelaunch-schema.md) and
[reset requirements](./docs/deployment.md#upgrades-and-resets).

## Product scope

Only selected accounts are observed. USD is the valuation currency; USDT and
USDC count as 1 USD. Value change accounts for the owner's transfers and is not
an investment return. Trading, transfers, and trade-history accounting are out
of scope.

See [product scope](./docs/product-scope.md) for supported accounts and
[domain rules](./docs/domain-rules.md) for business rules. The
[glossary](./GLOSSARY.md) defines the canonical terms.

## Quick start

Use the Go toolchain required by [go.mod](./go.mod), Node.js required by
[web/package.json](./web/package.json), Make, and MySQL. Install the pinned
tools and dependencies, with the Go tool installation directory on `PATH`:

```sh
make deps
cp config/local-example.toml config/local.toml
cp config/local-example.env config/local.env
```

For the human's local instance, create MySQL database `plutus_local`, then set
`PLUTUS_DSN` and a unique `PLUTUS_MASTER_KEY` in `config/local.env`. Generate
the master key with `openssl rand -base64 32`. Dev uses the fake adapter without
real exchange keys. Agent sessions use the separate
[agent setup](./docs/development.md#agent-setup) on :8081.

For a fresh local walkthrough, the following command builds the frontend once,
resets `plutus_local`, migrates it, loads the seed data, and starts the service:

```sh
./scripts/local-wipe-and-serve.sh
```

Open [localhost:8080](http://127.0.0.1:8080) and sign in with `alice` /
`Alice=123456`. On subsequent runs, `./scripts/local-serve.sh` keeps the
existing data. Public registration is unavailable; create other users with
`plutus user create`.

See [development](./docs/development.md) for complete setup, configuration,
seeds, and CLI commands, and [deployment](./docs/deployment.md) for remote test
and prod environments and upgrades.

## Documentation

Plutus is a contract-first Go monolith with a versioned JSON API, embedded React
frontend, and externally managed MySQL database.

| Read to                                   | Document                                                                                                                                                                              |
| ----------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Check supported products and boundaries   | [Product scope](./docs/product-scope.md)                                                                                                                                              |
| Understand terminology and business rules | [Glossary](./GLOSSARY.md), [Domain rules](./docs/domain-rules.md)                                                                                                                     |
| Understand display and interaction rules  | [Presentation](./docs/presentation.md)                                                                                                                                                |
| Apply writing and naming case             | [Capitalization](./docs/capitalization.md)                                                                                                                                            |
| Understand the system and its decisions   | [Architecture](./docs/architecture.md), [ADRs](./docs/adr/README.md)                                                                                                                  |
| Set up and develop                        | [Development](./docs/development.md)                                                                                                                                                  |
| Verify a change                           | [Testing](./docs/testing.md)                                                                                                                                                          |
| Deploy and upgrade                        | [Deployment](./docs/deployment.md)                                                                                                                                                    |
| Maintain a platform integration           | Mapping: [Binance](./docs/platform/binance/mapping.md), [OKX](./docs/platform/okx/mapping.md), [Bybit](./docs/platform/bybit/mapping.md), [Kraken](./docs/platform/kraken/mapping.md) |
| Record and review real responses          | [Evidence workflow](./docs/platform/evidence-workflow.md); per-platform verification links above                                                                                      |
| Work as an agent                          | [Agent guidance](./AGENTS.md)                                                                                                                                                         |

Feature delivery reports:
[Positions](./docs/platform/position-presentation-delivery.md),
[Margin](./docs/platform/margin-presentation-delivery.md),
[Earn](./docs/platform/earn-presentation-delivery.md),
[Loans](./docs/platform/loans-delivery.md),
[Single-coin leverage](./docs/platform/single-coin-leverage-delivery.md),
[manual balances](./docs/platform/manual-balances-delivery.md), and
[Proxy](./docs/platform/proxy-verification.md).
