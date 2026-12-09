package financial

import (
	"testing"

	"github.com/rbee3u/plutus/internal/service/valuation"
)

func TestUnratedReasonsNameTheMissingInput(t *testing.T) {
	t.Parallel()
	loans := &valuation.AccountValuation{Platform: "binance", IdentityName: "Main", AccountName: "Loans"}
	if got := unratedLoanEntry(loans, true); got.reason != "loan LTV is unavailable" || got.path != "Binance / Main / Loans" {
		t.Fatalf("missing LTV reason = %+v", got)
	}
	if got := unratedLoanEntry(loans, false); got.reason != "loan positions are unavailable" {
		t.Fatalf("failed loan read reason = %+v", got)
	}

	account := &valuation.AccountValuation{Platform: "binance", IdentityName: "Main", AccountName: "Portfolio margin"}
	if got := unratedEntry(account, true); got.reason != "adjusted equity is unavailable" {
		t.Fatalf("missing equity reason = %+v", got)
	}
	withEquity := &valuation.AccountValuation{Platform: "binance", AdjustedEquity: new("100")}
	if got := unratedEntry(withEquity, false); got.reason != "position notionals and liquidation prices are unavailable" {
		t.Fatalf("failed position read reason = %+v", got)
	}
	known := &valuation.AccountValuation{Platform: "binance", AdjustedEquity: new("100")}
	if got := unratedEntry(known, true); got.reason != "real leverage, maintenance margin ratio, and liquidation distance are unavailable" {
		t.Fatalf("fallback reason = %+v", got)
	}
}
