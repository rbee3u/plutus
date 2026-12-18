package okx

import (
	"context"
	"math/big"
	"net/url"
	"slices"
	"strings"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/shared/decimal"
)

type discountRateAccount struct {
	Ccy     string             `json:"ccy"`
	Details []discountRateTier `json:"details"`
}

type discountRateTier struct {
	MinAmt       string `json:"minAmt"`
	MaxAmt       string `json:"maxAmt"`
	DiscountRate string `json:"discountRate"`
}

func discountRateEndpoint(ccy string) endpoint {
	ep := epDiscountRate
	ep.query = "ccy=" + url.QueryEscape(ccy)
	return ep
}

// applyCollateralFactors fetches OKX's public discount-rate tiers for the coins
// whose balances need a single-coin hedge factor. A rate read or malformed
// tier leaves the factor absent instead of failing the account report.
func (a *Adapter) applyCollateralFactors(ctx context.Context, c *client, report *adapter.AccountReport) error {
	if !adapter.SupportedUnifiedAccount(adapter.PlatformOKX, adapter.StructureOKXUnified, report.AccountType) {
		return nil
	}
	bases := adapter.ShortHedgeBaseAssets(report.Positions)
	if len(bases) == 0 {
		return nil
	}
	candidates := make([]string, 0, len(bases))
	quantities := map[string]*big.Rat{}
	for i := range report.Balances {
		balance := &report.Balances[i]
		symbol := strings.ToUpper(strings.TrimSpace(balance.AssetSymbol))
		if !bases[symbol] || balance.UnrealizedPnl == nil {
			continue
		}
		equity, equityOK := decimal.Parse(balance.Equity)
		pnl, pnlOK := decimal.Parse(*balance.UnrealizedPnl)
		if !equityOK || !pnlOK {
			continue
		}
		quantity := new(big.Rat).Sub(equity, pnl)
		if quantity.Sign() <= 0 {
			continue
		}
		if _, exists := quantities[symbol]; !exists {
			candidates = append(candidates, symbol)
		}
		quantities[symbol] = quantity
	}
	slices.Sort(candidates)
	for i, symbol := range candidates {
		if i > 0 {
			if err := a.wait(ctx); err != nil {
				return err
			}
		}
		tiers, ok := readDiscountRate(ctx, c, symbol)
		if !ok {
			continue
		}
		factor, ok := adapter.EffectiveCollateralFactor(quantities[symbol], tiers)
		if !ok {
			continue
		}
		for j := range report.Balances {
			balance := &report.Balances[j]
			if strings.ToUpper(strings.TrimSpace(balance.AssetSymbol)) == symbol {
				balance.CollateralFactor = decimal.FormatPtr(factor)
				break
			}
		}
	}
	return nil
}

// readDiscountRate reads and normalizes one currency's tiers. Any failed
// request, missing row, or malformed tier is unavailable rather than a report
// failure: the collateral rate is supplemental to the report's own facts.
func readDiscountRate(ctx context.Context, c *client, ccy string) ([]adapter.CollateralTier, bool) {
	var rows []discountRateAccount
	if err := c.call(ctx, discountRateEndpoint(ccy), &rows); err != nil {
		return nil, false
	}
	for i := range rows {
		row := &rows[i]
		if !strings.EqualFold(strings.TrimSpace(row.Ccy), ccy) {
			continue
		}
		if len(row.Details) == 0 {
			return nil, false
		}
		tiers := make([]adapter.CollateralTier, 0, len(row.Details))
		for j := range row.Details {
			detail := &row.Details[j]
			floor, floorOK := decimal.Parse(detail.MinAmt)
			rate, rateOK := decimal.Parse(detail.DiscountRate)
			if !floorOK || !rateOK {
				return nil, false
			}
			var cap *big.Rat
			if strings.TrimSpace(detail.MaxAmt) != "" {
				value, ok := decimal.Parse(detail.MaxAmt)
				if !ok {
					return nil, false
				}
				cap = value
			}
			tiers = append(tiers, adapter.CollateralTier{Floor: floor, Cap: cap, Rate: rate})
		}
		slices.SortFunc(tiers, func(a, b adapter.CollateralTier) int { return a.Floor.Cmp(b.Floor) })
		return tiers, true
	}
	return nil, false
}
