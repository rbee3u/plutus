package binance

import (
	"context"
	"encoding/json"
	"maps"
	"slices"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/shared/decimal"
)

// Classic trading keeps cross margin, isolated margin, USDⓈ-M futures, and COIN-M futures in
// separate wallets, each its own account. Binance reports no USD equity for any of them, so every
// account's value is calculated from its balances and its equity stays null.

// marginAsset is one coin of a margin wallet: a cross margin userAssets row, or the base or quote
// side of an isolated margin pair.
type marginAsset struct {
	Asset    string `json:"asset"`
	Free     string `json:"free"`
	Locked   string `json:"locked"`
	Borrowed string `json:"borrowed"`
	Interest string `json:"interest"`
	NetAsset string `json:"netAsset"`
}

type crossMarginAccount struct {
	Created     *bool         `json:"created"`
	MarginLevel string        `json:"marginLevel"`
	UserAssets  []marginAsset `json:"userAssets"`
}

// crossMargin maps the cross margin wallet. Binance's margin level, total asset ÷ total liability
// where higher is safer, is retained as reported; Binance uses 999 when nothing is borrowed.
// A margin account that was never created is empty.
func (a *Adapter) crossMargin(ctx context.Context, c *client) (adapter.AccountReport, error) {
	var account crossMarginAccount
	if err := c.call(ctx, epCrossMargin, nil, &account); err != nil {
		return adapter.AccountReport{}, err
	}
	report := adapter.AccountReport{AccountType: TypeCrossMargin, Status: adapter.StatusSucceeded, CollectedAt: a.now()}
	if account.Created != nil && !*account.Created {
		return report, nil
	}
	if _, err := adapter.OptionalDecimal(epCrossMargin.String(), "marginLevel", account.MarginLevel); err != nil {
		return adapter.AccountReport{}, err
	}
	report.ReportedMarginRatio = adapter.Plain(account.MarginLevel)
	totals := newMarginTotals()
	for i := range account.UserAssets {
		if err := totals.add(epCrossMargin, &account.UserAssets[i]); err != nil {
			return adapter.AccountReport{}, err
		}
	}
	report.Balances = totals.balances()
	return report, nil
}

type isolatedMarginAccount struct {
	Assets []struct {
		Base  marginAsset `json:"baseAsset"`
		Quote marginAsset `json:"quoteAsset"`
	} `json:"assets"`
}

// isolatedMargin maps the isolated margin wallet. Every pair holds its base and quote coins apart
// from the other pairs; the account sums one coin across all pairs, so it appears once however
// many pairs hold it.
func (a *Adapter) isolatedMargin(ctx context.Context, c *client) (adapter.AccountReport, error) {
	var account isolatedMarginAccount
	if err := c.call(ctx, epIsolatedMargin, nil, &account); err != nil {
		return adapter.AccountReport{}, err
	}
	totals := newMarginTotals()
	for i := range account.Assets {
		for _, side := range []*marginAsset{&account.Assets[i].Base, &account.Assets[i].Quote} {
			if err := totals.add(epIsolatedMargin, side); err != nil {
				return adapter.AccountReport{}, err
			}
		}
	}
	return adapter.AccountReport{AccountType: TypeIsolatedMargin, Status: adapter.StatusSucceeded, CollectedAt: a.now(), Balances: totals.balances()}, nil
}

// marginTotals sums margin wallet rows by coin. A coin's equity is its netAsset, the free and
// locked amount less the borrowed principal and interest, and may be negative. Its liability is
// the total debt, the borrowed principal plus the accrued interest that Binance reports beside it.
type marginTotals struct {
	net, borrowed, interest adapter.Totals
}

func newMarginTotals() *marginTotals {
	return &marginTotals{net: adapter.Totals{}, borrowed: adapter.Totals{}, interest: adapter.Totals{}}
}

func (t *marginTotals) add(ep endpoint, row *marginAsset) error {
	where := ep.String()
	parsed, nonzero, err := amounts(where, map[string]string{
		"free": row.Free, "locked": row.Locked, "borrowed": row.Borrowed, "interest": row.Interest, "netAsset": row.NetAsset,
	})
	if err != nil || !nonzero {
		return err
	}
	net, err := adapter.Decimal(where, "netAsset", row.NetAsset)
	if err != nil {
		return err
	}
	if err := t.net.Add(where, row.Asset, net); err != nil {
		return err
	}
	if err := t.borrowed.Add(where, row.Asset, parsed["borrowed"]); err != nil {
		return err
	}
	return t.interest.Add(where, row.Asset, parsed["interest"])
}

// balances returns one balance per coin with a nonzero equity, liability, or interest, ordered by
// coin.
func (t *marginTotals) balances() []adapter.Balance {
	out := make([]adapter.Balance, 0, len(t.net))
	for _, symbol := range slices.Sorted(maps.Keys(t.net)) {
		if t.net[symbol].Sign() == 0 && t.borrowed[symbol].Sign() == 0 && t.interest[symbol].Sign() == 0 {
			continue
		}
		out = append(out, adapter.Balance{
			AssetSymbol: symbol,
			Equity:      decimal.Format(t.net[symbol]),
			Liability:   decimal.FormatPtr(decimal.Add(t.borrowed[symbol], t.interest[symbol])),
			Interest:    decimal.FormatPtr(t.interest[symbol]),
		})
	}
	return out
}

// futuresAccount is /fapi/v3/account or /dapi/v1/account. Total figures are in
// USD; single-asset USDⓈ-M may omit them.
type futuresAccount struct {
	TotalInitialMargin string                   `json:"totalInitialMargin"`
	TotalMaintMargin   string                   `json:"totalMaintMargin"`
	TotalMarginBalance string                   `json:"totalMarginBalance"`
	AvailableBalance   string                   `json:"availableBalance"`
	Assets             []futuresAsset           `json:"assets"`
	Positions          []futuresAccountPosition `json:"positions"`
}

type futuresAccountPosition struct {
	Symbol                string `json:"symbol"`
	PositionSide          string `json:"positionSide"`
	PositionAmt           string `json:"positionAmt"`
	PositionInitialMargin string `json:"positionInitialMargin"`
	IsolatedWallet        string `json:"isolatedWallet"`
	Isolated              *bool  `json:"isolated"`
}

type futuresAsset struct {
	Asset             string `json:"asset"`
	WalletBalance     string `json:"walletBalance"`
	UnrealizedProfit  string `json:"unrealizedProfit"`
	MarginBalance     string `json:"marginBalance"`
	AvailableBalance  string `json:"availableBalance"`
	MaxWithdrawAmount string `json:"maxWithdrawAmount"`
}

// umFutures maps the USDⓈ-M futures wallet. In Multi-Assets Mode its margin assets form one pool
// and Binance reports USD account figures for it; in Single-Asset Mode the totals cover USDT only,
// and they are retained only when the response supplies them.
func (a *Adapter) umFutures(ctx context.Context, c *client) (adapter.AccountReport, error) {
	var mode struct {
		MultiAssets *bool `json:"multiAssetsMargin"`
	}
	if err := c.call(ctx, epUMMultiAssets, nil, &mode); err != nil {
		return adapter.AccountReport{}, err
	}
	if mode.MultiAssets == nil {
		return adapter.AccountReport{}, adapter.Malformed(epUMMultiAssets.String(), "multiAssetsMargin")
	}
	var account futuresAccount
	if err := c.call(ctx, epUMAccount, nil, &account); err != nil {
		return adapter.AccountReport{}, err
	}
	var rows []positionRisk
	if err := c.call(ctx, epUMPositionRisk, nil, &rows); err != nil {
		return adapter.AccountReport{}, err
	}
	if err := withLeverage(ctx, c, rows); err != nil {
		return adapter.AccountReport{}, err
	}
	report := adapter.AccountReport{AccountType: TypeUMFutures, Status: adapter.StatusSucceeded, CollectedAt: a.now()}
	isolated := hasOpenIsolatedPosition(rows)
	if *mode.MultiAssets {
		if err := mapMultiAssets(&account, isolated, &report); err != nil {
			return adapter.AccountReport{}, err
		}
	} else if err := mapOptionalFuturesFigures(epUMAccount.String(), &account, isolated, &report); err != nil {
		return adapter.AccountReport{}, err
	}
	var err error
	if report.Balances, err = mapFuturesAssets(epUMAccount, account.Assets); err != nil {
		return adapter.AccountReport{}, err
	}
	if report.Positions, err = a.positions(ctx, c, positionSource{marketUM, epUMPositionRisk, rows}); err != nil {
		return adapter.AccountReport{}, err
	}
	return report, nil
}

// mapMultiAssets retains the USD account measures of Multi-Assets Mode.
// Ratios are read-model calculations, not platform-reported observations. With
// an open isolated position, Binance reports the requirements for cross
// positions only, so they stay unknown instead of understating the account.
func mapMultiAssets(account *futuresAccount, isolated bool, report *adapter.AccountReport) error {
	where := epUMAccount.String()
	for name, value := range map[string]string{
		"totalMarginBalance": account.TotalMarginBalance, "totalInitialMargin": account.TotalInitialMargin,
		"totalMaintMargin": account.TotalMaintMargin, "availableBalance": account.AvailableBalance,
	} {
		if _, err := adapter.Decimal(where, name, value); err != nil {
			return err
		}
	}
	report.AdjustedEquity = adapter.Plain(account.TotalMarginBalance)
	report.AvailableEquity = adapter.Plain(account.AvailableBalance)
	if !isolated {
		report.InitialMarginRequirementUSD = adapter.Plain(account.TotalInitialMargin)
		report.MaintenanceMarginRequirementUSD = adapter.Plain(account.TotalMaintMargin)
	}
	return nil
}

// mapOptionalFuturesFigures retains whichever USDⓈ-M account figures a
// single-asset wallet reports. An absent field stays unknown instead of becoming
// zero. With an open isolated position, Binance reports the requirements for
// cross positions only, so they stay unknown.
func mapOptionalFuturesFigures(where string, account *futuresAccount, isolated bool, report *adapter.AccountReport) error {
	for _, field := range []struct {
		name, raw   string
		requirement bool
		dst         **string
	}{
		{"totalMarginBalance", account.TotalMarginBalance, false, &report.AdjustedEquity},
		{"availableBalance", account.AvailableBalance, false, &report.AvailableEquity},
		{"totalInitialMargin", account.TotalInitialMargin, true, &report.InitialMarginRequirementUSD},
		{"totalMaintMargin", account.TotalMaintMargin, true, &report.MaintenanceMarginRequirementUSD},
	} {
		parsed, err := adapter.OptionalDecimal(where, field.name, field.raw)
		if err != nil {
			return err
		}
		if isolated && field.requirement {
			continue
		}
		*field.dst = adapter.Reported(field.raw, parsed)
	}
	return nil
}

// hasOpenIsolatedPosition reports whether a risk row is an open isolated
// position. The account totals then cover cross positions only.
func hasOpenIsolatedPosition(rows []positionRisk) bool {
	for i := range rows {
		row := &rows[i]
		if row.MarginType != "isolated" {
			continue
		}
		if amount, ok := decimal.Parse(row.PositionAmt); ok && amount.Sign() != 0 {
			return true
		}
	}
	return false
}

// cmFutures maps the COIN-M futures wallet, where every margin coin stands
// alone. /dapi/v1/account exposes no account-level equity or maintenance margin,
// so this wallet stays outside the risk rating.
func (a *Adapter) cmFutures(ctx context.Context, c *client) (adapter.AccountReport, error) {
	var account futuresAccount
	if err := c.call(ctx, epCMAccount, nil, &account); err != nil {
		return adapter.AccountReport{}, err
	}
	var rows []positionRisk
	if err := c.call(ctx, epCMPositionRisk, nil, &rows); err != nil {
		return adapter.AccountReport{}, err
	}
	withCMRequirements(rows, account.Positions)
	report := adapter.AccountReport{AccountType: TypeCMFutures, Status: adapter.StatusSucceeded, CollectedAt: a.now()}
	var err error
	if report.Balances, err = mapFuturesAssets(epCMAccount, account.Assets); err != nil {
		return adapter.AccountReport{}, err
	}
	if report.Positions, err = a.positions(ctx, c, positionSource{marketCM, epCMPositionRisk, rows}); err != nil {
		return adapter.AccountReport{}, err
	}
	return report, nil
}

// mapFuturesAssets maps the margin assets of a futures wallet. A coin's equity is its margin
// balance, the wallet balance plus unrealized PnL, and may be negative. Binance lists every
// margin asset; rows that hold nothing are omitted.
func mapFuturesAssets(ep endpoint, rows []futuresAsset) ([]adapter.Balance, error) {
	where := ep.String()
	out := make([]adapter.Balance, 0, len(rows))
	for i := range rows {
		row := &rows[i]
		parsed, nonzero, err := amounts(where, map[string]string{
			"walletBalance": row.WalletBalance, "unrealizedProfit": row.UnrealizedProfit, "marginBalance": row.MarginBalance,
		})
		if err != nil {
			return nil, err
		}
		if !nonzero {
			continue
		}
		symbol, err := coin(where, row.Asset)
		if err != nil {
			return nil, err
		}
		equity, err := adapter.Decimal(where, "marginBalance", row.MarginBalance)
		if err != nil {
			return nil, err
		}
		if _, _, err := amounts(where, map[string]string{"availableBalance": row.AvailableBalance, "maxWithdrawAmount": row.MaxWithdrawAmount}); err != nil {
			return nil, err
		}
		out = append(out, adapter.Balance{
			AssetSymbol:         symbol,
			Equity:              decimal.Format(equity),
			UnrealizedPnl:       decimal.FormatPtr(parsed["unrealizedProfit"]),
			AvailableToTrade:    adapter.Plain(row.AvailableBalance),
			AvailableToWithdraw: adapter.Plain(row.MaxWithdrawAmount),
		})
	}
	return out, nil
}

// withLeverage fills in the leverage /fapi/v3/positionRisk no longer reports from the account's
// symbol configuration, read once and only when a position is open. A symbol missing from the
// configuration keeps a null leverage.
func withLeverage(ctx context.Context, c *client, rows []positionRisk) error {
	open := false
	for i := range rows {
		if amount, ok := decimal.Parse(rows[i].PositionAmt); ok && amount.Sign() != 0 {
			open = true
			break
		}
	}
	if !open {
		return nil
	}
	var configs []struct {
		Symbol     string      `json:"symbol"`
		Leverage   json.Number `json:"leverage"`
		MarginType string      `json:"marginType"`
	}
	if err := c.call(ctx, epUMSymbolConfig, nil, &configs); err != nil {
		return err
	}
	leverage := make(map[string]string, len(configs))
	modes := make(map[string]string, len(configs))
	for _, config := range configs {
		leverage[config.Symbol] = config.Leverage.String()
		modes[config.Symbol] = config.MarginType
	}
	for i := range rows {
		rows[i].MarginType = modes[rows[i].Symbol]
		if rows[i].Leverage == "" {
			rows[i].Leverage = leverage[rows[i].Symbol]
		}
	}
	return nil
}

// withCMRequirements aligns only an unambiguous account row with the risk row.
// Different sizes may reflect a non-atomic read; they cannot supply this margin.
func withCMRequirements(rows []positionRisk, account []futuresAccountPosition) {
	for i := range rows {
		row := &rows[i]
		row.PositionInitialMargin = ""
		var match *futuresAccountPosition
		count := 0
		for j := range account {
			candidate := &account[j]
			if candidate.Symbol == row.Symbol && candidate.PositionSide == row.PositionSide {
				match = candidate
				count++
			}
		}
		if count != 1 {
			continue
		}
		qty, valid := decimal.Parse(row.PositionAmt)
		other, compatible := decimal.Parse(match.PositionAmt)
		if !valid || !compatible || qty.Cmp(other) != 0 {
			continue
		}
		row.PositionInitialMargin = match.PositionInitialMargin
		if row.IsolatedWallet == "" {
			row.IsolatedWallet = match.IsolatedWallet
		}
		if row.MarginType == "" && match.Isolated != nil {
			row.MarginType = "cross"
			if *match.Isolated {
				row.MarginType = "isolated"
			}
		}
	}
}
