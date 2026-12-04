package notification

import (
	"math/big"
	"testing"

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

func TestAssessRatesKnownMetricsWhenPositionsFail(t *testing.T) {
	t.Parallel()
	policy := risk.Policy{
		RealLeverage:           risk.Limits{Medium: rat("2"), High: rat("3")},
		MaintenanceMarginRatio: risk.Limits{Medium: rat("0.025"), High: rat("0.1")},
	}

	negative := assess(valuation.AccountValuation{
		AccountName: "Main", Platform: "kraken",
		AdjustedEquity: value("-5"), MaintenanceMarginRatio: value("0.01"),
	}, nil, false, policy)
	if negative.Level != risk.High {
		t.Fatalf("negative equity level = %q, want HIGH", negative.Level)
	}
	if len(negative.Factors) != 1 || negative.Factors[0].Metric != risk.MetricAdjustedEquity {
		t.Fatalf("negative equity factors = %+v", negative.Factors)
	}

	medium := assess(valuation.AccountValuation{
		AccountName: "Main", Platform: "kraken",
		AdjustedEquity: value("1000"), MaintenanceMarginRatio: value("0.05"),
	}, nil, false, policy)
	if medium.Level != risk.Medium {
		t.Fatalf("MMR level = %q, want MEDIUM", medium.Level)
	}
	if len(medium.Factors) != 1 || medium.Factors[0].Metric != risk.MetricMaintenanceMarginRatio {
		t.Fatalf("MMR factors = %+v", medium.Factors)
	}

	unrated := assess(valuation.AccountValuation{
		AccountName: "Main", Platform: "kraken",
		AdjustedEquity: value("1000"),
	}, nil, false, policy)
	if unrated.Level != "" {
		t.Fatalf("level = %q, want unrated", unrated.Level)
	}

	empty := assess(valuation.AccountValuation{
		AccountName: "Main", Platform: "kraken",
		AdjustedEquity: value("0"),
	}, nil, true, policy)
	if empty.Level != risk.Normal {
		t.Fatalf("empty account level = %q, want NORMAL", empty.Level)
	}

	leveraged := assess(valuation.AccountValuation{
		AccountName: "Main", Platform: "kraken",
		AdjustedEquity: value("1000"),
	}, []financial.PositionRow{{NotionalUSD: value("4000")}}, true, policy)
	if leveraged.Level != risk.High {
		t.Fatalf("leverage level = %q, want HIGH", leveraged.Level)
	}
	if len(leveraged.Factors) != 1 || leveraged.Factors[0].Metric != risk.MetricRealLeverage {
		t.Fatalf("leverage factors = %+v", leveraged.Factors)
	}
}
