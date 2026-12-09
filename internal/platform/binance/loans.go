package binance

import (
	"context"
	"maps"
	"math/big"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/shared/decimal"
)

// Flexible Loan v2 is the only retail crypto-loan product Binance still
// supports; the Stable Rate endpoints were retired in 2024. Loan collateral
// stays in Simple Earn, so the Loans account carries only the debt. LTV and its
// thresholds are reported, never calculated.

type flexibleLoanOrder struct {
	LoanCoin         string `json:"loanCoin"`
	TotalDebt        string `json:"totalDebt"`
	CollateralCoin   string `json:"collateralCoin"`
	CollateralAmount string `json:"collateralAmount"`
	CurrentLTV       string `json:"currentLTV"`
}

type flexibleLoanOrdersPage struct {
	Rows  []flexibleLoanOrder `json:"rows"`
	Total int                 `json:"total"`
}

type flexibleLoanCollateral struct {
	CollateralCoin string `json:"collateralCoin"`
	InitialLTV     string `json:"initialLTV"`
	MarginCallLTV  string `json:"marginCallLTV"`
	LiquidationLTV string `json:"liquidationLTV"`
}

type flexibleLoanCollateralPage struct {
	Rows  []flexibleLoanCollateral `json:"rows"`
	Total int                      `json:"total"`
}

func flexibleLoanOrdersQuery(current int) url.Values {
	return url.Values{"current": {strconv.Itoa(current)}, "limit": {strconv.Itoa(pageSize)}}
}

type loanThreshold struct {
	marginCall  *string
	liquidation *string
}

func (a *Adapter) loans(ctx context.Context, c *client) (adapter.AccountReport, error) {
	rows, err := a.flexibleLoanOrders(ctx, c)
	if err != nil {
		return adapter.AccountReport{}, err
	}
	if len(rows) == 0 {
		return adapter.AccountReport{AccountType: TypeLoans, Status: adapter.StatusSucceeded, CollectedAt: a.now()}, nil
	}
	thresholds := a.flexibleLoanThresholds(ctx, c)
	report := adapter.AccountReport{AccountType: TypeLoans, Status: adapter.StatusSucceeded, CollectedAt: a.now()}
	debt := adapter.Totals{}
	seen := make(map[string]bool, len(rows))
	for i := range rows {
		row := &rows[i]
		where := epFlexibleLoanOrders.String()
		loanCoin, err := coin(where, row.LoanCoin)
		if err != nil {
			return adapter.AccountReport{}, err
		}
		loanCoin = strings.ToUpper(loanCoin)
		collateralCoin, err := coin(where, row.CollateralCoin)
		if err != nil {
			return adapter.AccountReport{}, err
		}
		collateralCoin = strings.ToUpper(collateralCoin)
		totalDebt, err := adapter.Decimal(where, "totalDebt of "+loanCoin, row.TotalDebt)
		if err != nil {
			return adapter.AccountReport{}, err
		}
		if totalDebt.Sign() <= 0 {
			return adapter.AccountReport{}, adapter.Malformed(where, "positive totalDebt of "+loanCoin)
		}
		collateralAmount, err := adapter.Decimal(where, "collateralAmount of "+collateralCoin, row.CollateralAmount)
		if err != nil {
			return adapter.AccountReport{}, err
		}
		if collateralAmount.Sign() <= 0 {
			return adapter.AccountReport{}, adapter.Malformed(where, "positive collateralAmount of "+collateralCoin)
		}
		ltv, err := adapter.ReportedLoanRate(where, "currentLTV of "+loanCoin, row.CurrentLTV)
		if err != nil {
			return adapter.AccountReport{}, err
		}
		position := adapter.LoanPosition{
			PositionKey:      loanCoin + "/" + collateralCoin,
			LoanAssets:       []adapter.LoanAsset{{AssetSymbol: loanCoin, Amount: decimal.Format(totalDebt)}},
			CollateralAssets: []adapter.LoanAsset{{AssetSymbol: collateralCoin, Amount: decimal.Format(collateralAmount)}},
			LTV:              ltv,
		}
		if threshold, ok := thresholds[collateralCoin]; ok {
			position.MarginCallLTV = threshold.marginCall
			position.LiquidationLTV = threshold.liquidation
		}
		normalized, err := adapter.NormalizeLoanPosition(where, &position)
		if err != nil {
			return adapter.AccountReport{}, err
		}
		if seen[normalized.PositionKey] {
			return adapter.AccountReport{}, adapter.Malformed(where, "duplicate loan position "+normalized.PositionKey)
		}
		seen[normalized.PositionKey] = true
		report.LoanPositions = append(report.LoanPositions, normalized)
		if err := debt.Add(where, loanCoin, totalDebt); err != nil {
			return adapter.AccountReport{}, err
		}
	}
	for _, symbol := range slices.Sorted(maps.Keys(debt)) {
		d := debt[symbol]
		report.Balances = append(report.Balances, adapter.Balance{
			AssetSymbol: symbol,
			Equity:      decimal.Format(new(big.Rat).Neg(d)),
			Liability:   decimal.FormatPtr(d),
		})
	}
	return report, nil
}

func (a *Adapter) flexibleLoanOrders(ctx context.Context, c *client) ([]flexibleLoanOrder, error) {
	var out []flexibleLoanOrder
	for current := 1; current <= 1000; current++ {
		var page flexibleLoanOrdersPage
		if err := c.call(ctx, epFlexibleLoanOrders, flexibleLoanOrdersQuery(current), &page); err != nil {
			return nil, err
		}
		out = append(out, page.Rows...)
		if len(page.Rows) == 0 || len(out) >= page.Total {
			return out, nil
		}
	}
	return nil, adapter.Malformed(epFlexibleLoanOrders.String(), "loan page limit")
}

// flexibleLoanThresholds is optional display metadata. A failed or partial
// response leaves the affected threshold unknown instead of failing the loan.
func (a *Adapter) flexibleLoanThresholds(ctx context.Context, c *client) map[string]loanThreshold {
	var page flexibleLoanCollateralPage
	if err := c.call(ctx, epFlexibleLoanCollateral, nil, &page); err != nil {
		return nil
	}
	out := make(map[string]loanThreshold, len(page.Rows))
	for i := range page.Rows {
		row := &page.Rows[i]
		symbol := strings.ToUpper(strings.TrimSpace(row.CollateralCoin))
		if symbol == "" {
			continue
		}
		out[symbol] = loanThreshold{
			marginCall:  adapter.OptionalLoanRate(row.MarginCallLTV),
			liquidation: adapter.OptionalLoanRate(row.LiquidationLTV),
		}
	}
	return out
}
