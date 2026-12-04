package notification

import (
	"strings"
	"testing"
	"time"

	"github.com/rbee3u/plutus/internal/shared/risk"
)

func value(text string) *string { return &text }

func TestFormatMessagesMedium(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 2, 3, 45, 0, 0, time.UTC)
	loc := time.FixedZone("CST", 8*60*60)
	alerts := []riskAlert{{
		Level:          risk.Medium,
		Platform:       "OKX",
		IdentityName:   "main",
		AccountName:    "Trading",
		AdjustedEquity: value("12480.20"),
		Factors: []risk.Factor{{
			Metric: risk.MetricMaintenanceMarginRatio, Value: "0.0261", Level: risk.Medium, Threshold: "0.025",
		}},
	}}
	messages := formatMessages("Main portfolio", loc, at, risk.Medium, alerts)
	if len(messages) != 1 {
		t.Fatalf("messages = %d", len(messages))
	}
	for _, part := range []string{
		"Risk warning · MEDIUM",
		"Main portfolio · 2026-12-02 11:45",
		"OKX / main / Trading",
		"MMR: 0.0261 (at or above 0.0250)",
		"Adjusted equity: $12,480.20",
		"Watch this account; no action is required yet.",
	} {
		if !strings.Contains(messages[0], part) {
			t.Fatalf("missing %q in:\n%s", part, messages[0])
		}
	}
}

func TestFormatMessagesNegativeEquity(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 2, 3, 45, 0, 0, time.UTC)
	alerts := []riskAlert{{
		Level:          risk.High,
		Platform:       "Binance",
		IdentityName:   "main",
		AccountName:    "Portfolio margin",
		AdjustedEquity: value("-1234.5"),
		Factors: []risk.Factor{{
			Metric: risk.MetricAdjustedEquity, Value: "-1234.5", Level: risk.High, Threshold: "0",
		}},
	}}
	messages := formatMessages("Main portfolio", time.UTC, at, risk.High, alerts)
	if len(messages) != 1 {
		t.Fatalf("messages = %d", len(messages))
	}
	message := messages[0]
	for _, part := range []string{
		"Risk critical · HIGH",
		"Adjusted equity: -$1,234.50 (at or below $0)",
		"Add margin or reduce position size.",
	} {
		if !strings.Contains(message, part) {
			t.Fatalf("missing %q in:\n%s", part, message)
		}
	}
	if strings.Count(message, "Adjusted equity:") != 1 {
		t.Fatalf("adjusted equity appears twice:\n%s", message)
	}
}

func TestFormatMessagesChunksLargeSets(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 2, 3, 45, 0, 0, time.UTC)
	alerts := make([]riskAlert, 0, 120)
	for i := 0; i < 120; i++ {
		alerts = append(alerts, riskAlert{
			Level: risk.Medium, Platform: "Binance", IdentityName: "main", AccountName: "Portfolio margin",
			Factors: []risk.Factor{{
				Metric: risk.MetricRealLeverage, Value: "2.5", Level: risk.Medium, Threshold: "2",
			}},
		})
	}
	messages := formatMessages("Main portfolio", time.UTC, at, risk.Medium, alerts)
	if len(messages) < 2 {
		t.Fatalf("chunks = %d, want several", len(messages))
	}
	for _, message := range messages {
		if !strings.HasPrefix(message, "Risk warning · MEDIUM") {
			t.Fatalf("chunk lost its header:\n%s", message)
		}
		if !strings.HasSuffix(message, "Watch this account; no action is required yet.") {
			t.Fatalf("chunk lost its footer:\n%s", message)
		}
		if len(message) > maxMessageLength {
			t.Fatalf("chunk length = %d", len(message))
		}
	}
}

func TestFormatAboveThreshold(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value, threshold string
		digits           int
		want             string
	}{
		{"3.24", "3", 2, "3.24"},
		{"3.0001", "3", 2, "3.0001"},
		{"2.5", "2", 2, "2.50"},
		{"0.031", "0.025", 4, "0.0310"},
		{"0.0251", "0.025", 4, "0.0251"},
		{"0.02501", "0.025", 4, "0.02501"},
	} {
		if got := formatAboveThreshold(tc.value, tc.threshold, tc.digits); got != tc.want {
			t.Errorf("formatAboveThreshold(%q, %q, %d) = %q, want %q", tc.value, tc.threshold, tc.digits, got, tc.want)
		}
	}
	if got := formatLeverageThreshold("3.5"); got != "3.5x" {
		t.Errorf("leverage threshold = %q", got)
	}
	if got := formatRatioThreshold("0.1"); got != "0.1000" {
		t.Errorf("ratio threshold = %q", got)
	}
}

func TestFormatMessagesLabelsLowerLevelFactors(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 2, 3, 45, 0, 0, time.UTC)
	alerts := []riskAlert{{
		Level:        risk.High,
		Platform:     "Binance",
		IdentityName: "main",
		AccountName:  "Portfolio margin",
		Factors: []risk.Factor{
			{Metric: risk.MetricRealLeverage, Value: "3.24", Level: risk.High, Threshold: "3"},
			{Metric: risk.MetricMaintenanceMarginRatio, Value: "0.031", Level: risk.Medium, Threshold: "0.025"},
		},
	}}
	message := formatMessages("Main portfolio", time.UTC, at, risk.High, alerts)[0]
	for _, part := range []string{
		"Real leverage: 3.24x (at or above 3x)",
		"MMR: 0.0310 (MEDIUM, at or above 0.0250)",
	} {
		if !strings.Contains(message, part) {
			t.Fatalf("missing %q in:\n%s", part, message)
		}
	}
}
