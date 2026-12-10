package okx

import (
	"context"
	"maps"
	"math/big"
	"slices"
	"strings"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/shared/decimal"
)

// Flexible Loan reports one order per collateral/loan pair. Collateral is a
// funding-account asset outside the trading account, so the Loans account
// carries both sides. OKX also includes the pledged value in its earn bucket,
// so the same read feeds the Earn completeness check. LTV and its thresholds
// are reported, never calculated.

type flexibleLoanAsset struct {
	Ccy string `json:"ccy"`
	Amt string `json:"amt"`
}

type flexibleLoanOrder struct {
	OrdID                 string              `json:"ordId"`
	LoanNotionalUsd       string              `json:"loanNotionalUsd"`
	LoanData              []flexibleLoanAsset `json:"loanData"`
	CollateralNotionalUsd string              `json:"collateralNotionalUsd"`
	CollateralData        []flexibleLoanAsset `json:"collateralData"`
	CurLTV                string              `json:"curLTV"`
	MarginCallLTV         string              `json:"marginCallLTV"`
	LiqLTV                string              `json:"liqLTV"`
}

func readFlexibleLoans(ctx context.Context, c *client) ([]flexibleLoanOrder, error) {
	var orders []flexibleLoanOrder
	if err := c.call(ctx, epFlexibleLoan, &orders); err != nil {
		return nil, err
	}
	return orders, nil
}

func (a *Adapter) loans(orders []flexibleLoanOrder) (adapter.AccountReport, error) {
	report := adapter.AccountReport{AccountType: TypeLoans, Status: adapter.StatusSucceeded, CollectedAt: a.now()}
	if len(orders) == 0 {
		return report, nil
	}
	collateral := adapter.Totals{}
	debt := adapter.Totals{}
	seen := make(map[string]bool, len(orders))
	for i := range orders {
		order := &orders[i]
		where := epFlexibleLoan.String()
		if strings.TrimSpace(order.OrdID) == "" {
			return adapter.AccountReport{}, adapter.Malformed(where, "loan ordId")
		}
		ltv, err := adapter.ReportedLoanRate(where, "curLTV", order.CurLTV)
		if err != nil {
			return adapter.AccountReport{}, err
		}
		position := adapter.LoanPosition{
			PositionKey:      strings.TrimSpace(order.OrdID),
			LoanAssets:       make([]adapter.LoanAsset, 0, len(order.LoanData)),
			CollateralAssets: make([]adapter.LoanAsset, 0, len(order.CollateralData)),
			LTV:              ltv,
			MarginCallLTV:    adapter.OptionalLoanRate(order.MarginCallLTV),
			LiquidationLTV:   adapter.OptionalLoanRate(order.LiqLTV),
		}
		if err := appendLoanAssets(where, "loan", order.LoanData, &position.LoanAssets); err != nil {
			return adapter.AccountReport{}, err
		}
		if err := appendLoanAssets(where, "collateral", order.CollateralData, &position.CollateralAssets); err != nil {
			return adapter.AccountReport{}, err
		}
		normalized, err := adapter.NormalizeLoanPosition(where, &position)
		if err != nil {
			return adapter.AccountReport{}, err
		}
		if seen[normalized.PositionKey] {
			return adapter.AccountReport{}, adapter.Malformed(where, "duplicate loan order "+normalized.PositionKey)
		}
		seen[normalized.PositionKey] = true
		report.LoanPositions = append(report.LoanPositions, normalized)
		for _, asset := range normalized.LoanAssets {
			amount, _ := decimal.Parse(asset.Amount)
			if err := debt.Add(where, asset.AssetSymbol, amount); err != nil {
				return adapter.AccountReport{}, err
			}
		}
		for _, asset := range normalized.CollateralAssets {
			amount, _ := decimal.Parse(asset.Amount)
			if err := collateral.Add(where, asset.AssetSymbol, amount); err != nil {
				return adapter.AccountReport{}, err
			}
		}
	}
	report.Balances = loanBalances(collateral, debt)
	return report, nil
}

func appendLoanAssets(where, side string, rows []flexibleLoanAsset, out *[]adapter.LoanAsset) error {
	for _, row := range rows {
		ccy := strings.ToUpper(strings.TrimSpace(row.Ccy))
		if ccy == "" {
			return adapter.Malformed(where, side+" currency")
		}
		amount, err := adapter.Decimal(where, side+" amount of "+ccy, row.Amt)
		if err != nil {
			return err
		}
		if amount.Sign() <= 0 {
			return adapter.Malformed(where, "positive "+side+" amount of "+ccy)
		}
		*out = append(*out, adapter.LoanAsset{AssetSymbol: ccy, Amount: decimal.Format(amount)})
	}
	return nil
}

// collateralUSD is the pledged value that OKX includes in its earn bucket and
// that the Loans account already itemizes. It uses OKX's reported notional; a
// missing or invalid value stays unexplained and fails the check rather than
// guessing from a market price.
func collateralUSD(orders []flexibleLoanOrder) *big.Rat {
	total := decimal.Zero()
	for i := range orders {
		order := &orders[i]
		if value, ok := decimal.Parse(order.CollateralNotionalUsd); ok && decimal.Valid(order.CollateralNotionalUsd) && value.Sign() > 0 {
			total = decimal.Add(total, value)
		}
	}
	if total.Sign() <= 0 {
		return nil
	}
	return total
}

func loanBalances(collateral, debt adapter.Totals) []adapter.Balance {
	symbols := make(map[string]struct{}, len(collateral)+len(debt))
	for symbol := range collateral {
		symbols[symbol] = struct{}{}
	}
	for symbol := range debt {
		symbols[symbol] = struct{}{}
	}
	out := make([]adapter.Balance, 0, len(symbols))
	for _, symbol := range slices.Sorted(maps.Keys(symbols)) {
		equity := decimal.Sub(collateral[symbol], debt[symbol])
		liability := debt[symbol]
		if equity.Sign() == 0 && (liability == nil || liability.Sign() == 0) {
			continue
		}
		balance := adapter.Balance{AssetSymbol: symbol, Equity: decimal.Format(equity)}
		if liability != nil && liability.Sign() > 0 {
			balance.Liability = decimal.FormatPtr(liability)
		}
		out = append(out, balance)
	}
	return out
}
