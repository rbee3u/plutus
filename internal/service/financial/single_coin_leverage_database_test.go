package financial

import (
	"crypto/sha256"
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/service/auth"
	"github.com/rbee3u/plutus/internal/service/identity"
	"github.com/rbee3u/plutus/internal/service/portfolio"
	"github.com/rbee3u/plutus/internal/service/valuation"
	"github.com/rbee3u/plutus/internal/shared/decimal"
	"github.com/rbee3u/plutus/internal/testsupport/mysqltest"
)

func TestSingleCoinLeverageGroupsAndUnavailableInputs(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	at := time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)

	user, err := auth.NewService(db, time.Hour, 24*time.Hour).CreateUser(ctx, "hedge-"+uuid.NewString()[:8], "Correct=123456")
	if err != nil {
		t.Fatal(err)
	}
	owned, err := portfolio.NewService(db).List(ctx, user.ID)
	if err != nil || len(owned) != 1 {
		t.Fatalf("portfolio: %+v %v", owned, err)
	}
	p := PortfolioContext{ID: owned[0].ID, Timezone: "UTC"}

	identities, err := identity.NewService(db, identity.Options{})
	if err != nil {
		t.Fatal(err)
	}
	item, err := identities.Create(ctx, p.ID, &identity.CreateInput{
		ActorUserID:          user.ID,
		Platform:             adapter.PlatformBinance,
		DisplayName:          "Main",
		AccountStructure:     adapter.StructureBinancePM,
		SelectedAccountTypes: []adapter.AccountType{"portfolio_margin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var accountID uuid.UUID
	for _, account := range item.Accounts {
		if account.AccountType == "portfolio_margin" {
			accountID = account.ID
		}
	}
	if accountID == uuid.Nil {
		t.Fatalf("portfolio margin account missing: %+v", item.Accounts)
	}

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	cycle := uuid.New()
	exec("INSERT INTO collection_cycles (portfolio_id,id,status,trigger_kind,available_at,created_at,collection_finished_at,finished_at) VALUES (?,?,'succeeded','schedule',?,?,?,?)", p.ID[:], cycle[:], at, at, at, at)
	reportID := uuid.New()
	exec("INSERT INTO account_reports (id,portfolio_id,cycle_id,account_id,status,collected_at,recorded_at,reported_equity_usd) VALUES (?,?,?,?,'succeeded',?,?,'100000')", reportID[:], p.ID[:], cycle[:], accountID[:], at, at)

	assets := map[string]uuid.UUID{}
	for _, symbol := range []string{"BTC", "SOL", "BNB", "XRP", "DOGE", "LTC"} {
		id := uuid.New()
		assets[symbol] = id
		exec("INSERT INTO assets (id,portfolio_id,platform,symbol,canonical_asset_symbol,first_observed_at,last_observed_at,mapping_version) VALUES (?,?,'binance',?,?,?,?,1)", id[:], p.ID[:], symbol, symbol, at, at)
	}
	for symbol, price := range map[string]string{"BTC": "50000", "SOL": "100", "BNB": "300", "DOGE": "0.1", "LTC": "100"} {
		id := uuid.New()
		exec("INSERT INTO price_observations (id,portfolio_id,source_market_ref,platform,requested_canonical_asset_symbol,retrieved_at,price,quote_canonical_asset_symbol) VALUES (?,?,'fixture','binance',?,?,?, 'USDT')", id[:], p.ID[:], symbol, at, price)
	}

	balances := map[string][2]string{
		"BTC":  {"2", "0.5"}, // Q = 1.5, price 50000, factor 0.9 => C = 67500
		"SOL":  {"0.5", "1"}, // Q = -0.5, price 100 => C = -50
		"BNB":  {"1", "0"},   // Q = 1, price 300, no factor => rate unavailable
		"XRP":  {"3", "0"},   // Q = 3, no price => price unavailable
		"DOGE": {"10", "0"},  // Q = 10, price 0.1, factor 0 => C = 0
		"LTC":  {"0", "-1"},  // equity 0 but Q = 1, price 100, factor 0.8 => C = 80
	}
	for symbol, values := range balances {
		assetID := assets[symbol]
		exec("INSERT INTO balances (portfolio_id,report_id,asset_id,equity,unrealized_pnl) VALUES (?,?,?,?,?)", p.ID[:], reportID[:], assetID[:], values[0], values[1])
	}

	type position struct {
		key, symbol, kind, base, quote, settle, side, qty, mark, pnl string
	}
	positions := []position{
		{"btc-usdt-short", "BTCUSDT", adapter.KindLinearPerpetual, "BTC", "USDT", "USDT", adapter.SideShort, "1", "50000", "-1000"},
		{"btc-usdc-short", "BTCUSDC", adapter.KindLinearPerpetual, "BTC", "USDC", "USDC", adapter.SideShort, "1", "50000", "-500"},
		{"btc-long", "BTCUSDT", adapter.KindLinearPerpetual, "BTC", "USDT", "USDT", adapter.SideLong, "5", "50000", "100000"},
		{"eth-short", "ETHUSDT", adapter.KindLinearPerpetual, "ETH", "USDT", "USDT", adapter.SideShort, "1", "3000", "0"},
		{"sol-short", "SOLUSDT", adapter.KindLinearPerpetual, "SOL", "USDT", "USDT", adapter.SideShort, "1", "100", "0"},
		{"bnb-short", "BNBUSDT", adapter.KindLinearPerpetual, "BNB", "USDT", "USDT", adapter.SideShort, "0.1", "300", "-10"},
		{"xrp-short", "XRPUSDT", adapter.KindLinearPerpetual, "XRP", "USDT", "USDT", adapter.SideShort, "100", "1", "0"},
		{"doge-short", "DOGEUSDT", adapter.KindLinearPerpetual, "DOGE", "USDT", "USDT", adapter.SideShort, "100", "0.1", "-1"},
		{"btc-inverse-short", "BTCUSD_PERP", adapter.KindInversePerpetual, "BTC", "USD", "BTC", adapter.SideShort, "2", "50000", "1"},
		{"ltc-short", "LTCUSDT", adapter.KindLinearPerpetual, "LTC", "USDT", "USDT", adapter.SideShort, "1", "100", "-20"},
	}
	for _, pos := range positions {
		contractID := uuid.New()
		hash := sha256.Sum256([]byte(pos.symbol + ":" + pos.key))
		exec(`INSERT INTO futures_contracts
			(portfolio_id,id,platform,symbol,terms_hash,kind,base_asset_symbol,quote_asset_symbol,settlement_asset_symbol,contract_size,first_observed_at,last_observed_at)
			VALUES (?,?,'binance',?,?,?,?,?,?,1,?,?)`,
			p.ID[:], contractID[:], pos.symbol, hash[:], pos.kind, pos.base, pos.quote, pos.settle, at, at)
		exec(`INSERT INTO futures_positions
			(portfolio_id,report_id,position_key,futures_contract_id,side,position_mode,source_quantity,source_quantity_unit,entry_price,mark_price,unrealized_pnl)
			VALUES (?,?,?,?,?,'one_way',?,'base','1',?,?)`,
			p.ID[:], reportID[:], pos.key, contractID[:], pos.side, pos.qty, pos.mark, pos.pnl)
	}
	missingBaseContract := uuid.New()
	missingBaseHash := sha256.Sum256([]byte("ADABTC:ada-btc-short"))
	exec(`INSERT INTO futures_contracts
		(portfolio_id,id,platform,symbol,terms_hash,kind,base_asset_symbol,quote_asset_symbol,settlement_asset_symbol,contract_size,first_observed_at,last_observed_at)
		VALUES (?,?,'binance',?,?,?,NULL,?,?,1,?,?)`,
		p.ID[:], missingBaseContract[:], "ADABTC", missingBaseHash[:], adapter.KindLinearPerpetual, "BTC", "BTC", at, at)
	exec(`INSERT INTO futures_positions
		(portfolio_id,report_id,position_key,futures_contract_id,side,position_mode,source_quantity,source_quantity_unit,entry_price,mark_price,unrealized_pnl)
		VALUES (?,?,?,?,?,'one_way',?,'base','1',?,?)`,
		p.ID[:], reportID[:], "ada-btc-short", missingBaseContract[:], adapter.SideShort, "1", "0.0001", "0")
	for _, row := range []struct{ symbol, factor string }{{"BTC", "0.9"}, {"DOGE", "0"}, {"LTC", "0.8"}} {
		assetID := assets[row.symbol]
		exec("INSERT INTO account_collateral_factors (portfolio_id,account_id,asset_id,report_id,factor) VALUES (?,?,?,?,?)", p.ID[:], accountID[:], assetID[:], reportID[:], row.factor)
	}

	if _, err := valuation.NewService(db).WritePoint(ctx, p.ID, cycle, at); err != nil {
		t.Fatal(err)
	}
	service := NewService(db, valuation.NewService(db))
	list, err := service.FlatPositions(ctx, p, &ListFilter{Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]PositionRow{}
	for _, row := range list.Items {
		rows[row.PositionKey] = row
	}
	ratio := func(numerator, denominator int64) *string {
		value := decimal.Compact(new(big.Rat).Quo(big.NewRat(numerator, 1), big.NewRat(denominator, 1)).FloatString(30))
		return &value
	}
	btcValue := ratio(100000, 66000)
	for _, key := range []string{"btc-usdt-short", "btc-usdc-short"} {
		row := rows[key]
		if row.SingleCoinLeverageState == nil || *row.SingleCoinLeverageState != SingleCoinLeverageComputed ||
			row.SingleCoinLeverage == nil || *row.SingleCoinLeverage != *btcValue || row.SingleCoinLeverageReason != nil {
			t.Errorf("%s leverage = state %v value %v reason %v, want computed %s", key, row.SingleCoinLeverageState, row.SingleCoinLeverage, row.SingleCoinLeverageReason, *btcValue)
		}
	}
	if row := rows["btc-long"]; row.SingleCoinLeverageState != nil || row.SingleCoinLeverage != nil || row.SingleCoinLeverageReason != nil {
		t.Errorf("long position received leverage: %+v", row)
	}
	if row := rows["btc-inverse-short"]; row.SingleCoinLeverageState != nil {
		t.Errorf("inverse position received leverage: %+v", row)
	}
	if row := rows["eth-short"]; row.SingleCoinLeverageState == nil || *row.SingleCoinLeverageState != SingleCoinLeverageInfinite || row.SingleCoinLeverage != nil {
		t.Errorf("ETH infinite leverage = %+v", row)
	}
	if row := rows["sol-short"]; row.SingleCoinLeverageState == nil || *row.SingleCoinLeverageState != SingleCoinLeverageComputed || row.SingleCoinLeverage == nil || *row.SingleCoinLeverage != "-2" {
		t.Errorf("SOL negative leverage = %+v", row)
	}
	if row := rows["doge-short"]; row.SingleCoinLeverageState == nil || *row.SingleCoinLeverageState != SingleCoinLeverageComputed || row.SingleCoinLeverage == nil || *row.SingleCoinLeverage != "-10" {
		t.Errorf("DOGE zero-factor leverage = %+v", row)
	}
	if row := rows["ltc-short"]; row.SingleCoinLeverageState == nil || *row.SingleCoinLeverageState != SingleCoinLeverageComputed || row.SingleCoinLeverage == nil || *row.SingleCoinLeverage != *ratio(100, 60) {
		t.Errorf("LTC zero-equity leverage = %+v", row)
	}
	if row := rows["ada-btc-short"]; row.SingleCoinLeverageState != nil || row.SingleCoinLeverage != nil || row.SingleCoinLeverageReason != nil {
		t.Errorf("out-of-scope contract with unavailable metadata received leverage: %+v", row)
	}
	for key, reason := range map[string]string{"bnb-short": LeverageReasonCollateralRate, "xrp-short": LeverageReasonCollateralPrice} {
		row := rows[key]
		if row.SingleCoinLeverageState == nil || *row.SingleCoinLeverageState != SingleCoinLeverageUnavailable ||
			row.SingleCoinLeverageReason == nil || *row.SingleCoinLeverageReason != reason || row.SingleCoinLeverage != nil {
			t.Errorf("%s unavailable leverage = %+v", key, row)
		}
	}

	filtered, err := service.FlatPositions(ctx, p, &ListFilter{Symbol: "BTCUSDC", Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Items) != 1 || filtered.Items[0].PositionKey != "btc-usdc-short" ||
		filtered.Items[0].SingleCoinLeverage == nil || *filtered.Items[0].SingleCoinLeverage != *btcValue {
		t.Fatalf("filtered leverage = %+v %v", filtered.Items, err)
	}
}
