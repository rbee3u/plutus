package kraken

import (
	"testing"

	"github.com/rbee3u/plutus/internal/platform/adapter"
)

func text(value string) *string { return &value }

func TestCollateralFactorsUseHaircutForEligibleShorts(t *testing.T) {
	position := func(base string) adapter.Position {
		return adapter.Position{Side: adapter.SideShort, FuturesContract: adapter.FuturesContract{Kind: adapter.KindLinearPerpetual, BaseAssetSymbol: base, QuoteAssetSymbol: "USD", SettlementAssetSymbol: "USD"}}
	}
	report := adapter.AccountReport{
		AccountType: TypeMain,
		Positions:   []adapter.Position{position("BTC"), position("SOL"), position("XRP"), position("ADA")},
		Balances: []adapter.Balance{
			{AssetSymbol: "BTC", Equity: "2", UnrealizedPnl: text("0.5")},
			{AssetSymbol: "ETH", Equity: "1", UnrealizedPnl: text("0")},
			{AssetSymbol: "SOL", Equity: "1", UnrealizedPnl: text("1")},
			{AssetSymbol: "XRP", Equity: "10", UnrealizedPnl: text("0")},
			{AssetSymbol: "ADA", Equity: "10", UnrealizedPnl: text("0")},
		},
	}
	applyCollateralFactors(&report, map[string]collateralCurrency{
		"XBT": {Haircut: number("0.2")},
		"ETH": {Haircut: number("0.1")},
		"SOL": {Haircut: number("0.1")},
		"XRP": {},
		"ADA": {Haircut: number("1.5")},
	}, adapter.StructureKrakenUnified, assetNames{})
	want := map[string]*string{"BTC": text("0.8"), "ETH": nil, "SOL": nil, "XRP": nil, "ADA": nil}
	for _, balance := range report.Balances {
		got := balance.CollateralFactor
		expected := want[balance.AssetSymbol]
		if (got == nil) != (expected == nil) || (got != nil && *got != *expected) {
			t.Errorf("%s factor = %v, want %v", balance.AssetSymbol, textOf(got), textOf(expected))
		}
	}
}

func TestCollateralFactorsRequireUnifiedStructure(t *testing.T) {
	report := adapter.AccountReport{
		AccountType: TypeMain,
		Positions:   []adapter.Position{{Side: adapter.SideShort, FuturesContract: adapter.FuturesContract{Kind: adapter.KindLinearPerpetual, BaseAssetSymbol: "BTC", QuoteAssetSymbol: "USD", SettlementAssetSymbol: "USD"}}},
		Balances:    []adapter.Balance{{AssetSymbol: "BTC", Equity: "1", UnrealizedPnl: text("0")}},
	}
	applyCollateralFactors(&report, map[string]collateralCurrency{"BTC": {Haircut: number("0.2")}}, adapter.StructureKrakenSeparate, assetNames{})
	if report.Balances[0].CollateralFactor != nil {
		t.Fatal("separate structure received a unified collateral factor")
	}
}

func textOf(value *string) string {
	if value == nil {
		return "<nil>"
	}
	return *value
}
