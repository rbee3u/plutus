---
status: superseded
---

# Owner risk configuration

> Superseded by [ADR 0020](./0020-three-risk-levels.md), which replaces the one
> threshold and one Telegram target with two thresholds per metric and two
> independent alert channels.

Overview warns when a supported unified account's real leverage is strictly
above a fixed 3, and [ADR 0016](./0016-telegram-risk-alerts.md) sends the same
condition to Telegram. Its bot token is the `TG_RISK_TOKEN` environment secret
and its chat id is `[telegram] chat_id` in TOML, so changing the delivery
channel needs shell access and a restart. The owner also cannot tune the
warning: the literal `3` is compiled and repeated in Go and TypeScript. The
owner needs to change a delivery channel and a risk appetite without shell
access.

## Decision

Risk settings are per user: one high-leverage threshold and one Telegram
delivery configuration apply to all of that user's portfolios. The threshold
accepts 0.1 to 100 with at most two decimals and defaults to 3, so an upgrade
changes no behavior. One threshold drives both the Overview `High leverage`
warning and the Telegram risk alert.

This reverses [ADR 0010](./0010-environments-and-configuration.md)'s
environment-supplied secret and restart rules for these settings. A delivery
channel and a risk appetite are owner choices, not deployment infrastructure,
and the owner should not need shell access to change them. The bot token still
uses the [ADR 0008](./0008-authentication-and-credentials.md) write-only
credential mechanism rather than a second secret store.

The settings live in the database and are edited in the browser under a new
top-level `Risk` module in the Portfolio navigation group, beside Holdings,
History, and Capital. `Risk` has two subviews: `Exposure` (default) at
`/p/{portfolioId}/risk/exposure`, moved from Holdings, and `Config` at
`/p/{portfolioId}/risk/config`.

The bot token and chat id are owner settings, not process configuration.
`TG_RISK_TOKEN` and `[telegram] chat_id` are removed. `[telegram.proxy]` remains
deployment infrastructure configuration: it is host and network policy, not an
owner preference. The notifier reads the database after every completed
collection cycle, so changing a risk setting needs no restart.

The bot token is write-only. It is sealed with the instance master key using
AES-256-GCM, the same mechanism as connection credentials, before it reaches
SQL; the API never returns it, logs never include it, and replacing it requires
entering the full new token. Sealing before SQL also matters because
[ADR 0012](./0012-process-logging.md) records that SQL logging substitutes
parameter values without redaction: a SQL log can contain the ciphertext but
never the token. Without a master key, a save that includes a bot token is
rejected; clearing the token and saving again persists the other fields.

A `Telegram alerts` switch stops delivery only; the threshold and the Overview
warning are unaffected. Repeat-every-cycle behavior is unchanged: there is no
deduplication or delivery state. A `Send test message` action makes one real
`sendMessage` call with the values currently in the form, falling back to the
stored token when the field is untouched, and reports the bot username, chat
title, and message id; it saves nothing. Removing the stored token is not
offered in this version, so the owner replaces it or turns the switch off.

The high-leverage decision moves server-side. The Overview read returns each
account's `realLeverage` and `highLeverage`; the TypeScript predicate and ratio
computation are deleted, and the portfolio-level "could not be checked" state
becomes an issue code.

The configuration API is user-scoped: `GET /api/v1/risk/config`,
`PUT /api/v1/risk/config` with `If-Edit-Version` (version 0 means no row yet),
and `POST /api/v1/risk/config/telegram/test`. This is the first user-owned
settings resource outside `/auth`; it is an explicit exception to the
portfolio-nested path convention because the setting applies to every portfolio
of the user rather than to one portfolio.

The threshold is interpolated into authored copy instead of the literal `3`. The
Overview response carries the threshold it used, so the sentence becomes
`Real leverage 3.6x is above 3.5x. Add margin to reduce risk.` and the Telegram
line becomes `Real leverage: 3.60x (threshold: above 3.5x)`.

## Consequences

- The notifier reads the database every cycle. Delivery now depends on the
  database and the owner's stored settings, not only on process configuration.
- A missing master key rejects a save that includes a bot token; clearing the
  token and saving again persists the threshold, chat id, and switch. The master
  key that sealed the token must be backed up with the database.
- An upgrade requires deleting `[telegram] chat_id` from TOML. Unknown TOML
  fields fail startup, so the service refuses to start while the old field
  remains. The token must be entered once in `Risk > Config` after the upgrade.
- The local deterministic `leverage-warning` seed still sends real messages when
  alerts are configured, so development should use a test group or turn the
  switch off.
- The Overview warning no longer needs a separate browser read. One server-side
  decision keeps the warning and the alert from drifting, at the cost of
  returning the decision with every Overview read.
- The threshold is one setting for all of a user's portfolios. A user cannot
  choose a different threshold for each portfolio.

## Alternatives

- Database overrides with an environment fallback would create a second
  precedence system, against
  [ADR 0010](./0010-environments-and-configuration.md), and leave ambiguity
  about which value is active.
- Per-portfolio settings would require re-entering the bot token for every
  portfolio, even though delivery is one owner concern.
- Browser-only storage could not deliver an alert while no browser is open.
- Keeping the threshold client-side would duplicate the predicate over a value
  that can now change, and the server could not deliver the same condition.

[Domain rules](../domain-rules.md#account-risk-levels) own warning and delivery
behavior, [presentation](../presentation.md#risk-configuration) owns display,
[development](../development.md#telegram-risk-alerts) owns setup, and
[deployment](../deployment.md#telegram-alerts) owns upgrades.
