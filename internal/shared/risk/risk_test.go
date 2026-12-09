package risk

import (
	"math/big"
	"reflect"
	"testing"

	"github.com/rbee3u/plutus/internal/shared/decimal"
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
		LiquidationDistance:    Limits{Medium: rat("0.5"), High: rat("0.2")},
		LoanLTV:                Limits{Medium: rat("0.7"), High: rat("0.8")},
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
		if got := SupportsPositions(tc.platform, tc.structure, tc.accountType); got != tc.want {
			t.Fatalf("SupportsPositions(%q, %q, %q) = %v, want %v", tc.platform, tc.structure, tc.accountType, got, tc.want)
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

func TestSupportsLoanScopes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		platform, structure, accountType string
		want                             bool
	}{
		{"binance", "binance_pm", "loans", true},
		{"binance", "binance_classic", "loans", true},
		{"okx", "okx_unified", "loans", true},
		{"bybit", "bybit_uta_2_0", "loans", false},
		{"kraken", "kraken_unified", "loans", false},
		{"binance", "binance_pm", "um_futures", false},
		{"manual", "manual", "loans", false},
	} {
		if got := SupportsLoans(tc.platform, tc.structure, tc.accountType); got != tc.want {
			t.Fatalf("SupportsLoans(%q, %q, %q) = %v, want %v", tc.platform, tc.structure, tc.accountType, got, tc.want)
		}
	}
}

func TestDistanceOf(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		side        string
		mark        *string
		liquidation *string
		want        string
	}{
		{"long below", "long", text("50000"), text("40000"), "0.2"},
		{"short above", "short", text("50000"), text("60000"), "0.2"},
		{"long crossed", "long", text("100"), text("170"), "0"},
		{"short crossed", "short", text("300"), text("100"), "0"},
		{"unknown side keeps the absolute gap", "", text("100"), text("170"), "0.7"},
		{"long at mark", "long", text("50000"), text("50000"), "0"},
		{"short at mark", "short", text("50000"), text("50000"), "0"},
		{"gap", "long", text("50000"), text("25100"), "0.498"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := DistanceOf(tc.side, tc.mark, tc.liquidation)
			if !ok || decimalFormat(got) != tc.want {
				t.Fatalf("DistanceOf(%q, %v, %v) = %v, %v; want %s", tc.side, tc.mark, tc.liquidation, got, ok, tc.want)
			}
		})
	}
	for _, tc := range []struct {
		name        string
		mark        *string
		liquidation *string
	}{
		{"missing mark", nil, text("10")},
		{"zero mark", text("0"), text("10")},
		{"negative mark", text("-1"), text("10")},
		{"missing liquidation", text("10"), nil},
		{"zero liquidation", text("10"), text("0")},
		{"negative liquidation", text("10"), text("-1")},
		{"malformed mark", text("n/a"), text("10")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, ok := DistanceOf("long", tc.mark, tc.liquidation); ok {
				t.Fatalf("DistanceOf(%v, %v) accepted unknown inputs", tc.mark, tc.liquidation)
			}
		})
	}
}

func decimalFormat(value *big.Rat) string {
	if value == nil {
		return ""
	}
	return decimal.Format(value)
}

func TestEvaluateLiquidationDistanceBoundaries(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		side string
		liq  string
		want Level
	}{
		{"at medium", "long", "25000", Medium},
		{"just above medium", "long", "24900", Normal},
		{"at high", "long", "40000", High},
		{"below high", "long", "41000", High},
		{"short at high", "short", "60000", High},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			facts := Facts{
				NotionalsKnown: true,
				Positions:      []PositionPrices{{Side: tc.side, MarkPrice: text("50000"), LiquidationPrice: text(tc.liq), Reference: "BTCUSDT"}},
			}
			if got := Evaluate(facts, testPolicy()).Level; got != tc.want {
				t.Fatalf("level = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEvaluateCrossedLiquidationRatesHigh(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		side string
		mark string
		liq  string
	}{
		{"long crossed", "long", "100", "170"},
		{"short crossed", "short", "300", "100"},
		{"long at the line", "long", "100", "100"},
		{"short at the line", "short", "100", "100"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			facts := Facts{
				NotionalsKnown: true,
				Positions: []PositionPrices{{
					Side: tc.side, MarkPrice: text(tc.mark), LiquidationPrice: text(tc.liq), Reference: "BTCUSDT",
				}},
			}
			got := Evaluate(facts, testPolicy())
			if got.Level != High || len(got.Factors) != 1 {
				t.Fatalf("assessment = %+v, want HIGH", got)
			}
			factor := got.Factors[0]
			if factor.Metric != MetricLiquidationDistance || factor.Value != "0" || factor.Threshold != "0.2" || factor.Reference != "BTCUSDT" {
				t.Fatalf("factor = %+v", factor)
			}
		})
	}

	// A missing direction keeps the reported gap, so it cannot invent a breach.
	unknown := Facts{
		NotionalsKnown: true,
		Positions:      []PositionPrices{{MarkPrice: text("100"), LiquidationPrice: text("170"), Reference: "BTCUSDT"}},
	}
	if got := Evaluate(unknown, testPolicy()); got.Level != Normal || len(got.Factors) != 0 {
		t.Fatalf("unknown side = %+v, want NORMAL", got)
	}
}

func TestEvaluateClosestPositionSuppliesReference(t *testing.T) {
	t.Parallel()
	facts := Facts{
		NotionalsKnown: true,
		Positions: []PositionPrices{
			{Side: "long", MarkPrice: text("50000"), LiquidationPrice: text("27500"), Reference: "BTCUSDT"},
			{Side: "long", MarkPrice: text("10000"), LiquidationPrice: text("8200"), Reference: "ETHUSDT"},
		},
	}
	got := Evaluate(facts, testPolicy())
	if got.Level != High || len(got.Factors) != 1 {
		t.Fatalf("assessment = %+v", got)
	}
	factor := got.Factors[0]
	if factor.Metric != MetricLiquidationDistance || factor.Value != "0.18" || factor.Threshold != "0.2" || factor.Reference != "ETHUSDT" {
		t.Fatalf("factor = %+v", factor)
	}

	tie := Facts{
		NotionalsKnown: true,
		Positions: []PositionPrices{
			{Side: "long", MarkPrice: text("100"), LiquidationPrice: text("70"), Reference: "FIRST"},
			{Side: "long", MarkPrice: text("100"), LiquidationPrice: text("70"), Reference: "SECOND"},
		},
	}
	if got := Evaluate(tie, testPolicy()).Factors[0].Reference; got != "FIRST" {
		t.Fatalf("tie reference = %q, want FIRST (input order)", got)
	}
}

func TestEvaluateDistanceIgnoresUnknownPrices(t *testing.T) {
	t.Parallel()
	facts := Facts{
		NotionalsKnown: true,
		Positions: []PositionPrices{
			{Side: "long", MarkPrice: nil, LiquidationPrice: text("10"), Reference: "A"},
			{Side: "long", MarkPrice: text("100"), LiquidationPrice: nil, Reference: "B"},
			{Side: "long", MarkPrice: text("0"), LiquidationPrice: text("50"), Reference: "C"},
			{Side: "long", MarkPrice: text("100"), LiquidationPrice: text("80"), Reference: "D"},
		},
	}
	got := Evaluate(facts, testPolicy())
	if got.Level != High || got.Factors[0].Reference != "D" {
		t.Fatalf("assessment = %+v, want HIGH from D", got)
	}

	unknown := Facts{NotionalsKnown: true, Positions: []PositionPrices{
		{Side: "long", MarkPrice: nil, LiquidationPrice: text("10")},
	}}
	if got := Evaluate(unknown, testPolicy()); got.Level != "" {
		t.Fatalf("all-unknown distance = %q, want unrated", got.Level)
	}
}

func TestEvaluateRatedByDistanceAlone(t *testing.T) {
	t.Parallel()
	facts := Facts{
		NotionalsKnown: true,
		Positions:      []PositionPrices{{Side: "long", MarkPrice: text("100"), LiquidationPrice: text("60"), Reference: "BTCUSDT"}},
	}
	got := Evaluate(facts, testPolicy())
	if got.Level != Medium || len(got.Factors) != 1 || got.Factors[0].Reference != "BTCUSDT" {
		t.Fatalf("assessment = %+v, want MEDIUM from distance", got)
	}
}

func TestEvaluateLoanLTVBoundaries(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		ltv  *string
		want Level
	}{
		{"below medium", text("0.5"), Normal},
		{"at medium", text("0.7"), Medium},
		{"just below high", text("0.7999"), Medium},
		{"at high", text("0.8"), High},
		{"above high", text("0.85"), High},
		{"negative", text("-0.1"), ""},
		{"missing", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			facts := Facts{LoansKnown: true, LoanLTVs: []LoanLTV{{Value: tc.ltv, Reference: "USDT/BTC"}}}
			if got := Evaluate(facts, testPolicy()).Level; got != tc.want {
				t.Fatalf("level = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEvaluateHighestLoanLTVSuppliesReference(t *testing.T) {
	t.Parallel()
	facts := Facts{LoansKnown: true, LoanLTVs: []LoanLTV{
		{Value: text("0.65"), Reference: "USDT/BTC"},
		{Value: text("0.85"), Reference: "USDC/ETH"},
	}}
	got := Evaluate(facts, testPolicy())
	if got.Level != High || len(got.Factors) != 1 {
		t.Fatalf("assessment = %+v", got)
	}
	factor := got.Factors[0]
	if factor.Metric != MetricLoanLTV || factor.Value != "0.85" || factor.Threshold != "0.8" || factor.Reference != "USDC/ETH" {
		t.Fatalf("factor = %+v", factor)
	}

	oneMissing := Facts{LoansKnown: true, LoanLTVs: []LoanLTV{
		{Value: nil, Reference: "A"},
		{Value: text("0.82"), Reference: "B"},
	}}
	if got := Evaluate(oneMissing, testPolicy()); got.Level != High || got.Factors[0].Reference != "B" {
		t.Fatalf("one missing = %+v, want HIGH from B", got)
	}
}

func TestEvaluateKnownEmptyLoanSetIsNormal(t *testing.T) {
	t.Parallel()
	got := Evaluate(Facts{LoansKnown: true}, testPolicy())
	if got.Level != Normal || len(got.Factors) != 0 {
		t.Fatalf("empty loans = %+v, want NORMAL", got)
	}
	if got := Evaluate(Facts{LoansKnown: true, LoanLTVs: []LoanLTV{{Value: nil}}}, testPolicy()); got.Level != "" {
		t.Fatalf("loans without LTV = %q, want unrated", got.Level)
	}
}

func TestEvaluateOrdersDistanceAndLoanFactors(t *testing.T) {
	t.Parallel()
	facts := Facts{
		AdjustedEquity:         text("100"),
		NotionalsKnown:         true,
		Notionals:              []*string{text("250")},
		MaintenanceMarginRatio: text("0.12"),
		Positions:              []PositionPrices{{Side: "long", MarkPrice: text("100"), LiquidationPrice: text("82"), Reference: "BTCUSDT"}},
		LoansKnown:             true,
		LoanLTVs:               []LoanLTV{{Value: text("0.85"), Reference: "USDT/BTC"}},
	}
	got := Evaluate(facts, testPolicy())
	want := []Factor{
		{Metric: MetricMaintenanceMarginRatio, Value: "0.12", Level: High, Threshold: "0.1"},
		{Metric: MetricLiquidationDistance, Value: "0.18", Level: High, Threshold: "0.2", Reference: "BTCUSDT"},
		{Metric: MetricLoanLTV, Value: "0.85", Level: High, Threshold: "0.8", Reference: "USDT/BTC"},
		{Metric: MetricRealLeverage, Value: "2.5", Level: Medium, Threshold: "2"},
	}
	if !reflect.DeepEqual(got.Factors, want) {
		t.Fatalf("factors = %+v, want %+v", got.Factors, want)
	}
	if got.Level != High {
		t.Fatalf("level = %q, want HIGH", got.Level)
	}
}
