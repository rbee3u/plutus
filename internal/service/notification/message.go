package notification

import (
	"math/big"
	"strings"
	"time"

	"github.com/rbee3u/plutus/internal/shared/decimal"
	"github.com/rbee3u/plutus/internal/shared/risk"
)

// maxMessageLength leaves room below Telegram's 4096-character limit.
const maxMessageLength = 4000

// formatMessages renders the messages of one alert level, chunking a very large
// account set. Every chunk repeats the level header, the portfolio, the
// valuation point, and the action line.
func formatMessages(portfolioName string, loc *time.Location, evaluatedAt time.Time, level risk.Level, alerts []riskAlert) []string {
	if len(alerts) == 0 {
		return nil
	}
	if loc == nil {
		loc = time.UTC
	}
	header := formatHeader(level) + "\n" + portfolioName + " · " + formatTime(evaluatedAt, loc)
	footer := actionFor(level)
	blocks := make([]string, 0, len(alerts))
	for i := range alerts {
		blocks = append(blocks, formatAlert(&alerts[i], loc))
	}
	chunks := make([]string, 0, 1)
	current := header
	for _, block := range blocks {
		candidate := current + "\n\n" + block
		if len(candidate)+len(footer)+2 > maxMessageLength && current != header {
			chunks = append(chunks, current+"\n\n"+footer)
			current = header + "\n\n" + block
			continue
		}
		current = candidate
	}
	return append(chunks, current+"\n\n"+footer)
}

// formatHeader is the first line of every message and chunk.
func formatHeader(level risk.Level) string {
	if level == risk.High {
		return "Risk critical · HIGH"
	}
	return "Risk warning · MEDIUM"
}

// actionFor is the closing advice of one alert level.
func actionFor(level risk.Level) string {
	if level == risk.High {
		return "Add margin or reduce position size."
	}
	return "Watch this account; no action is required yet."
}

// formatAlert renders one account block: its path, the factors at or beyond a
// threshold, its adjusted equity, and a stale note.
func formatAlert(alert *riskAlert, loc *time.Location) string {
	path := alert.Platform
	if alert.IdentityName != "" {
		path += " / " + alert.IdentityName
	}
	path += " / " + alert.AccountName
	lines := []string{path}
	adjusted := false
	for _, factor := range alert.Factors {
		// A factor below the message's level names that level, so a MEDIUM
		// reason inside a CRITICAL message is not read as a critical threshold.
		label := ""
		if factor.Level != alert.Level {
			label = string(factor.Level) + ", "
		}
		switch factor.Metric {
		case risk.MetricRealLeverage:
			lines = append(lines, "Real leverage: "+formatLeverageValue(factor.Value, factor.Threshold)+" ("+label+"at or above "+formatLeverageThreshold(factor.Threshold)+")")
		case risk.MetricMaintenanceMarginRatio:
			lines = append(lines, "MMR: "+formatRatioValue(factor.Value, factor.Threshold)+" ("+label+"at or above "+formatRatioThreshold(factor.Threshold)+")")
		case risk.MetricLiquidationDistance:
			lines = append(lines, "Liquidation distance: "+formatPercentFactor(factor.Value, factor.Threshold, false)+
				" ("+formatReference(factor.Reference)+label+"at or below "+formatPercentThreshold(factor.Threshold)+")")
		case risk.MetricLoanLTV:
			lines = append(lines, "Loan LTV: "+formatPercentFactor(factor.Value, factor.Threshold, true)+
				" ("+formatReference(factor.Reference)+label+"at or above "+formatPercentThreshold(factor.Threshold)+")")
		case risk.MetricAdjustedEquity:
			lines = append(lines, "Adjusted equity: "+formatUSD(factor.Value)+" ("+label+"at or below $0)")
			adjusted = true
		}
	}
	if !adjusted {
		if value := formatUSDPtr(alert.AdjustedEquity); value != "unknown" {
			lines = append(lines, "Adjusted equity: "+value)
		}
	}
	if alert.Stale {
		if alert.ReportObservedAt != nil {
			lines = append(lines, "Report stale since "+formatTime(*alert.ReportObservedAt, loc))
		} else {
			lines = append(lines, "Report stale.")
		}
	}
	return strings.Join(lines, "\n")
}

// formatLeverageValue keeps at least two decimals, enough precision that a
// value at or above the threshold is visibly so, and the leverage unit.
func formatLeverageValue(value, threshold string) string {
	formatted := formatAboveThreshold(value, threshold, 2)
	if formatted == "unknown" {
		return formatted
	}
	return formatted + "x"
}

// formatRatioValue keeps at least four decimals for the maintenance margin ratio.
func formatRatioValue(value, threshold string) string {
	return formatAboveThreshold(value, threshold, 4)
}

func formatAboveThreshold(value, threshold string, digits int) string {
	parsed, ok := decimal.Parse(value)
	if !ok {
		return "unknown"
	}
	limit, hasLimit := decimal.Parse(threshold)
	if hasLimit {
		for d := digits; d <= 12; d++ {
			candidate := parsed.FloatString(d)
			shown, ok := decimal.Parse(candidate)
			if ok && shown.Cmp(limit) > 0 {
				return candidate
			}
		}
	}
	return decimal.Compact(decimal.Format(parsed))
}

// formatLeverageThreshold renders a leverage threshold with leverage precision.
func formatLeverageThreshold(threshold string) string {
	parsed, ok := decimal.Parse(threshold)
	if !ok {
		return "unknown"
	}
	return decimal.Compact(decimal.Format(parsed)) + "x"
}

// formatReference names the position a factor read, when it has one.
func formatReference(reference string) string {
	if reference == "" {
		return ""
	}
	return reference + ", "
}

// formatPercentFactor renders a ratio as a percentage with at least two
// decimals and enough extra digits that a value on the factor's risky side is
// visibly so: above the threshold for a rising metric, below it for
// liquidation distance.
func formatPercentFactor(value, threshold string, atLeast bool) string {
	parsed, ok := decimal.Parse(value)
	if !ok {
		return "unknown"
	}
	shown := decimal.Mul(parsed, big.NewRat(100, 1))
	limit, hasLimit := decimal.Parse(threshold)
	if hasLimit {
		limit = decimal.Mul(limit, big.NewRat(100, 1))
		for digits := 2; digits <= 12; digits++ {
			candidate := shown.FloatString(digits)
			displayed, ok := decimal.Parse(candidate)
			if !ok {
				break
			}
			if atLeast && displayed.Cmp(limit) > 0 || !atLeast && displayed.Cmp(limit) < 0 {
				return candidate + "%"
			}
		}
	}
	return shown.FloatString(2) + "%"
}

// formatPercentThreshold renders a ratio threshold as a percentage.
func formatPercentThreshold(threshold string) string {
	parsed, ok := decimal.Parse(threshold)
	if !ok {
		return "unknown"
	}
	return decimal.Mul(parsed, big.NewRat(100, 1)).FloatString(2) + "%"
}

// formatRatioThreshold renders an MMR threshold with four decimals so it reads
// in the same scale as the value.
func formatRatioThreshold(threshold string) string {
	parsed, ok := decimal.Parse(threshold)
	if !ok {
		return "unknown"
	}
	return parsed.FloatString(4)
}

// formatUSDPtr renders a known USD amount, leaving an unknown value distinct.
func formatUSDPtr(value *string) string {
	if value == nil {
		return "unknown"
	}
	return formatUSD(*value)
}

// formatUSD renders a known USD amount with two decimals and grouping.
func formatUSD(value string) string {
	parsed, ok := decimal.Parse(value)
	if !ok {
		return "unknown"
	}
	raw := parsed.FloatString(2)
	negative := strings.HasPrefix(raw, "-")
	if negative {
		raw = strings.TrimPrefix(raw, "-")
	}
	parts := strings.SplitN(raw, ".", 2)
	grouped := groupThousands(parts[0]) + "." + parts[1]
	if negative {
		return "-$" + grouped
	}
	return "$" + grouped
}

func groupThousands(value string) string {
	if len(value) <= 3 {
		return value
	}
	var out strings.Builder
	first := len(value) % 3
	if first == 0 {
		first = 3
	}
	out.WriteString(value[:first])
	for i := first; i < len(value); i += 3 {
		out.WriteByte(',')
		out.WriteString(value[i : i+3])
	}
	return out.String()
}

func formatTime(value time.Time, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	return value.In(loc).Format("2006-01-02 15:04") + " (" + loc.String() + ")"
}
