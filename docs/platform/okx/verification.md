# OKX verification

Current evidence and pending exchange-app checks. See the
[adapter mapping](./mapping.md) for field semantics,
[evidence workflow](../evidence-workflow.md) for recording and promotion, and
[earn delivery report](../earn-presentation-delivery.md) for metadata coverage.

## Current evidence

**29 reviewed responses**: 20 recorded and owner-reviewed on 2026-10-01 (12
PM/shared, three MCM, three futures, and two borrowing-enabled Spot responses),
one Flexible Loan response recorded and reviewed on 2026-12-09, and seven
loan-collateral responses recorded and reviewed on 2026-12-10 from a
Multi-currency margin account (`acctLv` 3, `long_short_mode`, read-only), and
one public BTC discount-rate response recorded and reviewed on 2026-12-18.
Configuration directly observes `acctLv` 4, 3, 2, and 1 respectively and
read-only permissions. Main-account ownership remains owner-declared.

PM/MCM observe `net_mode`; futures observes `long_short_mode`,
`mgnIsoMode=auto_transfers_ccy`, and `ctIsoMode=automatic`. PM/MCM include
linear/inverse perpetual/delivery cross positions. Futures includes isolated
same-contract Hedge, cross inverse perpetual, and isolated MARGIN borrowing.
Spot directly observes enabled borrowing with distinct cash, equity, and
liability. Generic wallet, product, and market responses are shared references,
not proof of all account/mode combinations.

## Important observations

- USD-settled linear-delivery metadata has `settleCcy=USD`, `ctVal=0.001`, and
  `ctValCcy=ETH`, while the account position has `ccy=USDC`. Preserve both
  without substituting one currency for the other.
- Public time uses a numeric `code`; other responses use strings. Futures Hedge
  sizes are positive on both sides, so `posSide` supplies direction.
  Inapplicable account and currency fields are blank, not zero. Runtime
  deliberately omits MARGIN rows from contract positions.
- PM cross leverage is zero with blank liquidation price; MCM has populated
  leverage and both blank and populated liquidation fields.
- Savings has USDT/USDC; dual history includes both LIVE directions and SETTLED
  fields. On-chain earn observes only `state=8`. Funding includes BETH, which
  does not imply another ETH staking balance.
- A 2026-12-10 owner-authorized recording showed `details.earn` 47.27 USD while
  Simple Earn flexible, Simple Earn fixed, on-chain earn, and dual investment
  were empty. Flexible Loan collateral was 0.00100545 BTC with
  `collateralNotionalUsd` 48.29 USD. OKX therefore includes pledged loan
  collateral in its earn bucket; the Earn check reconciles it against the Loans
  account. The promoted group also records an empty Simple Earn fixed order
  list, an empty flexible balance, empty on-chain and dual histories, and a
  funding balance of 2 USDT.

## Sanitation and replacements

Configuration UID, mainUID, IP, and label are masked. Market trimming preserves
whole rows, original counts, and held futures contracts. No accepted evidence
was replaced. The 2026-12-10 group promotes the empty earn products, funding,
loan, and valuation responses; the account configuration and trading balance
from the same recording were not promoted because they add no coverage. The
promoted files were scanned for identity, credential, IPv4, and 18-digit
account-id patterns. Corrected futures positions replaced a temporary candidate
missing SHORT before promotion; the accepted balance predates the added SHORT
and is not a matching snapshot. Responses from separate requests are not an
atomic aggregate proof.

The 2026-12-18 public BTC discount-rate response retains all 83 tiers and
contains no identity fields.

## Remaining gaps

- Borrowing-disabled Spot is owner-deferred because no separate disable control
  was found. Enabled borrowing is this account's observed baseline, not a
  universal default.
- Nonzero accrued interest, other spot-margin collateral/mode settings, and
  unobserved contract settings remain gaps.
- On-chain earn lifecycle states beyond the observed state and difficult
  pagination, transient, and refusal responses remain gaps.
- Simple Earn fixed uses the official OKX Agent Trade Kit CLI's
  `simple-earn-fixed/order-list` contract. The promoted 2026-12-10 response is
  empty, so non-empty orders, order retention, undocumented states, and whether
  OKX's earn valuation includes accrued interest remain unobserved.
- The promoted 2026-12-10 Flexible Loan response confirms BTC collateral in the
  earn bucket. Multi-asset collateral, non-BTC discount tiers, and the exact
  collateral valuation basis remain unobserved.
- Futures mode's perpetual samples do not imply observed delivery positions in
  that mode. Exchange-app comparison and complete asset-total reconciliation
  remain pending.
- Loans have recorded evidence from 2026-12-09: one Flexible Loan order with
  `curLTV` `0.7768`, `marginCallLTV` `0.8795`, `liqLTV` `0.9795`, multi-asset
  loan and collateral lists, and `riskWarningData`. The recording confirmed the
  pledged BTC was not in the funding balances, which is why the Loans account
  carries both sides. Exchange-app reconciliation of debt, collateral, LTV, and
  thresholds, and multi-order accounts, remain unvalidated.
- The 2026-12-18 `/api/v5/public/discount-rate-interest-free-quota` BTC
  recording returned 83 contiguous finite tiers; the last caps at 2430 BTC with
  a 0.8 floor. Its `disCcyEq` matches the weighted tier blend (25 BTC gives
  24.4875 BTC equivalent). Amounts above the final cap, other coin schedules,
  multi-currency rate limits, and exchange-app reconciliation remain unverified;
  failed or malformed reads keep the factor absent.

## Interface references

Each interface links its contract, independent synthetic inputs, and reviewed
recordings. Coverage notes below qualify those samples; exact UTC capture times
and trimming details remain in each recording's `recordedAt` and `notes`. Link
labels name file variants; `sample` denotes an unsuffixed file. Sampling
settings do not limit an interface's applicability.

### [`v5: GET /api/v5/account/balance`](https://www.okx.com/docs-v5/en/#trading-account-rest-api-get-balance)

- Synthetic:
  [futures](../../../internal/platform/okx/testdata/api_v5_account_balance.futures.json),
  [mcm](../../../internal/platform/okx/testdata/api_v5_account_balance.mcm.json),
  [pm](../../../internal/platform/okx/testdata/api_v5_account_balance.pm.json),
  [spot](../../../internal/platform/okx/testdata/api_v5_account_balance.spot.json).
- Recorded:
  [pm](../../../internal/platform/okx/evidence/api_v5_account_balance.pm.json);
  PM; four currencies, nonzero HYPE/USDC liabilities; interest is zero;
  [mcm](../../../internal/platform/okx/evidence/api_v5_account_balance.mcm.json),
  MCM; delta fields empty, nonzero HYPE/USDC liabilities, interest zero;
  [futures](../../../internal/platform/okx/evidence/api_v5_account_balance.futures.json),
  futures; nonzero equity/isoEq, account margin and currency liability fields
  empty;
  [spot](../../../internal/platform/okx/evidence/api_v5_account_balance.spot.json),
  Spot with USDT/ETH balances and HYPE liab=0.2; cash/equity distinct, optional
  blanks preserved

### [`v5: GET /api/v5/account/config`](https://www.okx.com/docs-v5/en/#error-code-rest-api)

- Synthetic:
  [bad_signature](../../../internal/platform/okx/testdata/api_v5_account_config.bad_signature.json),
  [futures](../../../internal/platform/okx/testdata/api_v5_account_config.futures.json),
  [invalid_key](../../../internal/platform/okx/testdata/api_v5_account_config.invalid_key.json),
  [mcm](../../../internal/platform/okx/testdata/api_v5_account_config.mcm.json),
  [pm](../../../internal/platform/okx/testdata/api_v5_account_config.pm.json),
  [spot](../../../internal/platform/okx/testdata/api_v5_account_config.spot.json),
  [stale_timestamp](../../../internal/platform/okx/testdata/api_v5_account_config.stale_timestamp.json),
  [wrong_passphrase](../../../internal/platform/okx/testdata/api_v5_account_config.wrong_passphrase.json).
- Recorded:
  [pm](../../../internal/platform/okx/evidence/api_v5_account_config.pm.json);
  PM acctLv=4, net_mode, read_only; identity/IP/label masked;
  [mcm](../../../internal/platform/okx/evidence/api_v5_account_config.mcm.json),
  MCM acctLv=3, net_mode, read_only;
  [futures](../../../internal/platform/okx/evidence/api_v5_account_config.futures.json),
  futures acctLv=2, long_short_mode, auto_transfers_ccy;
  [spot](../../../internal/platform/okx/evidence/api_v5_account_config.spot.json),
  Spot acctLv=1, enableSpotBorrow=true, read_only

### [`v5: GET /api/v5/account/positions`](https://www.okx.com/docs-v5/en/#trading-account-rest-api-get-positions)

- Synthetic:
  [futures](../../../internal/platform/okx/testdata/api_v5_account_positions.futures.json),
  [mcm](../../../internal/platform/okx/testdata/api_v5_account_positions.mcm.json),
  [pm](../../../internal/platform/okx/testdata/api_v5_account_positions.pm.json),
  [spot](../../../internal/platform/okx/testdata/api_v5_account_positions.spot.json).
- Recorded:
  [pm](../../../internal/platform/okx/evidence/api_v5_account_positions.pm.json);
  Five nonzero cross/net positions; linear/inverse perpetual/delivery; lever=0,
  liqPx empty;
  [mcm](../../../internal/platform/okx/evidence/api_v5_account_positions.mcm.json),
  MCM; five cross/net positions, lever=3; liqPx populated on three rows and
  empty on two;
  [futures](../../../internal/platform/okx/evidence/api_v5_account_positions.futures.json),
  futures; same-contract isolated LONG/SHORT, cross inverse SHORT, isolated
  MARGIN HYPE liability

### [`v5: GET /api/v5/asset/asset-valuation`](https://www.okx.com/docs-v5/en/#funding-account-rest-api-get-account-asset-valuation)

- Synthetic:
  [sample](../../../internal/platform/okx/testdata/api_v5_asset_asset_valuation.json).
- Recorded:
  [sample](../../../internal/platform/okx/evidence/api_v5_asset_asset_valuation.json);
  ccy=USDT; earn/funding/trading totals, no aggregate reconciliation. The
  2026-12-09 re-record shows a funding total that matches the unpledged balance
  and not the pledged loan collateral.
  [collateral variant](../../../internal/platform/okx/evidence/api_v5_asset_asset_valuation.collateral.json);
  2026-12-10: earn 47.27, funding 2, trading 7474.32, total 7523.59; the earn
  value matches the pledged BTC, not an earn product.

### [`v5: GET /api/v5/asset/balances`](https://www.okx.com/docs-v5/en/#funding-account-rest-api-get-balance)

- Synthetic:
  [sample](../../../internal/platform/okx/testdata/api_v5_asset_balances.json).
- Recorded:
  [sample](../../../internal/platform/okx/evidence/api_v5_asset_balances.json);
  two nonzero balances after the 2026-12-09 re-record; BTC `bal` excludes the
  pledged loan collateral and `frozenBal` stays zero.
  [collateral variant](../../../internal/platform/okx/evidence/api_v5_asset_balances.collateral.json);
  2026-12-10: USDT 2 only; the pledged BTC is absent from funding.

### [`v5: GET /api/v5/finance/flexible-loan/loan-info`](https://www.okx.com/docs-v5/en/#financial-product-flexible-loan-get-loan-information)

- Synthetic:
  [sample](../../../internal/platform/okx/testdata/api_v5_finance_flexible_loan_loan_info.json).
- Recorded:
  [sample](../../../internal/platform/okx/evidence/api_v5_finance_flexible_loan_loan_info.json)
  — One order `2612090854216717`: USDT debt 2.00000732 against 0.00005545 BTC,
  `curLTV` 0.7768, `marginCallLTV` 0.8795, `liqLTV` 0.9795, plus
  `riskWarningData`.
  [collateral variant](../../../internal/platform/okx/evidence/api_v5_finance_flexible_loan_loan_info.collateral.json);
  2026-12-10: one order with USDT debt 2.00019765 against 0.00100545 BTC,
  `collateralNotionalUsd` 48.2897888, and `curLTV` 0.0415. The pledged value
  appears in the earn valuation above.

### [`v5: GET /api/v5/finance/savings/balance`](https://www.okx.com/docs-v5/en/#financial-product-simple-earn-flexible-get-saving-balance)

- Synthetic:
  [sample](../../../internal/platform/okx/testdata/api_v5_finance_savings_balance.json).
- Recorded:
  [sample](../../../internal/platform/okx/evidence/api_v5_finance_savings_balance.json);
  USDT/USDC flexible principal, earnings, loan/pending amounts.
  [empty variant](../../../internal/platform/okx/evidence/api_v5_finance_savings_balance.empty.json);
  2026-12-10: no flexible balance.

### `v5: GET /api/v5/finance/simple-earn-fixed/order-list`

- Synthetic:
  [sample](../../../internal/platform/okx/testdata/api_v5_finance_simple_earn_fixed_order_list.sample.json).
- Recorded:
  [empty](../../../internal/platform/okx/evidence/api_v5_finance_simple_earn_fixed_order_list.json);
  2026-12-10: no fixed orders. The response contract and rate limit come from
  the
  [official OKX Agent Trade Kit CLI](https://github.com/okx/agent-skills/blob/master/skills/okx-cex-earn/SKILL.md);
  non-empty orders and exchange-app reconciliation remain open.

### [`v5: GET /api/v5/finance/sfp/dcd/order-history`](https://www.okx.com/docs-v5/en/#financial-product-dual-investment-get-order-history)

- Synthetic:
  [sample](../../../internal/platform/okx/testdata/api_v5_finance_sfp_dcd_order_history.json),
  [put](../../../internal/platform/okx/testdata/api_v5_finance_sfp_dcd_order_history.put.json).
- Recorded:
  [sample](../../../internal/platform/okx/evidence/api_v5_finance_sfp_dcd_order_history.json);
  limit=100; LIVE Buy Low/Sell High together and a SETTLED product.
  [empty variant](../../../internal/platform/okx/evidence/api_v5_finance_sfp_dcd_order_history.empty.json);
  2026-12-10: no dual orders.

### [`v5: GET /api/v5/finance/staking-defi/orders-active`](https://www.okx.com/docs-v5/en/#financial-product-on-chain-earn-get-active-orders)

- Synthetic:
  [sample](../../../internal/platform/okx/testdata/api_v5_finance_staking_defi_orders_active.json).
- Recorded:
  [sample](../../../internal/platform/okx/evidence/api_v5_finance_staking_defi_orders_active.json);
  USDT investData amt=5, defi, state=8.
  [empty variant](../../../internal/platform/okx/evidence/api_v5_finance_staking_defi_orders_active.empty.json);
  2026-12-10: no active on-chain orders.

### [`v5: GET /api/v5/market/tickers`](https://www.okx.com/docs-v5/en/#order-book-trading-market-data-get-tickers)

- Synthetic:
  [sample](../../../internal/platform/okx/testdata/api_v5_market_tickers.json).
- Recorded:
  [sample](../../../internal/platform/okx/evidence/api_v5_market_tickers.json);
  instType=SPOT; four of 1148 rows retained

### [`v5: GET /api/v5/public/instruments`](https://www.okx.com/docs-v5/en/#public-data-rest-api-get-instruments)

- Synthetic:
  [futures](../../../internal/platform/okx/testdata/api_v5_public_instruments.futures.json),
  [swap](../../../internal/platform/okx/testdata/api_v5_public_instruments.swap.json).
- Recorded:
  [swap](../../../internal/platform/okx/evidence/api_v5_public_instruments.swap.json),
  [futures](../../../internal/platform/okx/evidence/api_v5_public_instruments.futures.json);
  5/494 and 4/254 rows retained, including every held contract

### [`v5: GET /api/v5/public/discount-rate-interest-free-quota`](https://www.okx.com/docs-v5/en/#public-data-rest-api-get-discount-rate-and-interest-free-quota)

Public, signed=false, 2 requests per 2 seconds per IP. It is called per currency
only for positive-`Q` coins needed by qualifying short linear perpetuals.

- Synthetic:
  [BTC](../../../internal/platform/okx/testdata/api_v5_public_discount_rate_interest_free_quota.BTC.json).
- Recorded:
  [BTC](../../../internal/platform/okx/evidence/api_v5_public_discount_rate_interest_free_quota.btc.json)
  — public response; 83 finite BTC tiers, `minAmt` 0 through `maxAmt` 2430,
  discount rates 0.98 to 0.8; `disCcyEq` confirms the weighted blend.

### [`v5: GET /api/v5/public/time`](https://www.okx.com/docs-v5/en/#public-data-rest-api-system-time)

- Synthetic:
  [sample](../../../internal/platform/okx/testdata/api_v5_public_time.json).
- Recorded:
  [sample](../../../internal/platform/okx/evidence/api_v5_public_time.json);
  Numeric code 0, unlike string code on the other eleven responses

## Exchange-app validation checklist

Status: pending. This is an acceptance procedure, not a record of completed
checks. Recorded evidence and synthetic tests do not establish a reconciled
account total. Human operators execute it on the remote test environment; agent
sessions remain limited to the isolated development instance.

Run on the test environment against the OKX app on the same account, within a
few minutes of a collection.

**Every margin mode:**

1. **Identity**: validation stores the UID shown under the app's profile, and
   the identity shows the margin mode that matches the app's account mode.
2. **Trading equity**: `Equity` equals the trading account's total equity in
   USD.
3. **Trading balances**: each coin's equity matches the app's per-coin equity in
   the trading account, including unrealized PnL.
4. **Positions**: every open swap and futures position appears with the same
   direction, size in contracts, entry price, and mark price.
5. **Funding**: coin amounts match the funding account.
6. **Earn and dual investment**: ordinary earn contains Simple Earn flexible,
   Simple Earn fixed, and on-chain earn. Dual investment contains each
   outstanding subscription at its invested principal, with a separate position
   showing target, expiry, rate, and state. Their combined value matches the
   platform earn aggregate. Pledged Flexible Loan collateral appears in Loans,
   not Earn, even though OKX's earn valuation includes it; the Earn check must
   remain successful. BETH and OKSOL appear under `trading` or `funding`, not
   `earn`.
7. **Account values**: the calculated USD values of `funding` and `earn` are
   within about 0.1% of the app's USD valuation of each account.

**Per margin mode:**

8. **Portfolio margin and Multi-currency margin**: `AdjEq` equals the adjusted
   equity and `Margin ratio` the margin ratio the app shows, possibly as a
   percentage. In portfolio margin, cross positions show no leverage and no
   liquidation price. Each coin's `Liability` equals the app's liability for it,
   interest included; with an isolated-margin position open, confirm that the
   currency's `liab` also covers the isolated borrowing, which Plutus does not
   read separately.
9. **Spot mode**: with spot borrowing on, `AdjEq` and `Margin ratio` match the
   app. Each borrowed coin shows its borrowing, interest included, and its
   interest alone. Without borrowing, the margin figures may stay empty.
10. **Futures mode**: account-level margin figures stay empty. Spot margin
    borrowings appear neither as balances' liabilities nor as positions, but the
    coin equities still add up to the total equity.

**Changes and failures:**

11. **Mode switch**: after switching the account mode in the app, the next cycle
    reports the new margin mode with no failed account, and the audit log
    records the change.
12. **Dual investment across a settlement**: if an order settles during
    acceptance, note whether its principal dips or counts twice between the
    settlement and the funding payout. Confirm the next cycle is correct.
13. **Earn check**: holding an earn product Plutus does not itemize, such as
    Shark Fin, turns `earn` stale with an `unsupported` detail naming OKX's and
    Plutus's amounts, provided OKX counts the product in its earn valuation.
14. **Failures**: removing the server IP from the key's whitelist sets the
    connection `invalid` with a `50110` detail at the next cycle. Restoring it
    and validating again resumes collection.
15. **Other modes**: once sub-accounts in Spot mode, futures mode, and
    Multi-currency margin have their own read-only keys, enter each as an
    identity and repeat 1–10.
