package risk

import (
	"math/big"
	"reflect"
	"testing"
)

func rat(value string) *big.Rat {
	parsed, ok := new(big.Rat).SetString(value)
	if !ok {
		panic("bad test ratio " + value)
	}
	return parsed
}

func testPolicy() Policy {
	return Policy{
		RealLeverage:           Limits{Medium: rat("2"), High: rat("3")},
		MaintenanceMarginRatio: Limits{Medium: rat("0.025"), High: rat("0.1")},
	}
}

func text(value string) *string { return &value }

func TestSupportsRatedScopes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		platform, structure, accountType string
		want                             bool
	}{
		{"binance", "binance_pm", "portfolio_margin", true},
		{"binance", "binance_classic", "um_futures", true},
		{"binance", "binance_classic", "cm_futures", false},
		{"binance", "binance_classic", "cross_margin", false},
		{"okx", "okx_unified", "trading", true},
		{"bybit", "bybit_uta_2_0", "unified", true},
		{"kraken", "kraken_unified", "main", true},
		{"kraken", "kraken_separate", "main", false},
		{"kraken", "kraken_separate", "multi_m", true},
		{"manual", "manual", "manual", false},
	} {
		if got := Supports(tc.platform, tc.structure, tc.accountType); got != tc.want {
			t.Fatalf("Supports(%q, %q, %q) = %v, want %v", tc.platform, tc.structure, tc.accountType, got, tc.want)
		}
	}
}

func TestEvaluateThresholdBoundaries(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		facts Facts
		want  Level
	}{
		{"leverage at medium", Facts{AdjustedEquity: text("100"), NotionalsKnown: true, Notionals: []*string{text("200")}}, Medium},
		{"leverage above medium", Facts{AdjustedEquity: text("100"), NotionalsKnown: true, Notionals: []*string{text("200.01")}}, Medium},
		{"leverage at high", Facts{AdjustedEquity: text("100"), NotionalsKnown: true, Notionals: []*string{text("300")}}, High},
		{"leverage above high", Facts{AdjustedEquity: text("100"), NotionalsKnown: true, Notionals: []*string{text("300.01")}}, High},
		{"mmr at medium", Facts{AdjustedEquity: text("100"), MaintenanceMarginRatio: text("0.025")}, Medium},
		{"mmr above medium", Facts{AdjustedEquity: text("100"), MaintenanceMarginRatio: text("0.0251")}, Medium},
		{"mmr at high", Facts{AdjustedEquity: text("100"), MaintenanceMarginRatio: text("0.1")}, High},
		{"mmr above high", Facts{AdjustedEquity: text("100"), MaintenanceMarginRatio: text("0.1001")}, High},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := Evaluate(tc.facts, testPolicy()).Level; got != tc.want {
				t.Fatalf("level = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEvaluateCombinesMetricsByWorstLevel(t *testing.T) {
	t.Parallel()
	facts := Facts{
		AdjustedEquity:         text("100"),
		NotionalsKnown:         true,
		Notionals:              []*string{text("324")},
		MaintenanceMarginRatio: text("0.03100000"),
	}
	got := Evaluate(facts, testPolicy())
	want := Assessment{
		Level: High,
		Factors: []Factor{
			{Metric: MetricRealLeverage, Value: "3.24", Level: High, Threshold: "3"},
			{Metric: MetricMaintenanceMarginRatio, Value: "0.031", Level: Medium, Threshold: "0.025"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("assessment = %+v, want %+v", got, want)
	}
}

func TestEvaluateOrdersFactorsByLevelThenMetric(t *testing.T) {
	t.Parallel()
	facts := Facts{
		AdjustedEquity:         text("100"),
		NotionalsKnown:         true,
		Notionals:              []*string{text("250")},
		MaintenanceMarginRatio: text("0.12"),
	}
	got := Evaluate(facts, testPolicy())
	want := []Factor{
		{Metric: MetricMaintenanceMarginRatio, Value: "0.12", Level: High, Threshold: "0.1"},
		{Metric: MetricRealLeverage, Value: "2.5", Level: Medium, Threshold: "2"},
	}
	if !reflect.DeepEqual(got.Factors, want) {
		t.Fatalf("factors = %+v, want %+v", got.Factors, want)
	}
	if got.Level != High {
		t.Fatalf("level = %q, want HIGH", got.Level)
	}
}

func TestEvaluateNegativeEquityIsHighImmediately(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"-100.5", "-0.000001"} {
		got := Evaluate(Facts{
			AdjustedEquity:         text(value),
			NotionalsKnown:         true,
			Notionals:              []*string{text("25")},
			MaintenanceMarginRatio: text("0.02"),
		}, testPolicy())
		want := Assessment{Level: High, Factors: []Factor{{
			Metric: MetricAdjustedEquity, Value: value, Level: High, Threshold: "0",
		}}}
		// Canonical formatting normalizes "-0.000001"; compare the value separately.
		if got.Level != want.Level || len(got.Factors) != 1 || got.Factors[0].Metric != MetricAdjustedEquity || got.Factors[0].Threshold != "0" {
			t.Fatalf("equity %q assessment = %+v, want adjusted-equity HIGH factor", value, got)
		}
	}
	if got := Evaluate(Facts{AdjustedEquity: text("-0.000001")}, testPolicy()).Factors[0].Value; got != "-0.000001" {
		t.Fatalf("factor value = %q, want canonical -0.000001", got)
	}
}

func TestEvaluateZeroEquity(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		facts Facts
		want  Level
	}{
		{
			name:  "empty account is normal",
			facts: Facts{AdjustedEquity: text("0"), NotionalsKnown: true},
			want:  Normal,
		},
		{
			name:  "zero equity with known exposure is high",
			facts: Facts{AdjustedEquity: text("0"), NotionalsKnown: true, Notionals: []*string{text("25")}},
			want:  High,
		},
		{
			name:  "zero equity with an unknown position read is unrated",
			facts: Facts{AdjustedEquity: text("0")},
			want:  "",
		},
		{
			name:  "zero equity still rates by mmr",
			facts: Facts{AdjustedEquity: text("0"), NotionalsKnown: true, MaintenanceMarginRatio: text("0.03")},
			want:  Medium,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := Evaluate(tc.facts, testPolicy()).Level; got != tc.want {
				t.Fatalf("level = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEvaluateUnknownNeverRatesAsNormal(t *testing.T) {
	t.Parallel()
	for _, facts := range []Facts{
		{},
		{AdjustedEquity: text("100"), Notionals: []*string{nil}},
		{AdjustedEquity: text("100"), Notionals: []*string{text("-1")}},
		{MaintenanceMarginRatio: text("-0.01")},
	} {
		if got := Evaluate(facts, testPolicy()); got.Level != "" {
			t.Fatalf("assessment for %+v = %q, want unrated", facts, got.Level)
		}
	}
}

func TestEvaluateRatedByOneKnownMetric(t *testing.T) {
	t.Parallel()
	got := Evaluate(Facts{MaintenanceMarginRatio: text("0.03")}, testPolicy())
	if got.Level != Medium {
		t.Fatalf("level = %q, want MEDIUM from a known MMR without equity", got.Level)
	}
	if len(got.Factors) != 1 || got.Factors[0].Metric != MetricMaintenanceMarginRatio {
		t.Fatalf("factors = %+v", got.Factors)
	}

	got = Evaluate(Facts{AdjustedEquity: text("100"), NotionalsKnown: true, Notionals: []*string{text("150")}}, testPolicy())
	if got.Level != Normal || len(got.Factors) != 0 {
		t.Fatalf("rated normal = %+v", got)
	}

	// An account with equity and no positions is rated NORMAL at zero leverage.
	got = Evaluate(Facts{AdjustedEquity: text("100"), NotionalsKnown: true}, testPolicy())
	if got.Level != Normal || len(got.Factors) != 0 {
		t.Fatalf("no positions = %+v, want NORMAL", got)
	}
}

func TestMeasureOfRejectsUnknownInputs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		equity   *string
		notional []*string
	}{
		{"missing equity", nil, []*string{text("10")}},
		{"zero equity", text("0"), []*string{text("10")}},
		{"negative equity", text("-1"), []*string{text("10")}},
		{"missing notional", text("10"), []*string{nil}},
		{"negative notional", text("10"), []*string{text("-1")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, ok := MeasureOf(tc.equity, tc.notional); ok {
				t.Fatalf("MeasureOf(%v, %v) accepted unknown inputs", tc.equity, tc.notional)
			}
		})
	}
	if measure, ok := MeasureOf(text("100"), []*string{text("50"), text("150")}); !ok || measure.Leverage.Cmp(big.NewRat(2, 1)) != 0 {
		t.Fatalf("measure = %+v, ok = %v", measure, ok)
	}
	if measure, ok := MeasureOf(text("100"), nil); !ok || measure.Leverage.Sign() != 0 {
		t.Fatalf("no positions measure = %+v, ok = %v", measure, ok)
	}
}
