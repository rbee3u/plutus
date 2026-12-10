package adapter

import (
	"fmt"
	"math/big"

	"github.com/rbee3u/plutus/internal/shared/decimal"
)

// CheckEarnComplete detects unitemized earn value, including auxiliary dual
// holdings. A shortfall above max(1% of |platformUSD|, 1 USD) is unsupported;
// the tolerance absorbs price differences. explained is known USD value that
// the platform includes in its earn bucket but Plutus itemizes in another
// account, such as OKX pledged loan collateral. A shortfall close to it (within
// 3%, at least 1 USD) is expected rather than a missing product. Missing prices
// skip this comparison and leave financial completeness to valuation. See ADR
// 0005.
func CheckEarnComplete(platform Platform, platformUSD *big.Rat, balances []Balance, price func(symbol string) (*big.Rat, bool), explained *big.Rat) error {
	if platformUSD == nil {
		return NewError(ClassNormalization, PlatformName(platform)+" returned no earn valuation.")
	}
	itemized := decimal.Zero()
	for _, balance := range balances {
		amount, ok := decimal.Parse(balance.Equity)
		if !ok {
			return NewError(ClassNormalization, fmt.Sprintf("Earn balance %s is not a decimal.", balance.AssetSymbol))
		}
		unit, ok := price(balance.AssetSymbol)
		if !ok {
			return nil
		}
		itemized = decimal.Add(itemized, decimal.Mul(amount, unit))
	}
	tolerance := new(big.Rat).Quo(decimal.Abs(platformUSD), big.NewRat(100, 1))
	if floor := big.NewRat(1, 1); tolerance.Cmp(floor) < 0 {
		tolerance = floor
	}
	shortfall := decimal.Sub(platformUSD, itemized)
	if shortfall.Cmp(tolerance) <= 0 {
		return nil
	}
	hasExplanation := explained != nil && explained.Sign() > 0
	if hasExplanation {
		explanationTolerance := new(big.Rat).Mul(decimal.Abs(explained), big.NewRat(3, 100))
		if floor := big.NewRat(1, 1); explanationTolerance.Cmp(floor) < 0 {
			explanationTolerance = floor
		}
		if decimal.Abs(decimal.Sub(shortfall, explained)).Cmp(explanationTolerance) <= 0 {
			return nil
		}
	}
	detail := fmt.Sprintf(
		"%s values earn at %s USD, but Plutus can itemize only %s USD",
		PlatformName(platform), platformUSD.FloatString(2), itemized.FloatString(2))
	if hasExplanation {
		detail += fmt.Sprintf(", and %s USD already itemized in another account does not explain the difference", explained.FloatString(2))
	}
	detail += ": an earn product Plutus does not read is held, so earn is kept stale instead of losing that value."
	return NewError(ClassUnsupported, detail)
}
