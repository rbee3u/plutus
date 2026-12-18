package okx

import (
	"context"
	"testing"

	"github.com/rbee3u/plutus/internal/platform/adapter"
)

func openBalance(t *testing.T, report adapter.AccountReport, symbol string) adapter.Balance {
	t.Helper()
	for _, balance := range report.Balances {
		if balance.AssetSymbol == symbol {
			return balance
		}
	}
	t.Fatalf("no %s balance in %+v", symbol, report.Balances)
	return adapter.Balance{}
}

func TestCollateralRateTiersUsePositiveCoinQuantity(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epPositions, ok(`[{"instId":"BTC-USDT-SWAP","instType":"SWAP","posId":"1","posSide":"net","pos":"-0.2","mgnMode":"cross","ccy":"USDT","avgPx":"49000","markPx":"50000","liqPx":"","upl":"0","lever":"0","margin":""}]`))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading})
	if err != nil {
		t.Fatal(err)
	}
	report := reportOf(t, batch, TypeTrading)
	balance := openBalance(t, report, "BTC")
	if balance.CollateralFactor == nil || *balance.CollateralFactor != "0.98" {
		t.Fatalf("BTC collateral factor = %v, want 0.98", deref(balance.CollateralFactor))
	}
	if usdt := openBalance(t, report, "USDT"); usdt.CollateralFactor != nil {
		t.Fatalf("non-need coin received factor %v", deref(usdt.CollateralFactor))
	}
	if r.count(discountRateEndpoint("BTC")) != 1 {
		t.Fatalf("collateral rate reads = %d, want one", r.count(epDiscountRate))
	}
}

func TestCollateralRateFailureKeepsReport(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epPositions, ok(`[{"instId":"BTC-USDT-SWAP","instType":"SWAP","posId":"1","posSide":"net","pos":"-0.2","mgnMode":"cross","ccy":"USDT","avgPx":"49000","markPx":"50000","liqPx":"","upl":"0","lever":"0","margin":""}]`))
	r.always(discountRateEndpoint("BTC"), ok(`[]`))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading})
	if err != nil {
		t.Fatal(err)
	}
	report := reportOf(t, batch, TypeTrading)
	if report.Status != adapter.StatusSucceeded {
		t.Fatalf("report failed with collateral rate: %+v", report)
	}
	if balance := openBalance(t, report, "BTC"); balance.CollateralFactor != nil {
		t.Fatalf("failed rate read produced factor %v", deref(balance.CollateralFactor))
	}
}
