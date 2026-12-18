package mysql_test

import (
	"bytes"
	"context"
	"database/sql"
	"strconv"
	"strings"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/pressly/goose/v3"

	"github.com/rbee3u/plutus/db/migrations"
	"github.com/rbee3u/plutus/internal/infra/mysql"
	"github.com/rbee3u/plutus/internal/testsupport/mysqltest"
)

func TestMigrateUpAndSeeds(t *testing.T) {
	db := mysqltest.OpenTestDB(t)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// Up is idempotent on an already migrated database.
	if err := mysql.Up(ctx, db); err != nil {
		t.Fatalf("up: %v", err)
	}
	if err := mysql.CheckEnvironment(ctx, db); err != nil {
		t.Fatalf("environment: %v", err)
	}
	version, err := mysql.CurrentVersion(db)
	if err != nil {
		t.Fatal(err)
	}
	if version != mysql.ExpectedSchemaVersion {
		t.Fatalf("version %d, want %d", version, mysql.ExpectedSchemaVersion)
	}

	var tables int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = 'BASE TABLE' AND TABLE_NAME <> 'goose_db_version'").Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 31 {
		t.Fatalf("base tables %d, want 31", tables)
	}
}

func TestMigrateStatusOutput(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	var output bytes.Buffer
	t.Cleanup(func() { mysql.SetMigrationLogger(nil) })
	if err := mysql.Status(db, &output); err != nil {
		t.Fatalf("status: %v", err)
	}

	result := output.String()
	if !strings.HasSuffix(result, "\n") {
		t.Fatalf("status must end with a newline: %q", result)
	}
	lines := strings.Split(strings.TrimSuffix(result, "\n"), "\n")
	entries, err := migrations.FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != len(entries)+2 {
		t.Fatalf("got %d lines, want two header lines and %d migration rows: %q", len(lines), len(entries), result)
	}
	if !strings.Contains(lines[0], "Applied At") || !strings.Contains(lines[0], "Migration") || !strings.HasPrefix(strings.TrimSpace(lines[1]), "===") {
		t.Fatalf("unexpected status header: %q", lines[:2])
	}
	for i, entry := range entries {
		if !strings.HasSuffix(lines[i+2], " -- "+entry.Name()) {
			t.Errorf("migration row %d: got %q, want %s", i, lines[i+2], entry.Name())
		}
	}
}

// emptyTestDatabase creates a throwaway database that has not been migrated yet. The package
// database is created already migrated, so an upgrade test needs its own starting point.
func emptyTestDatabase(t *testing.T, ctx context.Context) *sql.DB {
	t.Helper()
	dsn := mysqltest.GotestDSN(t)
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	name := "plutus_gotest_" + strconv.FormatInt(time.Now().Unix(), 10) + "_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	admin, err := mysql.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		_, _ = admin.ExecContext(cleanup, "DROP DATABASE IF EXISTS `"+name+"`")
		_ = admin.Close()
	})
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci"); err != nil {
		t.Fatal(err)
	}
	cfg.DBName = name
	db, err := mysql.Open(cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// TestLoansBackfillAddsTheSelectedAccountToExistingIdentities exercises the append-only upgrade
// instead of a fresh install: identities created before the migration must gain one selected
// loans account, and platforms without a loan product must keep none. A fresh database never
// reaches this path because it has no identities when the migration runs.
func TestLoansBackfillAddsTheSelectedAccountToExistingIdentities(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db := emptyTestDatabase(t, ctx)

	if err := goose.SetDialect("mysql"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.FS)
	if err := goose.UpToContext(ctx, db, ".", 20261208150000); err != nil {
		t.Fatalf("up to the pre-loans schema: %v", err)
	}

	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	userID := uuid.New()
	portfolioID := uuid.New()
	if _, err := db.ExecContext(ctx, "INSERT INTO users (id, username, username_key, status, password_hash, created_at, updated_at) VALUES (?, 'owner', 'owner', 'active', 'x', ?, ?)", userID[:], now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO portfolios (id, user_id, name, name_key, timezone, version, created_at, updated_at) VALUES (?, ?, 'Main', 'main', 'UTC', 1, ?, ?)", portfolioID[:], userID[:], now, now); err != nil {
		t.Fatal(err)
	}
	identityIDs := map[string]uuid.UUID{}
	for platform, structure := range map[string]string{"binance": "binance_classic", "okx": "okx_unified", "bybit": "bybit_uta"} {
		id := uuid.New()
		identityIDs[platform] = id
		if _, err := db.ExecContext(ctx, `INSERT INTO identities (portfolio_id, id, platform, display_name, display_name_key, account_structure, connection_status, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, 'unconfigured', 1, ?, ?)`, portfolioID[:], id[:], platform, platform, platform, structure, now, now); err != nil {
			t.Fatal(err)
		}
		accountID := uuid.New()
		if _, err := db.ExecContext(ctx, "INSERT INTO accounts (portfolio_id, id, identity_id, account_type, selected) VALUES (?, ?, ?, 'spot', TRUE)", portfolioID[:], accountID[:], id[:]); err != nil {
			t.Fatal(err)
		}
	}

	if err := mysql.Up(ctx, db); err != nil {
		t.Fatalf("up: %v", err)
	}
	version, err := mysql.CurrentVersion(db)
	if err != nil {
		t.Fatal(err)
	}
	if version != mysql.ExpectedSchemaVersion {
		t.Fatalf("version %d, want %d", version, mysql.ExpectedSchemaVersion)
	}
	for platform, want := range map[string]bool{"binance": true, "okx": true, "bybit": false} {
		identityID := identityIDs[platform]
		var count, selected int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(selected), 0) FROM accounts
			WHERE portfolio_id = ? AND identity_id = ? AND account_type = 'loans'`, portfolioID[:], identityID[:]).Scan(&count, &selected); err != nil {
			t.Fatal(err)
		}
		if want && (count != 1 || selected != 1) {
			t.Fatalf("%s loans account count %d selected %d, want one selected account", platform, count, selected)
		}
		if !want && count != 0 {
			t.Fatalf("%s gained %d loans accounts, want none", platform, count)
		}
	}
}

// TestRiskPolicyRatesDefaultsOnExistingRows exercises the append-only upgrade:
// a saved risk row created before the two metrics existed must gain the
// documented defaults, and every portfolio threshold row must inherit it.
func TestRiskPolicyRatesDefaultsOnExistingRows(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db := emptyTestDatabase(t, ctx)

	if err := goose.SetDialect("mysql"); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(migrations.FS)
	if err := goose.UpToContext(ctx, db, ".", 20261208190000); err != nil {
		t.Fatalf("up to the pre-rates schema: %v", err)
	}

	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	userID := uuid.New()
	portfolioIDs := []uuid.UUID{uuid.New(), uuid.New()}
	if _, err := db.ExecContext(ctx, "INSERT INTO users (id, username, username_key, status, password_hash, created_at, updated_at) VALUES (?, 'owner', 'owner', 'active', 'x', ?, ?)", userID[:], now, now); err != nil {
		t.Fatal(err)
	}
	for i, portfolioID := range portfolioIDs {
		name := "main"
		if i == 1 {
			name = "alt"
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO portfolios
			(id, user_id, name, name_key, timezone, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'UTC', 1, ?, ?)`, portfolioID[:], userID[:], name, name, now, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO risk_settings
		(user_id, leverage_medium_threshold, leverage_high_threshold, mmr_medium_threshold, mmr_high_threshold,
		 warning_telegram_enabled, critical_telegram_enabled, version, created_at, updated_at)
		VALUES (?, 2, 4, 0.025, 0.1, FALSE, FALSE, 7, ?, ?)`, userID[:], now, now); err != nil {
		t.Fatal(err)
	}

	if err := mysql.Up(ctx, db); err != nil {
		t.Fatalf("up: %v", err)
	}
	if version, err := mysql.CurrentVersion(db); err != nil || version != mysql.ExpectedSchemaVersion {
		t.Fatalf("version %d (err %v), want %d", version, err, mysql.ExpectedSchemaVersion)
	}

	for _, portfolioID := range portfolioIDs {
		var distanceMedium, distanceHigh, ltvMedium, ltvHigh, leverageHigh string
		var version uint64
		if err := db.QueryRowContext(ctx, `SELECT liquidation_distance_medium_threshold, liquidation_distance_high_threshold,
			ltv_medium_threshold, ltv_high_threshold, leverage_high_threshold, version
			FROM portfolio_risk_thresholds WHERE portfolio_id = ?`, portfolioID[:]).Scan(&distanceMedium, &distanceHigh, &ltvMedium, &ltvHigh, &leverageHigh, &version); err != nil {
			t.Fatal(err)
		}
		if distanceMedium != "0.5000" || distanceHigh != "0.2000" || ltvMedium != "0.7000" || ltvHigh != "0.8000" {
			t.Fatalf("upgraded thresholds = %s/%s/%s/%s, want defaults", distanceMedium, distanceHigh, ltvMedium, ltvHigh)
		}
		if leverageHigh != "4.00" || version != 1 {
			t.Fatalf("portfolio row = leverage %s version %d, want 4.00 and 1", leverageHigh, version)
		}
	}
	var channelVersion uint64
	if err := db.QueryRowContext(ctx, `SELECT version FROM risk_settings WHERE user_id = ?`, userID[:]).Scan(&channelVersion); err != nil {
		t.Fatal(err)
	}
	if channelVersion != 7 {
		t.Fatalf("channel row version %d, want 7", channelVersion)
	}
}
