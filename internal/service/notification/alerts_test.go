package notification

import (
	"math/big"
	"testing"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/service/financial"
	"github.com/rbee3u/plutus/internal/service/valuation"
	"github.com/rbee3u/plutus/internal/shared/risk"
)

func rat(text string) *big.Rat {
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		panic(text)
	}
	return value
}

func testPolicy() risk.Policy {
	return risk.Policy{
		RealLeverage:           risk.Limits{Medium: rat("2"), High: rat("3")},
		MaintenanceMarginRatio: risk.Limits{Medium: rat("0.025"), High: rat("0.1")},
		LiquidationDistance:    risk.Limits{Medium: rat("0.5"), High: rat("0.2")},
		LoanLTV:                risk.Limits{Medium: rat("0.7"), High: rat("0.8")},
	}
}

func TestAssessRatesKnownMetricsWhenReadsFail(t *testing.T) {
	t.Parallel()
	policy := testPolicy()
	account := valuation.AccountValuation{AccountName: "Main", Platform: "kraken"}

	negative := assess(account, risk.Facts{
		AdjustedEquity: value("-5"), MaintenanceMarginRatio: value("0.01"),
	}, policy)
	if negative.Level != risk.High {
		t.Fatalf("negative equity level = %q, want HIGH", negative.Level)
	}
	if len(negative.Factors) != 1 || negative.Factors[0].Metric != risk.MetricAdjustedEquity {
		t.Fatalf("negative equity factors = %+v", negative.Factors)
	}

	medium := assess(account, risk.Facts{
		AdjustedEquity: value("1000"), MaintenanceMarginRatio: value("0.05"),
	}, policy)
	if medium.Level != risk.Medium {
		t.Fatalf("MMR level = %q, want MEDIUM", medium.Level)
	}
	if len(medium.Factors) != 1 || medium.Factors[0].Metric != risk.MetricMaintenanceMarginRatio {
		t.Fatalf("MMR factors = %+v", medium.Factors)
	}

	unrated := assess(account, risk.Facts{AdjustedEquity: value("1000")}, policy)
	if unrated.Level != "" {
		t.Fatalf("level = %q, want unrated", unrated.Level)
	}

	empty := assess(account, risk.Facts{AdjustedEquity: value("0"), NotionalsKnown: true}, policy)
	if empty.Level != risk.Normal {
		t.Fatalf("empty account level = %q, want NORMAL", empty.Level)
	}

	leveraged := assess(account, risk.Facts{
		AdjustedEquity: value("1000"),
		NotionalsKnown: true,
		Notionals:      []*string{value("4000")},
	}, policy)
	if leveraged.Level != risk.High || len(leveraged.Factors) != 1 || leveraged.Factors[0].Metric != risk.MetricRealLeverage {
		t.Fatalf("leverage factors = %+v", leveraged.Factors)
	}
}

func TestPositionFactsKeepNotionalsAndPrices(t *testing.T) {
	t.Parallel()
	facts := positionFacts([]financial.PositionRow{
		{NotionalUSD: value("4000"), Side: "long", MarkPrice: value("100"), LiquidationPrice: value("80"), FuturesSymbol: "BTCUSDT"},
		{NotionalUSD: value("500")},
	}, true)
	if !facts.NotionalsKnown || len(facts.Notionals) != 2 || len(facts.Positions) != 1 {
		t.Fatalf("facts = %+v", facts)
	}
	if facts.Positions[0].Reference != "BTCUSDT" || facts.Positions[0].Side != "long" {
		t.Fatalf("position = %+v", facts.Positions[0])
	}

	failed := positionFacts([]financial.PositionRow{{NotionalUSD: value("1")}}, false)
	if failed.NotionalsKnown || len(failed.Notionals) != 0 || len(failed.Positions) != 0 {
		t.Fatalf("failed position facts = %+v", failed)
	}
}

func TestLoanFactsKeepReportedLTVs(t *testing.T) {
	t.Parallel()
	facts := loanFacts([]financial.LoanPositionRow{{
		PositionKey: "USDT/BTC",
		LoanAssets:  []adapter.LoanAsset{{AssetSymbol: "USDT"}},
		LTV:         value("0.742"),
	}}, true)
	if !facts.LoansKnown || len(facts.LoanLTVs) != 1 || facts.LoanLTVs[0].Reference != "USDT" {
		t.Fatalf("facts = %+v", facts)
	}
	if got := assess(valuation.AccountValuation{AccountName: "Loans", Platform: "binance"}, facts, testPolicy()); got.Level != risk.Medium {
		t.Fatalf("loan level = %q, want MEDIUM", got.Level)
	}

	failed := loanFacts([]financial.LoanPositionRow{{LTV: value("0.9")}}, false)
	if failed.LoansKnown || len(failed.LoanLTVs) != 0 {
		t.Fatalf("failed loan facts = %+v", failed)
	}
	if got := assess(valuation.AccountValuation{AccountName: "Loans", Platform: "binance"}, failed, testPolicy()); got.Level != "" {
		t.Fatalf("failed loan read level = %q, want unrated", got.Level)
	}
}

func TestDistanceFactorsRateWithoutEquity(t *testing.T) {
	t.Parallel()
	facts := positionFacts([]financial.PositionRow{{
		MarkPrice:        value("100"),
		LiquidationPrice: value("82"),
		FuturesSymbol:    "BTCUSDT",
	}}, true)
	alert := assess(valuation.AccountValuation{AccountName: "Main", Platform: "kraken"}, facts, testPolicy())
	if alert.Level != risk.High {
		t.Fatalf("level = %q, want HIGH", alert.Level)
	}
	if len(alert.Factors) != 1 || alert.Factors[0].Reference != "BTCUSDT" {
		t.Fatalf("factors = %+v", alert.Factors)
	}
}
