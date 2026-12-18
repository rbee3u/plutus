package binance

import (
	"context"
	"math/big"
	"slices"
	"strings"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/shared/decimal"
)

type retailCollateralAsset struct {
	Asset          string                 `json:"asset"`
	CollateralInfo []retailCollateralTier `json:"collateralInfo"`
}

type retailCollateralTier struct {
	TierFloor      string `json:"tierFloor"`
	TierCap        string `json:"tierCap"`
	CollateralRate string `json:"collateralRate"`
	Cum            string `json:"cum"`
}

// applyPMCollateralFactors blends Binance's retail Portfolio Margin tiers by
// the USD value of the coin balance (equity minus its unrealized result). The
// rate endpoint is read only when a qualifying short linear perpetual exists.
// A failed or malformed rate read leaves factors absent, never failing the
// account report.
func (a *Adapter) applyPMCollateralFactors(ctx context.Context, c *client, report *adapter.AccountReport, prices lastPrices) {
	if !adapter.SupportedUnifiedAccount(adapter.PlatformBinance, adapter.StructureBinancePM, report.AccountType) {
		return
	}
	bases := adapter.ShortHedgeBaseAssets(report.Positions)
	if len(bases) == 0 {
		return
	}
	candidates := make([]string, 0, len(bases))
	values := map[string]*big.Rat{}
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
		price, ok := prices.usd(symbol)
		if !ok || price == nil || price.Sign() <= 0 {
			continue
		}
		if _, exists := values[symbol]; !exists {
			candidates = append(candidates, symbol)
		}
		values[symbol] = quantity.Mul(quantity, price)
	}
	if len(candidates) == 0 {
		return
	}
	var rows []retailCollateralAsset
	if err := c.call(ctx, epPMRetailCollateralRate, nil, &rows); err != nil {
		return
	}
	slices.Sort(candidates)
	for _, symbol := range candidates {
		tiers, ok := retailCollateralTiers(rows, symbol)
		if !ok {
			continue
		}
		factor, ok := adapter.EffectiveCollateralFactor(values[symbol], tiers)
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

func retailCollateralTiers(rows []retailCollateralAsset, asset string) ([]adapter.CollateralTier, bool) {
	for i := range rows {
		row := &rows[i]
		if !strings.EqualFold(strings.TrimSpace(row.Asset), asset) {
			continue
		}
		if len(row.CollateralInfo) == 0 {
			return nil, false
		}
		tiers := make([]adapter.CollateralTier, 0, len(row.CollateralInfo))
		for j := range row.CollateralInfo {
			info := &row.CollateralInfo[j]
			floor, floorOK := decimal.Parse(info.TierFloor)
			rate, rateOK := decimal.Parse(info.CollateralRate)
			if !floorOK || !rateOK {
				return nil, false
			}
			var cap *big.Rat
			if strings.TrimSpace(info.TierCap) != "" {
				value, ok := decimal.Parse(info.TierCap)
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
