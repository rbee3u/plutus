package averagecost

import (
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/service/auth"
	"github.com/rbee3u/plutus/internal/service/portfolio"
	"github.com/rbee3u/plutus/internal/shared/decimal"
	"github.com/rbee3u/plutus/internal/testsupport/mysqltest"
)

func value(raw string) *string { return &raw }

func rat(t *testing.T, raw string) *big.Rat {
	t.Helper()
	cost, ok := decimal.Parse(raw)
	if !ok {
		t.Fatalf("parse %q", raw)
	}
	return cost
}

func TestPutListAndClearAverageCost(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

	user, err := auth.NewService(db, time.Hour, 24*time.Hour).CreateUser(ctx, "average-cost-"+uuid.NewString()[:8], "Correct=123456")
	if err != nil {
		t.Fatal(err)
	}
	owned, err := portfolio.NewService(db).List(ctx, user.ID)
	if err != nil || len(owned) != 1 {
		t.Fatalf("portfolio: %+v %v", owned, err)
	}
	portfolioID := owned[0].ID
	assetID := uuid.New()
	if _, err := db.ExecContext(ctx,
		"INSERT INTO assets (id,portfolio_id,platform,symbol,canonical_asset_symbol,first_observed_at,last_observed_at,mapping_version) VALUES (?,?,'binance','BTC','BTC',?,?,1)",
		assetID[:], portfolioID[:], at, at); err != nil {
		t.Fatal(err)
	}

	service := NewService(db)

	symbol, stored, err := service.Put(ctx, portfolioID, " btc ", value("61200.5000"))
	if err != nil {
		t.Fatal(err)
	}
	if symbol != "BTC" || stored == nil || *stored != "61200.5" {
		t.Fatalf("put = %q %+v", symbol, stored)
	}
	costs, err := List(ctx, db, portfolioID)
	if err != nil {
		t.Fatal(err)
	}
	cost, ok := costs["BTC"]
	if !ok || cost.Cmp(rat(t, "61200.5")) != 0 {
		t.Fatalf("list = %+v", costs)
	}

	// A later write replaces the value without adding a history row.
	if _, stored, err = service.Put(ctx, portfolioID, "BTC", value("62000")); err != nil || stored == nil || *stored != "62000" {
		t.Fatalf("overwrite = %+v %v", stored, err)
	}
	if costs, err = List(ctx, db, portfolioID); err != nil || len(costs) != 1 {
		t.Fatalf("list after overwrite = %+v %v", costs, err)
	}

	// Zero and null both clear the row.
	if _, stored, err = service.Put(ctx, portfolioID, "BTC", value("0.000")); err != nil || stored != nil {
		t.Fatalf("zero clear = %+v %v", stored, err)
	}
	if costs, err = List(ctx, db, portfolioID); err != nil || len(costs) != 0 {
		t.Fatalf("list after clear = %+v %v", costs, err)
	}
	if _, stored, err = service.Put(ctx, portfolioID, "BTC", nil); err != nil || stored != nil {
		t.Fatalf("null clear = %+v %v", stored, err)
	}

	for _, raw := range []string{"-1", "1,000", "abc", "0.1234567890123456789012345678901"} {
		if _, _, err := service.Put(ctx, portfolioID, "BTC", value(raw)); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%q error = %v, want ErrInvalid", raw, err)
		}
	}
	if _, _, err := service.Put(ctx, portfolioID, "NOPE", value("1")); !errors.Is(err, ErrAssetNotFound) {
		t.Fatalf("unknown asset error = %v, want ErrAssetNotFound", err)
	}
	if _, _, err := service.Put(ctx, portfolioID, "BTC/USDT", value("1")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("malformed symbol error = %v, want ErrInvalid", err)
	}
}

func TestAverageCostIsScopedToOnePortfolio(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	service := NewService(db)

	portfolios := make([]uuid.UUID, 2)
	for i := range portfolios {
		user, err := auth.NewService(db, time.Hour, 24*time.Hour).CreateUser(ctx, "average-cost-"+uuid.NewString()[:8], "Correct=123456")
		if err != nil {
			t.Fatal(err)
		}
		owned, err := portfolio.NewService(db).List(ctx, user.ID)
		if err != nil || len(owned) != 1 {
			t.Fatalf("portfolio: %+v %v", owned, err)
		}
		portfolios[i] = owned[0].ID
		assetID := uuid.New()
		if _, err := db.ExecContext(ctx,
			"INSERT INTO assets (id,portfolio_id,platform,symbol,canonical_asset_symbol,first_observed_at,last_observed_at,mapping_version) VALUES (?,?,'binance','BTC','BTC',?,?,1)",
			assetID[:], portfolios[i][:], at, at); err != nil {
			t.Fatal(err)
		}
	}

	if _, _, err := service.Put(ctx, portfolios[0], "BTC", value("50000")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.Put(ctx, portfolios[1], "BTC", value("70000")); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"50000", "70000"} {
		costs, err := List(ctx, db, portfolios[i])
		if err != nil {
			t.Fatal(err)
		}
		if got := costs["BTC"]; got == nil || got.Cmp(rat(t, want)) != 0 {
			t.Fatalf("portfolio %d cost = %+v, want %s", i, got, want)
		}
	}
}
