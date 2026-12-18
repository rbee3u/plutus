package collection

import (
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/shared/decimal"
)

func TestCollateralFactorsKeepOnlyLatestSuccessfulReport(t *testing.T) {
	h := newHarness(t)
	item := h.createIdentity("Collateral factors", adapter.PlatformBinance, adapter.StructureBinancePM, "portfolio_margin")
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
		if _, err := h.collection.db.ExecContext(h.ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	cycle := func(at time.Time) uuid.UUID {
		id := uuid.New()
		exec("INSERT INTO collection_cycles (portfolio_id,id,status,trigger_kind,available_at,created_at,collection_finished_at,finished_at) VALUES (?,?,'succeeded','schedule',?,?,?,?)", h.portfolioID[:], id[:], at, at, at, at)
		return id
	}
	insert := func(cycleID uuid.UUID, at time.Time, report *adapter.AccountReport) error {
		tx, err := h.collection.db.BeginTx(h.ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if err := h.collection.insertSuccessfulReport(h.ctx, h.collection.q.WithTx(tx), h.portfolioID, cycleID, adapter.PlatformBinance, accountID, report, "", at, at, sql.NullInt64{}); err != nil {
			return err
		}
		return tx.Commit()
	}
	factorReport := func(factor string) *adapter.AccountReport {
		return &adapter.AccountReport{
			AccountType: "portfolio_margin",
			Status:      adapter.StatusSucceeded,
			Balances:    []adapter.Balance{{AssetSymbol: "BTC", Equity: "1", CollateralFactor: &factor}},
		}
	}
	read := func() (int, string) {
		t.Helper()
		var count int
		if err := h.collection.db.QueryRowContext(h.ctx, "SELECT COUNT(*) FROM account_collateral_factors WHERE portfolio_id=? AND account_id=?", h.portfolioID[:], accountID[:]).Scan(&count); err != nil {
			t.Fatal(err)
		}
		var factor string
		if err := h.collection.db.QueryRowContext(h.ctx, "SELECT factor FROM account_collateral_factors WHERE portfolio_id=? AND account_id=? LIMIT 1", h.portfolioID[:], accountID[:]).Scan(&factor); err != nil && err != sql.ErrNoRows {
			t.Fatal(err)
		}
		return count, decimal.Compact(factor)
	}
	at := time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)
	if err := insert(cycle(at), at, factorReport("0.9")); err != nil {
		t.Fatal(err)
	}
	if count, factor := read(); count != 1 || factor != "0.9" {
		t.Fatalf("first success factors = %d %q", count, factor)
	}
	failedCycle := cycle(at.Add(time.Minute))
	tx, err := h.collection.db.BeginTx(h.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := insertFailedReport(h.ctx, h.collection.q.WithTx(tx), h.portfolioID, failedCycle, accountID, adapter.ClassTemporary, "rate unavailable", at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if count, factor := read(); count != 1 || factor != "0.9" {
		t.Fatalf("failed report changed factors = %d %q", count, factor)
	}
	if err := insert(cycle(at.Add(2*time.Minute)), at.Add(2*time.Minute), factorReport("0.75")); err != nil {
		t.Fatal(err)
	}
	if count, factor := read(); count != 1 || factor != "0.75" {
		t.Fatalf("second success factors = %d %q", count, factor)
	}
	if err := insert(cycle(at.Add(3*time.Minute)), at.Add(3*time.Minute), &adapter.AccountReport{AccountType: "portfolio_margin", Status: adapter.StatusSucceeded}); err != nil {
		t.Fatal(err)
	}
	if count, factor := read(); count != 0 || factor != "" {
		t.Fatalf("success without factors left rows = %d %q", count, factor)
	}
}
