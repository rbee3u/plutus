// Package risk owns the account risk-level rule shared by the Overview read
// path and the Telegram alert notifier. It is a leaf package so both services
// can depend on it without importing each other.
//
// A metric is compared at or above its threshold, except liquidation distance,
// which is compared at or below: a small gap to the reported liquidation price
// is the risky end of that metric, and a position at or past that price on the
// losing side has zero distance and is HIGH. The adjusted-equity rule is the
// other special case: negative adjusted equity is HIGH immediately, and a
// zero-equity
// account with a known positive position notional is HIGH because the ratios
// are undefined and the account is already past liquidation. A known empty
// account with zero equity is NORMAL: it has no exposure and no liability.
// Unknown values never become zero and never rate an account.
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
	MetricLiquidationDistance    Metric = "LIQUIDATION_DISTANCE"
	MetricLoanLTV                Metric = "LOAN_LTV"
	MetricAdjustedEquity         Metric = "ADJUSTED_EQUITY"
)

// SupportsPositions reports whether an account scope is rated by position
// metrics: real leverage, the maintenance margin ratio, and liquidation
// distance. The structure is part of the scope: Kraken's unified main and
// separate Multi-M are both multi-collateral wallets, while separate main is a
// spot wallet. Binance classic COIN-M is not rated: /dapi/v1/account reports no
// account-level equity or maintenance margin.
func SupportsPositions(platform, structure, accountType string) bool {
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

// SupportsLoans reports whether an account scope is rated by its reported loan
// LTV. Only the loan adapters that collect LTV qualify: Binance Flexible Loan
// on both structures and OKX Flexible Loan. Bybit and Kraken do not report an
// LTV Plutus collects.
func SupportsLoans(platform, structure, accountType string) bool {
	if accountType != "loans" {
		return false
	}
	switch platform {
	case "binance":
		return structure == "binance_pm" || structure == "binance_classic"
	case "okx":
		return structure == "okx_unified"
	default:
		return false
	}
}

// Limits are the two thresholds of one metric. The high threshold is the worse
// value: above the medium threshold for a rising metric, below it for
// liquidation distance.
type Limits struct {
	Medium *big.Rat
	High   *big.Rat
}

// Policy is one owner's saved thresholds for every rated account.
type Policy struct {
	RealLeverage           Limits
	MaintenanceMarginRatio Limits
	LiquidationDistance    Limits
	LoanLTV                Limits
}

// PositionPrices are the reported prices and direction a liquidation distance
// reads. Side is "long" or "short"; an unknown side falls back to the absolute
// gap. The reference names the position in a factor; it is display-only.
type PositionPrices struct {
	Side             string
	MarkPrice        *string
	LiquidationPrice *string
	Reference        string
}

// LoanLTV is one loan position's platform-reported LTV. A nil Value is unknown.
type LoanLTV struct {
	Value     *string
	Reference string
}

// Facts are the retained account facts a rating reads. NotionalsKnown
// distinguishes "the position read succeeded" from "the position read failed";
// an empty known set means the account holds no positions. Positions are the
// same read's prices, and LoansKnown distinguishes a successful loan read from
// a failed one; an empty known loan set means the account has no loan
// positions.
type Facts struct {
	AdjustedEquity         *string
	NotionalsKnown         bool
	Notionals              []*string
	MaintenanceMarginRatio *string
	Positions              []PositionPrices
	LoansKnown             bool
	LoanLTVs               []LoanLTV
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

// DistanceOf computes the gap between a position's Mark and its reported
// liquidation price, as a share of Mark. A position at or past its reported
// price on the losing side — a long whose liquidation price is at or above
// Mark, or a short at or below it — has no distance left and reports zero, so
// the closest-position rule rates it HIGH. An unknown side uses the absolute
// gap, so a missing direction never invents a crossing. It reports false when
// either price is unknown or nonpositive: a reported zero is unknown, and
// Plutus never computes a liquidation price itself. The ratio is not rounded,
// so a value at or below a threshold still counts.
func DistanceOf(side string, markPrice, liquidationPrice *string) (*big.Rat, bool) {
	mark, ok := parse(markPrice)
	if !ok || mark.Sign() <= 0 {
		return nil, false
	}
	liquidation, ok := parse(liquidationPrice)
	if !ok || liquidation.Sign() <= 0 {
		return nil, false
	}
	gap := new(big.Rat).Sub(liquidation, mark)
	if crossed(side, gap) {
		return decimal.Zero(), true
	}
	gap.Abs(gap)
	return gap.Quo(gap, mark), true
}

// crossed reports whether the reported liquidation price is at or past Mark on
// the side that loses: a long's liquidation price at or above Mark, or a short's
// at or below it. An unknown side never reports a crossing.
func crossed(side string, liquidationMinusMark *big.Rat) bool {
	switch side {
	case "long":
		return liquidationMinusMark.Sign() >= 0
	case "short":
		return liquidationMinusMark.Sign() <= 0
	default:
		return false
	}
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

// closestDistance is the smallest known distance across positions. A position
// with a missing price does not participate; the first of equal distances in
// input order supplies the reference. A crossed position reports zero, so it
// wins and names the pair that is at or past its reported price.
func closestDistance(positions []PositionPrices) (*big.Rat, string, bool) {
	var closest *big.Rat
	var reference string
	for _, position := range positions {
		distance, ok := DistanceOf(position.Side, position.MarkPrice, position.LiquidationPrice)
		if !ok {
			continue
		}
		if closest == nil || distance.Cmp(closest) < 0 {
			closest, reference = distance, position.Reference
		}
	}
	return closest, reference, closest != nil
}

// highestLoanLTV is the largest known LTV across loan positions. A missing LTV
// does not participate; the first of equal values in input order supplies the
// reference.
func highestLoanLTV(values []LoanLTV) (*big.Rat, string, bool) {
	var highest *big.Rat
	var reference string
	for _, value := range values {
		ltv, ok := parse(value.Value)
		if !ok || ltv.Sign() < 0 {
			continue
		}
		if highest == nil || ltv.Cmp(highest) > 0 {
			highest, reference = ltv, value.Reference
		}
	}
	return highest, reference, highest != nil
}

// Factor is one reason an account is at or beyond a threshold. Reference names
// the position a position-level metric read (empty for account-level metrics).
type Factor struct {
	Metric    Metric
	Value     string
	Level     Level
	Threshold string
	Reference string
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
			assessment.observe(measure.Leverage, MetricRealLeverage, policy.RealLeverage, atLeast, "")
		}
		if distance, reference, ok := closestDistance(facts.Positions); ok {
			assessment.observe(distance, MetricLiquidationDistance, policy.LiquidationDistance, atMost, reference)
		}
	}
	if ratio, ok := parse(facts.MaintenanceMarginRatio); ok && ratio.Sign() >= 0 {
		assessment.observe(ratio, MetricMaintenanceMarginRatio, policy.MaintenanceMarginRatio, atLeast, "")
	}
	if facts.LoansKnown {
		if ltv, reference, ok := highestLoanLTV(facts.LoanLTVs); ok {
			assessment.observe(ltv, MetricLoanLTV, policy.LoanLTV, atLeast, reference)
		} else if len(facts.LoanLTVs) == 0 && assessment.Level == "" {
			// A successful loan read with no positions has no debt to rate.
			assessment.Level = Normal
		}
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

// comparison is the safe direction of one metric: a rising metric breaches at
// or above its threshold, and liquidation distance breaches at or below.
type comparison int

const (
	atLeast comparison = iota
	atMost
)

// observe records one known metric, raising the level to NORMAL on the first
// observation so a fully rated account is distinguishable from an unrated one.
func (a *Assessment) observe(value *big.Rat, metric Metric, limits Limits, direction comparison, reference string) {
	level, threshold := levelOf(value, limits, direction)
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
		Reference: reference,
	})
}

// levelOf compares on the metric's risky side. Nil limits are ignored so a
// malformed policy never invents a breach.
func levelOf(value *big.Rat, limits Limits, direction comparison) (Level, *big.Rat) {
	breached := func(threshold *big.Rat) bool {
		if threshold == nil {
			return false
		}
		if direction == atMost {
			return value.Cmp(threshold) <= 0
		}
		return value.Cmp(threshold) >= 0
	}
	if breached(limits.High) {
		return High, limits.High
	}
	if breached(limits.Medium) {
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
	case MetricLiquidationDistance:
		return 2
	case MetricLoanLTV:
		return 3
	case MetricAdjustedEquity:
		return 4
	default:
		return 5
	}
}
