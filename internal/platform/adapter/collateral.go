package adapter

import (
	"math/big"
	"strings"
)

// CollateralTier is one quantity- or value-bounded collateral-rate tier. A nil
// Cap means the tier has no upper bound.
type CollateralTier struct {
	Floor *big.Rat
	Cap   *big.Rat
	Rate  *big.Rat
}

// EffectiveCollateralFactor blends the tiers covering amount and returns the
// weighted factor. Tiers must start at zero, be contiguous, and carry rates
// between zero and one. An amount beyond the last finite tier is unknown
// rather than extrapolated.
func EffectiveCollateralFactor(amount *big.Rat, tiers []CollateralTier) (*big.Rat, bool) {
	if amount == nil || amount.Sign() <= 0 || len(tiers) == 0 {
		return nil, false
	}
	var previous *big.Rat
	for i := range tiers {
		tier := &tiers[i]
		if tier.Floor == nil || tier.Rate == nil || tier.Floor.Sign() < 0 ||
			tier.Rate.Sign() < 0 || tier.Rate.Cmp(big.NewRat(1, 1)) > 0 {
			return nil, false
		}
		if i == 0 {
			if tier.Floor.Sign() != 0 {
				return nil, false
			}
		} else if previous == nil || tier.Floor.Cmp(previous) != 0 {
			return nil, false
		}
		if tier.Cap != nil && tier.Cap.Cmp(tier.Floor) <= 0 {
			return nil, false
		}
		previous = tier.Cap
	}
	sum := new(big.Rat)
	covered := new(big.Rat)
	for i := range tiers {
		tier := &tiers[i]
		if amount.Cmp(tier.Floor) <= 0 {
			continue
		}
		upper := amount
		if tier.Cap != nil && tier.Cap.Cmp(amount) < 0 {
			upper = tier.Cap
		}
		portion := new(big.Rat).Sub(upper, tier.Floor)
		covered.Add(covered, portion)
		sum.Add(sum, new(big.Rat).Mul(portion, tier.Rate))
		if tier.Cap == nil || amount.Cmp(tier.Cap) <= 0 {
			break
		}
	}
	if covered.Cmp(amount) != 0 {
		return nil, false
	}
	return new(big.Rat).Quo(sum, amount), true
}

// ShortHedgeBaseAssets returns the normalized base asset symbols of linear
// perpetual short positions whose quote and settlement assets value in USD.
// These are the coins for which the single-coin hedge ratio needs a platform
// collateral factor; other coins do not cause collateral-rate reads.
func ShortHedgeBaseAssets(positions []Position) map[string]bool {
	out := map[string]bool{}
	for i := range positions {
		position := &positions[i]
		if position.FuturesContract.Kind != KindLinearPerpetual || position.Side != SideShort {
			continue
		}
		if !USDEquivalent(position.FuturesContract.QuoteAssetSymbol) || !USDEquivalent(position.FuturesContract.SettlementAssetSymbol) {
			continue
		}
		base := strings.ToUpper(strings.TrimSpace(position.FuturesContract.BaseAssetSymbol))
		if base != "" {
			out[base] = true
		}
	}
	return out
}
