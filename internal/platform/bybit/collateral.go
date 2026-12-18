package bybit

import (
	"context"
	"math/big"
	"net/url"
	"slices"
	"strings"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/shared/decimal"
)

type collateralResult struct {
	List []collateralCurrency `json:"list"`
}

type collateralCurrency struct {
	Currency            string                 `json:"currency"`
	CollateralRatioList []collateralRatioEntry `json:"collateralRatioList"`
}

type collateralRatioEntry struct {
	MinQty          string `json:"minQty"`
	MaxQty          string `json:"maxQty"`
	CollateralRatio string `json:"collateralRatio"`
}

// applyCollateralFactors reads Bybit's public collateral-ratio tiers for the
// coins whose balances need a single-coin hedge factor. Any failed read stops
// only the factor for that coin, never the account report.
func (a *Adapter) applyCollateralFactors(ctx context.Context, c *client, report *adapter.AccountReport) {
	if !adapter.SupportedUnifiedAccount(adapter.PlatformBybit, adapter.StructureBybitUTA2, report.AccountType) {
		return
	}
	bases := adapter.ShortHedgeBaseAssets(report.Positions)
	if len(bases) == 0 {
		return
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
	for _, symbol := range candidates {
		tiers, ok := readCollateralRatios(ctx, c, symbol)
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
}

func readCollateralRatios(ctx context.Context, c *client, currency string) ([]adapter.CollateralTier, bool) {
	var result collateralResult
	if err := c.call(ctx, epCollateral, url.Values{"currency": {currency}}, &result); err != nil {
		return nil, false
	}
	for i := range result.List {
		row := &result.List[i]
		if !strings.EqualFold(strings.TrimSpace(row.Currency), currency) {
			continue
		}
		if len(row.CollateralRatioList) == 0 {
			return nil, false
		}
		tiers := make([]adapter.CollateralTier, 0, len(row.CollateralRatioList))
		for j := range row.CollateralRatioList {
			entry := &row.CollateralRatioList[j]
			floor, floorOK := decimal.Parse(entry.MinQty)
			rate, rateOK := decimal.Parse(entry.CollateralRatio)
			if !floorOK || !rateOK {
				return nil, false
			}
			var cap *big.Rat
			if strings.TrimSpace(entry.MaxQty) != "" {
				value, ok := decimal.Parse(entry.MaxQty)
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
