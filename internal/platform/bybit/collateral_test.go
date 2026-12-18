package bybit

import (
	"context"
	"net/http"
	"testing"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/platform/fixture"
)

const collateralWallet = `{"retCode":0,"retMsg":"OK","result":{"list":[{"accountType":"UNIFIED","totalEquity":"1000","totalAvailableBalance":"800","totalInitialMargin":"0","accountIMRate":"0","accountMMRate":"0","coin":[{"coin":"BTC","equity":"1","unrealisedPnl":"0.2","borrowAmount":"0","accruedInterest":"0"}]}]}}`

const collateralShort = `{"retCode":0,"retMsg":"OK","result":{"list":[{"symbol":"BTCUSDT","positionIdx":0,"side":"Sell","size":"1","avgPrice":"29000","markPrice":"30000","liqPrice":"","unrealisedPnl":"-100","leverage":"","positionIM":""}],"nextPageCursor":"","category":"linear"}}`

func TestCollateralRatiosUsePositiveCoinQuantity(t *testing.T) {
	t.Parallel()

	r := newReplay(t, "", map[string]string{
		epWallet.request(nil): collateralWallet,
		"/v5/position/list?category=linear&limit=200&settleCoin=USDT": collateralShort,
	})
	batch, err := r.adapter.Collect(context.Background(), testCreds, adapter.StructureBybitUTA2, []adapter.AccountType{TypeUnified})
	if err != nil {
		t.Fatal(err)
	}
	report := reportOf(t, &batch, TypeUnified)
	if report.Status != adapter.StatusSucceeded {
		t.Fatalf("report %+v", report)
	}
	for _, balance := range report.Balances {
		if balance.AssetSymbol == "BTC" {
			if balance.CollateralFactor == nil || *balance.CollateralFactor != "0.98" {
				t.Fatalf("BTC collateral factor = %v", text(balance.CollateralFactor))
			}
			return
		}
	}
	t.Fatal("BTC balance missing")
}

func TestCollateralRatioFailureKeepsReport(t *testing.T) {
	t.Parallel()

	r := newReplay(t, "", map[string]string{
		epWallet.request(nil): collateralWallet,
		"/v5/position/list?category=linear&limit=200&settleCoin=USDT": collateralShort,
	})
	r.always(epCollateral.path, fixture.File{Status: http.StatusInternalServerError, Body: []byte(`{"retCode":10006,"retMsg":"error"}`)})
	batch, err := r.adapter.Collect(context.Background(), testCreds, adapter.StructureBybitUTA2, []adapter.AccountType{TypeUnified})
	if err != nil {
		t.Fatal(err)
	}
	report := reportOf(t, &batch, TypeUnified)
	if report.Status != adapter.StatusSucceeded {
		t.Fatalf("report failed with collateral ratio: %+v", report)
	}
	for _, balance := range report.Balances {
		if balance.AssetSymbol == "BTC" && balance.CollateralFactor != nil {
			t.Fatalf("failed collateral ratio produced factor %v", text(balance.CollateralFactor))
		}
	}
}
