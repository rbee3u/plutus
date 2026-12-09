package okx

import (
	"testing"

	"github.com/rbee3u/plutus/internal/platform/adapter"
)

func TestFlexibleLoansCarryBothSidesAndReportedRatios(t *testing.T) {
	t.Parallel()

	_, a := newReplay(t)
	batch, err := a.Collect(t.Context(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeLoans})
	if err != nil {
		t.Fatal(err)
	}
	report := batch.Reports[0]
	if report.Status != adapter.StatusSucceeded || len(report.LoanPositions) != 1 {
		t.Fatalf("report %+v", report)
	}
	position := report.LoanPositions[0]
	if position.PositionKey != "12345" || len(position.LoanAssets) != 2 || len(position.CollateralAssets) != 2 {
		t.Fatalf("position %+v", position)
	}
	if position.LoanAssets[0].AssetSymbol != "USDC" || position.LoanAssets[1].AssetSymbol != "USDT" ||
		position.CollateralAssets[0].AssetSymbol != "BTC" || position.CollateralAssets[1].AssetSymbol != "ETH" {
		t.Fatalf("asset order %+v", position)
	}
	if deref(position.LTV) != "0.5243" || deref(position.MarginCallLTV) != "0.7374" || deref(position.LiquidationLTV) != "0.8374" {
		t.Fatalf("reported ratios %+v", position)
	}
	want := map[string]struct{ equity, liability string }{
		"BTC":  {"0.3", ""},
		"ETH":  {"1.84", ""},
		"USDC": {"-2000", "2000"},
		"USDT": {"-8000", "8000"},
	}
	if len(report.Balances) != len(want) {
		t.Fatalf("balances %+v", report.Balances)
	}
	for _, balance := range report.Balances {
		expected, ok := want[balance.AssetSymbol]
		liability := ""
		if balance.Liability != nil {
			liability = *balance.Liability
		}
		if !ok || balance.Equity != expected.equity || liability != expected.liability {
			t.Fatalf("%s balance %+v, want %+v", balance.AssetSymbol, balance, expected)
		}
	}
}

func TestFlexibleLoanMissingLTVStaysUnknown(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epFlexibleLoan, ok(`[{"ordId":"12345","loanData":[{"ccy":"USDT","amt":"10"}],"collateralData":[{"ccy":"BTC","amt":"0.1"}]}]`))
	batch, err := a.Collect(t.Context(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeLoans})
	if err != nil {
		t.Fatal(err)
	}
	position := batch.Reports[0].LoanPositions[0]
	if position.LTV != nil || position.MarginCallLTV != nil || position.LiquidationLTV != nil {
		t.Fatalf("missing ratios became %+v", position)
	}
}

func TestFlexibleLoanMalformedLTVFailsNormalization(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epFlexibleLoan, ok(`[{"ordId":"12345","loanData":[{"ccy":"USDT","amt":"10"}],"collateralData":[{"ccy":"BTC","amt":"0.1"}],"curLTV":"52.43%"}]`))
	batch, err := a.Collect(t.Context(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeLoans})
	if err != nil {
		t.Fatal(err)
	}
	report := batch.Reports[0]
	if report.Status != adapter.StatusFailed || report.ErrorClass != adapter.ClassNormalization {
		t.Fatalf("a present malformed LTV is a contract deviation, not an unknown value: %+v", report)
	}
}

func TestFlexibleLoanMalformedThresholdStaysUnknown(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epFlexibleLoan, ok(`[{"ordId":"12345","loanData":[{"ccy":"USDT","amt":"10"}],"collateralData":[{"ccy":"BTC","amt":"0.1"}],"curLTV":"0.5","marginCallLTV":"n/a","liqLTV":"-1"}]`))
	batch, err := a.Collect(t.Context(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeLoans})
	if err != nil {
		t.Fatal(err)
	}
	report := batch.Reports[0]
	if report.Status != adapter.StatusSucceeded || len(report.LoanPositions) != 1 {
		t.Fatalf("thresholds are optional display metadata: %+v", report)
	}
	position := report.LoanPositions[0]
	if deref(position.LTV) != "0.5" || position.MarginCallLTV != nil || position.LiquidationLTV != nil {
		t.Fatalf("ratios %+v", position)
	}
}
