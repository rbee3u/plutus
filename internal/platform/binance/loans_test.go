package binance

import (
	"net/http"
	"testing"

	"github.com/rbee3u/plutus/internal/platform/adapter"
)

func TestFlexibleLoansCarryDebtOnlyAndReportedThresholds(t *testing.T) {
	t.Parallel()

	_, a := newReplay(t, "")
	report := reportOf(t, collect(t, a, adapter.StructureBinancePM, TypeLoans), TypeLoans)
	if report.Status != adapter.StatusSucceeded || len(report.LoanPositions) != 1 {
		t.Fatalf("report %+v", report)
	}
	position := report.LoanPositions[0]
	if position.PositionKey != "USDT/BTC" || len(position.LoanAssets) != 1 || len(position.CollateralAssets) != 1 {
		t.Fatalf("position %+v", position)
	}
	if position.LoanAssets[0].AssetSymbol != "USDT" || position.LoanAssets[0].Amount != "12500" ||
		position.CollateralAssets[0].AssetSymbol != "BTC" || position.CollateralAssets[0].Amount != "0.5" {
		t.Fatalf("assets %+v", position)
	}
	if deref(position.LTV) != "0.5742" || deref(position.MarginCallLTV) != "0.75" || deref(position.LiquidationLTV) != "0.83" {
		t.Fatalf("reported ratios %+v", position)
	}
	if len(report.Balances) != 1 {
		t.Fatalf("balances %+v: collateral belongs to Earn", report.Balances)
	}
	usdt := balanceOf(t, report, "USDT")
	if usdt.Equity != "-12500" || deref(usdt.Liability) != "12500" || usdt.Interest != nil {
		t.Fatalf("USDT %+v", usdt)
	}
}

func TestFlexibleLoanMissingLTVStaysUnknown(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	r.always(epFlexibleLoanOrders, status(http.StatusOK, `{"rows":[{"loanCoin":"usdt","totalDebt":"12500","collateralCoin":"btc","collateralAmount":"0.5"}],"total":1}`))
	report := reportOf(t, collect(t, a, adapter.StructureBinancePM, TypeLoans), TypeLoans)
	if report.Status != adapter.StatusSucceeded || len(report.LoanPositions) != 1 {
		t.Fatalf("report %+v", report)
	}
	if report.LoanPositions[0].LTV != nil {
		t.Fatalf("missing LTV became %q", *report.LoanPositions[0].LTV)
	}
	if len(report.Balances) != 1 || report.Balances[0].AssetSymbol != "USDT" || report.Balances[0].Equity != "-12500" {
		t.Fatalf("balances %+v", report.Balances)
	}
}

func TestFlexibleLoanDuplicatePairFailsNormalization(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	r.always(epFlexibleLoanOrders, status(http.StatusOK, `{"rows":[
		{"loanCoin":"USDT","totalDebt":"12500","collateralCoin":"BTC","collateralAmount":"0.5","currentLTV":"0.5742"},
		{"loanCoin":"USDT","totalDebt":"1","collateralCoin":"BTC","collateralAmount":"0.0001","currentLTV":"0.5"}
	],"total":2}`))
	batch, err := a.Collect(t.Context(), testCreds, adapter.StructureBinancePM, []adapter.AccountType{TypeLoans})
	if err != nil {
		t.Fatal(err)
	}
	report := reportOf(t, batch, TypeLoans)
	if report.Status != adapter.StatusFailed || report.ErrorClass != adapter.ClassNormalization {
		t.Fatalf("duplicate pair report %+v", report)
	}
}
