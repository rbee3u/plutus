package financial

import (
	"testing"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/infra/mysql/sqlcgen"
	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/service/valuation"
	"github.com/rbee3u/plutus/internal/shared/decimal"
)

func TestPositionSizeDirectionAndUnknowns(t *testing.T) {
	for _, tc := range []struct{ name, kind, unit, quantity, factor, mode, side, want, currency string }{
		{"linear perpetual contracts", adapter.KindLinearPerpetual, "contracts", "3", "0.01", "one_way", "short", "-0.03", "BTC"},
		{"one-way long", adapter.KindLinearPerpetual, "base", "0.2", "100", "one_way", "long", "0.2", "BTC"},
		{"linear delivery base not multiplied", adapter.KindLinearDelivery, "base", "2", "100", "hedged", "short", "2", "BTC"},
		{"inverse perpetual contracts", adapter.KindInversePerpetual, "contracts", "4", "100", "one_way", "short", "-400", "USD"},
		{"inverse delivery quote not multiplied", adapter.KindInverseDelivery, "quote", "500", "100", "hedged", "long", "500", "USD"},
		{"unknown mode preserves direction and absolute size", adapter.KindLinearPerpetual, "base", "2", "", "", "short", "2", "BTC"},
		{"missing factor", adapter.KindInversePerpetual, "contracts", "4", "", "one_way", "long", "", "USD"},
		{"zero factor", adapter.KindLinearPerpetual, "contracts", "4", "0", "hedged", "long", "", "BTC"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &valuation.AccountValuation{AccountID: uuid.New(), Freshness: valuation.FreshnessFresh, AccountStructure: string(adapter.StructureBinanceClassic)}
			id := uuid.New()
			row, err := positionRow(account, &sqlcgen.ListPositionsByReportRow{
				FuturesContractID:     id[:],
				Platform:              "binance",
				FuturesSymbol:         "BTCUSD",
				Kind:                  tc.kind,
				BaseAssetSymbol:       nullString("BTC"),
				QuoteAssetSymbol:      nullString("USD"),
				SettlementAssetSymbol: nullString("BTC"),
				ContractSize:          nullString(tc.factor),
				PositionKey:           "ref",
				Side:                  tc.side,
				SourceQuantity:        tc.quantity,
				SourceQuantityUnit:    tc.unit,
			})
			if err != nil {
				t.Fatal(err)
			}
			completePosition(&row, account, positionMetadata{mode: nullString(tc.mode)})
			if stringValue(row.Size) != tc.want || stringValue(row.SizeSymbol) != tc.currency {
				t.Fatalf("Size=%v %v", row.Size, row.SizeSymbol)
			}
			if row.SourceQuantity != tc.quantity || row.Side != tc.side {
				t.Fatal("source quantity or direction changed")
			}
			if tc.mode == "" && (len(row.Issues) == 0 || row.Issues[0].Code != "position_mode_unknown") {
				t.Fatal("missing mode was not named")
			}
		})
	}
}

func TestSettleMarginBasisConversionAndPortfolio(t *testing.T) {
	for _, tc := range []struct {
		name, mode, basis, from, to, mark string
		portfolio                         *bool
		want                              string
	}{
		{"native cross", "cross", "initial", "USDT", "USDT", "", new(false), "100"},
		{"stablecoin conversion", "cross", "initial", "USD", "USDC", "", new(false), "100"},
		{"inverse conversion", "cross", "initial", "USD", "BTC", "50000", new(false), "0.002"},
		{"missing price", "cross", "initial", "USD", "BTC", "", new(false), ""},
		{"zero price", "cross", "initial", "USD", "BTC", "0", new(false), ""},
		{"negative price", "cross", "initial", "USD", "BTC", "-2", new(false), ""},
		{"allocation", "isolated", "allocated", "BTC", "BTC", "", new(false), "100"},
		{"legacy isolated initial is not allocation", "isolated", "initial", "BTC", "BTC", "", new(false), ""},
		{"portfolio cross risk is not allocation", "cross", "initial", "USD", "USD", "", new(true), ""},
		{"portfolio isolated allocation", "isolated", "allocated", "USD", "USD", "", new(true), "100"},
		{"unknown account regime", "cross", "initial", "USD", "USD", "", nil, ""},
		{"unrelated currency", "cross", "initial", "EUR", "BTC", "50000", new(false), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := PositionRow{Margin: new("100"), MarginSetting: new(tc.mode), MarginBasis: new(tc.basis), MarginAssetSymbol: new(tc.from), SettlementAssetSymbol: new(tc.to), BaseAssetSymbol: new("BTC"), QuoteAssetSymbol: new("USD"), MarkPrice: nullDecimal(nullString(tc.mark)), PortfolioMargin: tc.portfolio}
			if got := stringValue(settlePositionMargin(&row)); got != tc.want {
				t.Fatalf("settle margin=%q, want %q", got, tc.want)
			}
		})
	}
}

func TestPortfolioUsesSourceReportMode(t *testing.T) {
	account := &valuation.AccountValuation{AccountStructure: string(adapter.StructureBybitUTA2), SourceMarginMode: new(string(adapter.MarginBybitPM))}
	if value := portfolioMargin(account); value == nil || !*value {
		t.Fatal("source portfolio mode lost")
	}
	account.SourceMarginMode = nil
	if portfolioMargin(account) != nil {
		t.Fatal("unknown historical mode was guessed")
	}
}

func TestBinanceCrossMarginCalculationAndSourcePreference(t *testing.T) {
	for _, tc := range []struct{ name, kind, unit, quantity, factor, settle, want string }{
		{"linear perpetual base", adapter.KindLinearPerpetual, "base", "-0.5", "100", "USDT", "250"},
		{"linear delivery contracts", adapter.KindLinearDelivery, "contracts", "5", "0.1", "USDT", "250"},
		{"inverse perpetual contracts", adapter.KindInversePerpetual, "contracts", "5", "100", "BTC", "0.25"},
		{"inverse delivery quote", adapter.KindInverseDelivery, "quote", "500", "100", "BTC", "0.25"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := PositionRow{
				Platform: "binance", AccountType: "portfolio_margin", Kind: tc.kind,
				SourceQuantity: tc.quantity, SourceQuantityUnit: tc.unit, ContractSize: new(tc.factor),
				BaseAssetSymbol: new("BTC"), QuoteAssetSymbol: new("USDT"), SettlementAssetSymbol: new(tc.settle),
				MarkPrice: new("1000"), Leverage: new("2"), MarginSetting: new("cross"), PortfolioMargin: new(true),
			}
			if got := stringValue(settlePositionMargin(&row)); got != tc.want || stringValue(row.MarginSource) != "calculated" || row.MarginUnavailableReason != nil {
				t.Fatalf("margin=%q source=%v reason=%v", got, row.MarginSource, row.MarginUnavailableReason)
			}
			if row.Margin != nil || row.MarginBasis != nil || row.SourceQuantity != tc.quantity {
				t.Fatal("calculation changed a source amount or basis")
			}
			row.Margin, row.MarginAssetSymbol, row.MarginBasis = new("7"), new(tc.settle), new("initial")
			if got := stringValue(settlePositionMargin(&row)); got != "7" || stringValue(row.MarginSource) != "reported" {
				t.Fatalf("reliable source was not preferred: %q %+v", got, row)
			}
		})
	}
	// Binance screenshots approximately match this calculation; display prices
	// and exchange UI updates are not an atomic reconciliation.
	row := PositionRow{
		Platform: "binance", AccountType: "portfolio_margin", Kind: adapter.KindLinearPerpetual,
		SourceQuantity: "0.5", SourceQuantityUnit: "base", BaseAssetSymbol: new("ZEC"), QuoteAssetSymbol: new("USDT"), SettlementAssetSymbol: new("USDT"),
		MarkPrice: new("1317.81"), Leverage: new("3"), MarginSetting: new("cross"), PortfolioMargin: new(true),
	}
	if got := stringValue(settlePositionMargin(&row)); got != "219.635" {
		t.Fatalf("Binance example %q", got)
	}
	// A missing report amount in classic cross may use the same formula.
	row.AccountType, row.PortfolioMargin = "um_futures", new(false)
	if stringValue(settlePositionMargin(&row)) != "219.635" {
		t.Fatal("Classic cross fallback unavailable")
	}
}

func TestCalculatedMarginUnknownsAndPlatformLimits(t *testing.T) {
	base := PositionRow{
		Platform: "binance", AccountType: "portfolio_margin", Kind: adapter.KindInverseDelivery,
		SourceQuantity: "2", SourceQuantityUnit: "contracts", ContractSize: new("100"),
		BaseAssetSymbol: new("BTC"), QuoteAssetSymbol: new("USD"), SettlementAssetSymbol: new("BTC"),
		MarkPrice: new("50000"), Leverage: new("10"), MarginSetting: new("cross"), PortfolioMargin: new(true),
	}
	for _, tc := range []struct {
		name   string
		change func(*PositionRow)
	}{
		{"missing factor", func(r *PositionRow) { r.ContractSize = nil }},
		{"zero leverage", func(r *PositionRow) { r.Leverage = new("0") }},
		{"missing leverage", func(r *PositionRow) { r.Leverage = nil }},
		{"missing mark", func(r *PositionRow) { r.MarkPrice = nil }},
		{"negative mark", func(r *PositionRow) { r.MarkPrice = new("-1") }},
		{"unknown currency", func(r *PositionRow) { r.QuoteAssetSymbol = nil }},
		{"incompatible inverse settle", func(r *PositionRow) { r.SettlementAssetSymbol = new("USDT") }},
		{"Isolated is never calculated", func(r *PositionRow) { r.MarginSetting = new("isolated"); r.MarginBasis = new("initial") }},
		{"Bybit PM risk not allocated", func(r *PositionRow) { r.Platform = "bybit"; r.AccountType = "unified" }},
		{"OKX PM risk not allocated", func(r *PositionRow) { r.Platform = "okx"; r.AccountType = "trading" }},
		{"Kraken effective leverage not inverted", func(r *PositionRow) {
			r.Platform = "kraken"
			r.AccountType = "coin_m"
			r.PortfolioMargin = new(false)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := base
			tc.change(&row)
			if settlePositionMargin(&row) != nil || row.MarginSource != nil || row.MarginUnavailableReason == nil {
				t.Fatalf("unknown margin or reason mishandled: %+v", row)
			}
		})
	}
	// Bybit's source includes fee/hedge treatment; preserve it rather than
	// replacing it with the Binance formula, even with the same inputs.
	base.Platform, base.AccountType, base.PortfolioMargin = "bybit", "unified", new(false)
	base.Margin, base.MarginAssetSymbol, base.MarginBasis = new("0.00966596"), new("BTC"), new("initial")
	if stringValue(settlePositionMargin(&base)) != "0.00966596" || stringValue(base.MarginSource) != "reported" {
		t.Fatal("Bybit reported requirement was replaced")
	}
}

func TestLegacyBinancePMUsesStoredPositionFacts(t *testing.T) {
	account := &valuation.AccountValuation{AccountStructure: string(adapter.StructureBinancePM), Freshness: valuation.FreshnessFresh}
	row := PositionRow{
		Platform: "binance", AccountType: "portfolio_margin", Kind: adapter.KindLinearPerpetual,
		SourceQuantity: "0.5", SourceQuantityUnit: "base", BaseAssetSymbol: new("BTC"), QuoteAssetSymbol: new("USDT"), SettlementAssetSymbol: new("USDT"),
		MarkPrice: new("1000"), Leverage: new("2"), NotionalUSD: new("500"),
	}
	completePosition(&row, account, positionMetadata{mode: nullString("one_way")})
	if stringValue(row.SettleMargin) != "250" || stringValue(row.MarginSetting) != "cross" || stringValue(row.MarginSource) != "calculated" || len(row.Issues) != 0 {
		t.Fatalf("old PM report %+v", row)
	}
	if row.AccountStructure != string(adapter.StructureBinancePM) || row.AccountMarginMode != nil || stringValue(row.DisplayLeverage) != "2" {
		t.Fatalf("old PM account context or leverage %+v", row)
	}
}

func TestPositionRowsRetainAccountStructureAndMarginMode(t *testing.T) {
	account := &valuation.AccountValuation{
		AccountStructure: string(adapter.StructureOKXUnified),
		SourceMarginMode: new(string(adapter.MarginOKXPM)),
		Freshness:        valuation.FreshnessFresh,
	}
	row := PositionRow{
		Platform: "okx", AccountType: "trading", Kind: adapter.KindLinearPerpetual,
		SourceQuantity: "1", SourceQuantityUnit: "base", BaseAssetSymbol: new("BTC"), QuoteAssetSymbol: new("USDT"), SettlementAssetSymbol: new("USDT"),
		MarkPrice: new("100"), Leverage: new("0"), MarginSetting: new("cross"),
	}
	completePosition(&row, account, positionMetadata{mode: nullString("one_way")})
	if row.AccountStructure != string(adapter.StructureOKXUnified) || stringValue(row.AccountMarginMode) != string(adapter.MarginOKXPM) || stringValue(row.DisplayLeverage) != "" {
		t.Fatalf("reported account context or leverage %+v", row)
	}
}

func TestOKXInverseMarginUnitsAreVerifiedOnce(t *testing.T) {
	base := PositionRow{
		Platform: "okx", Kind: adapter.KindInversePerpetual, SourceQuantity: "2", SourceQuantityUnit: "contracts", ContractSize: new("10"),
		BaseAssetSymbol: new("ETH"), QuoteAssetSymbol: new("USD"), SettlementAssetSymbol: new("ETH"), MarkPrice: new("2687.06"), Leverage: new("3"),
		Margin: new("0.0024810263509809"), MarginAssetSymbol: new("USD"), MarginBasis: new("initial"), MarginSetting: new("cross"), PortfolioMargin: new(false),
	}
	for _, from := range []string{"USD", "ETH"} {
		row := base
		row.MarginAssetSymbol = new(from)
		row.MarginAssetSymbol = verifiedOKXMarginAssetSymbol(&row)
		if stringValue(row.MarginAssetSymbol) != "ETH" || stringValue(settlePositionMargin(&row)) != "0.0024810263509809" {
			t.Fatalf("native amount converted twice: %+v", row)
		}
	}
	usd := base
	usd.Margin = new("6.666666666666667")
	if stringValue(verifiedOKXMarginAssetSymbol(&usd)) != "USD" {
		t.Fatal("documented USD candidate was not recognized")
	}
	for _, tc := range []struct {
		name   string
		change func(*PositionRow)
	}{
		{"neither candidate", func(r *PositionRow) { r.Margin = new("17") }},
		{"ambiguous candidates", func(r *PositionRow) { r.MarkPrice = new("1"); r.Margin = new("6.666666666666667") }},
		{"missing source currency", func(r *PositionRow) { r.MarginAssetSymbol = nil }},
		{"unrelated currency", func(r *PositionRow) { r.MarginAssetSymbol = new("EUR") }},
		{"missing contract factor", func(r *PositionRow) { r.ContractSize = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := base
			tc.change(&row)
			if verifiedOKXMarginAssetSymbol(&row) != nil {
				t.Fatal("unverified source unit guessed")
			}
		})
	}
	if !marginMatches(decimal.ParseOrZero("100.000001"), decimal.ParseOrZero("100")) || marginMatches(decimal.ParseOrZero("100.0000011"), decimal.ParseOrZero("100")) {
		t.Fatal("unit-validation tolerance boundary changed")
	}
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func TestDisplayLeverageUsesRetainedAmountsWithoutDoubleRounding(t *testing.T) {
	base := PositionRow{MarginSetting: new("isolated"), SettleMargin: new("1000"), SettlementAssetSymbol: new("USDT"), BaseAssetSymbol: new("BTC"), QuoteAssetSymbol: new("USD"), MarkPrice: new("50000"), NotionalUSD: new("1884.999999999999999999999999999999"), Leverage: new("10"), PortfolioMargin: new(true)}
	for _, tc := range []struct {
		name   string
		change func(*PositionRow)
		want   string
	}{
		{"source precision", func(*PositionRow) {}, "1.884999999999999999999999999999999"},
		{"zero notional", func(r *PositionRow) { r.NotionalUSD = new("0") }, "0"},
		{"base settlement", func(r *PositionRow) {
			r.SettleMargin = new("0.002")
			r.SettlementAssetSymbol = new("BTC")
			r.NotionalUSD = new("200")
		}, "2"},
		{"USD settlement", func(r *PositionRow) {
			r.SettlementAssetSymbol = new("USD")
			r.MarkPrice = nil
			r.NotionalUSD = new("1880")
		}, "1.88"},
		{"USDC settlement", func(r *PositionRow) {
			r.SettlementAssetSymbol = new("USDC")
			r.MarkPrice = nil
			r.NotionalUSD = new("1880")
		}, "1.88"},
		{"missing allocation", func(r *PositionRow) { r.SettleMargin = nil }, ""},
		{"zero allocation", func(r *PositionRow) { r.SettleMargin = new("0") }, ""},
		{"negative allocation", func(r *PositionRow) { r.SettleMargin = new("-1") }, ""},
		{"invalid allocation", func(r *PositionRow) { r.SettleMargin = new("NaN") }, ""},
		{"missing notional", func(r *PositionRow) { r.NotionalUSD = nil }, ""},
		{"invalid notional", func(r *PositionRow) { r.NotionalUSD = new("Infinity") }, ""},
		{"unknown settlement", func(r *PositionRow) { r.SettlementAssetSymbol = nil }, ""},
		{"unsupported settlement", func(r *PositionRow) { r.SettlementAssetSymbol = new("EUR") }, ""},
		{"missing base mark", func(r *PositionRow) { r.SettlementAssetSymbol = new("BTC"); r.MarkPrice = nil }, ""},
		{"nonpositive base mark", func(r *PositionRow) { r.SettlementAssetSymbol = new("BTC"); r.MarkPrice = new("0") }, ""},
		{"incompatible base quote", func(r *PositionRow) { r.SettlementAssetSymbol = new("BTC"); r.QuoteAssetSymbol = new("EUR") }, ""},
		{"cross source", func(r *PositionRow) { r.MarginSetting = new("cross"); r.PortfolioMargin = new(false) }, "10"},
		{"portfolio cross", func(r *PositionRow) { r.MarginSetting = new("cross") }, "10"},
		{"portfolio cross without leverage", func(r *PositionRow) {
			r.MarginSetting = new("cross")
			r.Leverage = nil
		}, ""},
		{"portfolio cross zero leverage", func(r *PositionRow) {
			r.MarginSetting = new("cross")
			r.Leverage = new("0")
		}, ""},
		{"invalid cross source", func(r *PositionRow) {
			r.MarginSetting = new("cross")
			r.PortfolioMargin = new(false)
			r.Leverage = new("-1")
		}, ""},
		{"unknown setting", func(r *PositionRow) { r.MarginSetting = nil }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := base
			tc.change(&row)
			source := stringValue(row.Leverage)
			if got := stringValue(displayPositionLeverage(&row)); got != tc.want {
				t.Fatalf("display leverage %q, want %q", got, tc.want)
			}
			if stringValue(row.Leverage) != source {
				t.Fatal("display calculation changed the source leverage")
			}
		})
	}
}
