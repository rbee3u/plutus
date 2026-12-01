// Package leverage owns the real-leverage rule shared by the Overview read
// path and the Telegram risk alert. It is a leaf package so both services can
// depend on it without importing each other.
package leverage

import (
	"math/big"

	"github.com/rbee3u/plutus/internal/shared/decimal"
)

// supportedScopes maps each platform to the account types that expose adjusted
// equity and therefore a real-leverage basis.
var supportedScopes = map[string]map[string]bool{
	"binance": {"portfolio_margin": true},
	"okx":     {"trading": true},
	"bybit":   {"unified": true},
	"kraken":  {"main": true},
}

// Supports reports whether an account scope has an adjusted-equity basis for
// real leverage.
func Supports(platform, accountType string) bool {
	types, ok := supportedScopes[platform]
	return ok && types[accountType]
}

// Measure is one account's real-leverage inputs and result.
type Measure struct {
	Leverage       *big.Rat
	AdjustedEquity *big.Rat
	Notional       *big.Rat
}

// MeasureOf computes absolute position notional divided by adjusted equity. It
// reports false when either input is unknown or outside the rule: a missing or
// nonpositive equity, or any missing, invalid, or negative notional. The ratio
// is not rounded, so a value fractionally above a threshold still counts.
func MeasureOf(adjustedEquity *string, notionals []*string) (Measure, bool) {
	equity, ok := parseRat(adjustedEquity)
	if !ok || equity.Sign() <= 0 {
		return Measure{}, false
	}
	total := decimal.Zero()
	for _, value := range notionals {
		notional, ok := parseRat(value)
		if !ok || notional.Sign() < 0 {
			return Measure{}, false
		}
		total = decimal.Add(total, notional)
	}
	return Measure{Leverage: new(big.Rat).Quo(total, equity), AdjustedEquity: equity, Notional: total}, true
}

// Exceeds reports whether a known ratio is strictly above the threshold.
func Exceeds(ratio, threshold *big.Rat) bool {
	if ratio == nil || threshold == nil {
		return false
	}
	return ratio.Cmp(threshold) > 0
}

// parseRat keeps an unknown value distinct from zero.
func parseRat(value *string) (*big.Rat, bool) {
	if value == nil {
		return nil, false
	}
	return decimal.Parse(*value)
}
