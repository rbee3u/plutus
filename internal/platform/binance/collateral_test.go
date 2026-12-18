package binance

import (
	"net/http"
	"testing"

	"github.com/rbee3u/plutus/internal/platform/adapter"
)

const shortLinear = `[{"symbol":"BTCUSDT","positionAmt":"-0.01","positionSide":"BOTH","entryPrice":"29000","markPrice":"30000","liquidationPrice":"0","unRealizedProfit":"10","leverage":"5"}]`

func TestRetailCollateralRateReadsOnlyForShortLinearPerpetual(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	r.always(epPMUMPositionRisk, status(http.StatusOK, shortLinear))
	batch := collect(t, a, adapter.StructureBinancePM, TypePortfolioMargin)
	report := reportOf(t, batch, TypePortfolioMargin)
	if report.Status != adapter.StatusSucceeded {
		t.Fatalf("report %+v", report)
	}
	if r.count(epPMRetailCollateralRate) != 1 {
		t.Fatalf("retail collateral rate reads = %d, want one", r.count(epPMRetailCollateralRate))
	}
	balance := balanceOf(t, report, "BTC")
	if balance.CollateralFactor == nil || *balance.CollateralFactor != "0.98" {
		t.Fatalf("BTC collateral factor = %v", deref(balance.CollateralFactor))
	}
	defaultReplay, defaultAdapter := newReplay(t, "")
	collect(t, defaultAdapter, adapter.StructureBinancePM, TypePortfolioMargin)
	if defaultReplay.count(epPMRetailCollateralRate) != 0 {
		t.Fatal("no eligible short should not read the collateral rate")
	}
}

func TestRetailCollateralRateFailureKeepsReport(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	r.always(epPMUMPositionRisk, status(http.StatusOK, shortLinear))
	r.always(epPMRetailCollateralRate, status(http.StatusInternalServerError, `{"code":-1001,"msg":"busy"}`))
	batch := collect(t, a, adapter.StructureBinancePM, TypePortfolioMargin)
	report := reportOf(t, batch, TypePortfolioMargin)
	if report.Status != adapter.StatusSucceeded {
		t.Fatalf("report failed with collateral rate: %+v", report)
	}
	if balance := balanceOf(t, report, "BTC"); balance.CollateralFactor != nil {
		t.Fatalf("failed collateral rate produced factor %v", deref(balance.CollateralFactor))
	}
}
