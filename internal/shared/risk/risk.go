// Package risk owns the account risk-level rule shared by the Overview read
// path and the Telegram alert notifier. It is a leaf package so both services
// can depend on it without importing each other.
//
// A metric is compared at or above its threshold. The one exception is the
// adjusted-equity rule: negative adjusted equity is HIGH immediately, and a
// zero-equity account with a known positive position notional is HIGH because
// both ratios are undefined and the account is already past liquidation. A
// known empty account with zero equity is NORMAL: it has no exposure and no
// liability. Unknown values never become zero and never rate an account.
package risk

import (
	"math/big"
	"sort"

	"github.com/rbee3u/plutus/internal/shared/decimal"
)

// Level is one account risk level. The zero value means the account could not
// be rated at the valuation point; it is not a fourth risk level.
type Level string

const (
	Normal Level = "NORMAL"
	Medium Level = "MEDIUM"
	High   Level = "HIGH"
)

// Metric identifies one reason an account is at a level.
type Metric string

const (
	MetricRealLeverage           Metric = "REAL_LEVERAGE"
	MetricMaintenanceMarginRatio Metric = "MAINTENANCE_MARGIN_RATIO"
	MetricAdjustedEquity         Metric = "ADJUSTED_EQUITY"
)

// Supports reports whether an account scope is rated. The structure is part of
// the scope: Kraken's unified main and separate Multi-M are both multi-collateral
// wallets, while separate main is a spot wallet. Binance classic COIN-M is not
// rated: /dapi/v1/account reports no account-level equity or maintenance margin.
func Supports(platform, structure, accountType string) bool {
	switch platform {
	case "binance":
		return structure == "binance_pm" && accountType == "portfolio_margin" ||
			structure == "binance_classic" && accountType == "um_futures"
	case "okx":
		return structure == "okx_unified" && accountType == "trading"
	case "bybit":
		return structure == "bybit_uta_2_0" && accountType == "unified"
	case "kraken":
		return structure == "kraken_unified" && accountType == "main" ||
			structure == "kraken_separate" && accountType == "multi_m"
	default:
		return false
	}
}

// Limits are the two thresholds of one metric.
type Limits struct {
	Medium *big.Rat
	High   *big.Rat
}

// Policy is one owner's saved thresholds for every rated account.
type Policy struct {
	RealLeverage           Limits
	MaintenanceMarginRatio Limits
}

// Facts are the retained account facts a rating reads. NotionalsKnown
// distinguishes "the position read succeeded" from "the position read failed";
// an empty known set means the account holds no positions.
type Facts struct {
	AdjustedEquity         *string
	NotionalsKnown         bool
	Notionals              []*string
	MaintenanceMarginRatio *string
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
// is not rounded, so a value at or above a threshold still counts.
func MeasureOf(adjustedEquity *string, notionals []*string) (Measure, bool) {
	equity, ok := parse(adjustedEquity)
	if !ok || equity.Sign() <= 0 {
		return Measure{}, false
	}
	total, ok := sumNotionals(notionals)
	if !ok {
		return Measure{}, false
	}
	return Measure{Leverage: new(big.Rat).Quo(total, equity), AdjustedEquity: equity, Notional: total}, true
}

// sumNotionals adds known nonnegative notionals. Any missing, invalid, or
// negative value makes the whole sum unknown; it is never a partial total.
func sumNotionals(notionals []*string) (*big.Rat, bool) {
	total := decimal.Zero()
	for _, value := range notionals {
		notional, ok := parse(value)
		if !ok || notional.Sign() < 0 {
			return nil, false
		}
		total = decimal.Add(total, notional)
	}
	return total, true
}

// Factor is one reason an account is at or above a threshold.
type Factor struct {
	Metric    Metric
	Value     string
	Level     Level
	Threshold string
}

// Assessment is one account's rating. Level is empty only when the account is
// unrated. Factors hold only MEDIUM and HIGH reasons, highest level first.
type Assessment struct {
	Level   Level
	Factors []Factor
}

// Evaluate applies the owner's policy to one account's retained facts.
func Evaluate(facts Facts, policy Policy) Assessment {
	equity, equityKnown := parse(facts.AdjustedEquity)
	if equityKnown && equity.Sign() < 0 {
		return adjustedEquityHigh(equity)
	}

	assessment := Assessment{}
	if equityKnown && equity.Sign() == 0 {
		if total, known := sumNotionals(facts.Notionals); known {
			switch {
			case facts.NotionalsKnown && total.Sign() > 0:
				return adjustedEquityHigh(equity)
			case facts.NotionalsKnown:
				// A known empty account with zero equity is normal. A known
				// maintenance margin ratio can still raise the level.
				assessment.Level = Normal
			}
		}
	}
	if facts.NotionalsKnown {
		if measure, ok := MeasureOf(facts.AdjustedEquity, facts.Notionals); ok {
			assessment.observe(measure.Leverage, MetricRealLeverage, policy.RealLeverage)
		}
	}
	if ratio, ok := parse(facts.MaintenanceMarginRatio); ok && ratio.Sign() >= 0 {
		assessment.observe(ratio, MetricMaintenanceMarginRatio, policy.MaintenanceMarginRatio)
	}
	sort.SliceStable(assessment.Factors, func(i, j int) bool {
		left, right := assessment.Factors[i], assessment.Factors[j]
		if levelRank(left.Level) != levelRank(right.Level) {
			return levelRank(left.Level) > levelRank(right.Level)
		}
		return metricRank(left.Metric) < metricRank(right.Metric)
	})
	return assessment
}

// adjustedEquityHigh is the immediate HIGH condition for negative equity and a
// zero-equity account with known positive exposure.
func adjustedEquityHigh(equity *big.Rat) Assessment {
	return Assessment{Level: High, Factors: []Factor{{
		Metric:    MetricAdjustedEquity,
		Value:     decimal.Format(equity),
		Level:     High,
		Threshold: "0",
	}}}
}

// observe records one known metric, raising the level to NORMAL on the first
// observation so a fully rated account is distinguishable from an unrated one.
func (a *Assessment) observe(value *big.Rat, metric Metric, limits Limits) {
	level, threshold := levelOf(value, limits)
	if a.Level == "" {
		a.Level = Normal
	}
	if levelRank(level) > levelRank(a.Level) {
		a.Level = level
	}
	if level == Normal {
		return
	}
	a.Factors = append(a.Factors, Factor{
		Metric:    metric,
		Value:     decimal.Format(value),
		Level:     level,
		Threshold: decimal.Format(threshold),
	})
}

// levelOf compares at or above each threshold. Nil limits are ignored so a
// malformed policy never invents a breach.
func levelOf(value *big.Rat, limits Limits) (Level, *big.Rat) {
	if limits.High != nil && value.Cmp(limits.High) >= 0 {
		return High, limits.High
	}
	if limits.Medium != nil && value.Cmp(limits.Medium) >= 0 {
		return Medium, limits.Medium
	}
	return Normal, nil
}

// parse keeps an unknown value distinct from zero.
func parse(value *string) (*big.Rat, bool) {
	if value == nil {
		return nil, false
	}
	return decimal.Parse(*value)
}

func levelRank(level Level) int {
	switch level {
	case High:
		return 2
	case Medium:
		return 1
	case Normal:
		return 0
	default:
		return -1
	}
}

func metricRank(metric Metric) int {
	switch metric {
	case MetricRealLeverage:
		return 0
	case MetricMaintenanceMarginRatio:
		return 1
	case MetricAdjustedEquity:
		return 2
	default:
		return 3
	}
}
