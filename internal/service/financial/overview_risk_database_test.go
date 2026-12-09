package financial

import (
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/service/auth"
	"github.com/rbee3u/plutus/internal/service/identity"
	"github.com/rbee3u/plutus/internal/service/portfolio"
	"github.com/rbee3u/plutus/internal/service/valuation"
	"github.com/rbee3u/plutus/internal/shared/risk"
	"github.com/rbee3u/plutus/internal/testsupport/mysqltest"
)

// TestOverviewRatesOrNamesOneAccount locks the read-side split: a known metric
// rates the account, while an account with a report but no known metric is named
// instead of silently rated NORMAL.
func TestOverviewRatesOrNamesOneAccount(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	at := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)

	user, err := auth.NewService(db, time.Hour, 24*time.Hour).CreateUser(ctx, "risk-"+uuid.NewString()[:8], "Correct=123456")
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
		AccountStructure:     adapter.StructureBinanceClassic,
		SelectedAccountTypes: []adapter.AccountType{"um_futures"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var accountID uuid.UUID
	for _, account := range item.Accounts {
		if account.AccountType == "um_futures" {
			accountID = account.ID
		}
	}
	if accountID == uuid.Nil {
		t.Fatal("um_futures account missing")
	}

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	usdtAsset := uuid.New()
	exec("INSERT INTO assets (id,portfolio_id,platform,symbol,canonical_asset_symbol,first_observed_at,last_observed_at,mapping_version) VALUES (?,?,'binance','USDT','USDT',?,?,1)", usdtAsset[:], p.ID[:], at, at)
	writePoint := func(cycle uuid.UUID, evaluatedAt time.Time, adjustedEquity any) {
		t.Helper()
		reportID := uuid.New()
		exec("INSERT INTO collection_cycles (portfolio_id,id,status,trigger_kind,available_at,created_at,collection_finished_at,finished_at) VALUES (?,?,'succeeded','schedule',?,?,?,?)", p.ID[:], cycle[:], evaluatedAt, evaluatedAt, evaluatedAt, evaluatedAt)
		exec("INSERT INTO account_reports (id,portfolio_id,cycle_id,account_id,status,collected_at,recorded_at,adjusted_equity_usd) VALUES (?,?,?,?,'succeeded',?,?,?)", reportID[:], p.ID[:], cycle[:], accountID[:], evaluatedAt, evaluatedAt, adjustedEquity)
		exec("INSERT INTO balances (portfolio_id,report_id,asset_id,equity) VALUES (?,?,?,?)", p.ID[:], reportID[:], usdtAsset[:], "1000")
		if _, err := valuation.NewService(db).WritePoint(ctx, p.ID, cycle, evaluatedAt); err != nil {
			t.Fatal(err)
		}
	}
	policy := risk.Policy{
		RealLeverage:           risk.Limits{Medium: big.NewRat(2, 1), High: big.NewRat(3, 1)},
		MaintenanceMarginRatio: risk.Limits{Medium: big.NewRat(1, 40), High: big.NewRat(1, 10)},
		LiquidationDistance:    risk.Limits{Medium: big.NewRat(1, 2), High: big.NewRat(1, 5)},
		LoanLTV:                risk.Limits{Medium: big.NewRat(7, 10), High: big.NewRat(4, 5)},
	}
	service := NewService(db, valuation.NewService(db))

	unknown := uuid.New()
	writePoint(unknown, at, nil)
	overview, err := service.Overview(ctx, p, &policy)
	if err != nil {
		t.Fatal(err)
	}
	account := onlyOverviewAccount(t, overview)
	if account.RiskLevel != "" || len(account.RiskFactors) != 0 {
		t.Fatalf("unknown equity rated: %+v", account)
	}
	detail, ok := issueDetail(overview.Issues, "risk_unrated")
	if !ok || !strings.Contains(detail, "adjusted equity is unavailable") || !strings.Contains(detail, "USDⓈ-M futures") {
		t.Fatalf("unrated issue = %q (found %v)", detail, ok)
	}

	negative := uuid.New()
	writePoint(negative, at.Add(time.Hour), "-5")
	overview, err = service.Overview(ctx, p, &policy)
	if err != nil {
		t.Fatal(err)
	}
	account = onlyOverviewAccount(t, overview)
	if account.RiskLevel != string(risk.High) || len(account.RiskFactors) != 1 ||
		account.RiskFactors[0].Metric != string(risk.MetricAdjustedEquity) || account.RiskFactors[0].Value != "-5" {
		t.Fatalf("negative equity rating = %+v", account)
	}
	if _, ok := issueDetail(overview.Issues, "risk_unrated"); ok {
		t.Fatal("rated account stayed in the unrated disclosure")
	}
}

func onlyOverviewAccount(t *testing.T, overview Overview) *valuation.AccountValuation {
	t.Helper()
	for i := range overview.Platforms {
		for j := range overview.Platforms[i].Identities {
			accounts := overview.Platforms[i].Identities[j].Accounts
			if len(accounts) == 1 {
				return &accounts[0]
			}
		}
	}
	t.Fatalf("overview accounts = %+v", overview.Platforms)
	return nil
}

func issueDetail(issues []valuation.Issue, code string) (string, bool) {
	for _, issue := range issues {
		if issue.Code == code {
			return issue.Detail, true
		}
	}
	return "", false
}

// TestOverviewRatesCrossedDistanceAndLoanLTV covers the two metrics end to end:
// a position whose reported liquidation price is past Mark rates HIGH with a
// zero distance, and a loans account rates from its highest reported LTV.
func TestOverviewRatesCrossedDistanceAndLoanLTV(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	at := time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)

	user, err := auth.NewService(db, time.Hour, 24*time.Hour).CreateUser(ctx, "risk-crossed-"+uuid.NewString()[:8], "Correct=123456")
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
		AccountStructure:     adapter.StructureBinanceClassic,
		SelectedAccountTypes: []adapter.AccountType{"um_futures", adapter.TypeLoans},
	})
	if err != nil {
		t.Fatal(err)
	}
	var futuresID, loansID uuid.UUID
	for _, account := range item.Accounts {
		switch account.AccountType {
		case "um_futures":
			futuresID = account.ID
		case "loans":
			loansID = account.ID
		default:
		}
	}
	if futuresID == uuid.Nil || loansID == uuid.Nil {
		t.Fatalf("accounts = %+v", item.Accounts)
	}

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	usdtAsset := uuid.New()
	exec("INSERT INTO assets (id,portfolio_id,platform,symbol,canonical_asset_symbol,first_observed_at,last_observed_at,mapping_version) VALUES (?,?,'binance','USDT','USDT',?,?,1)", usdtAsset[:], p.ID[:], at, at)

	cycle := uuid.New()
	exec("INSERT INTO collection_cycles (portfolio_id,id,status,trigger_kind,available_at,created_at,collection_finished_at,finished_at) VALUES (?,?,'succeeded','schedule',?,?,?,?)", p.ID[:], cycle[:], at, at, at, at)
	futuresReport := uuid.New()
	exec("INSERT INTO account_reports (id,portfolio_id,cycle_id,account_id,status,collected_at,recorded_at,adjusted_equity_usd) VALUES (?,?,?,?,'succeeded',?,?,'1000')", futuresReport[:], p.ID[:], cycle[:], futuresID[:], at, at)
	exec("INSERT INTO balances (portfolio_id,report_id,asset_id,equity) VALUES (?,?,?,'1000')", p.ID[:], futuresReport[:], usdtAsset[:])
	loansReport := uuid.New()
	exec("INSERT INTO account_reports (id,portfolio_id,cycle_id,account_id,status,collected_at,recorded_at) VALUES (?,?,?,?,'succeeded',?,?)", loansReport[:], p.ID[:], cycle[:], loansID[:], at, at)
	exec("INSERT INTO balances (portfolio_id,report_id,asset_id,equity,liability) VALUES (?,?,?,'-700','700')", p.ID[:], loansReport[:], usdtAsset[:])

	contractID := uuid.New()
	exec(`INSERT INTO futures_contracts
		(portfolio_id,id,platform,symbol,terms_hash,kind,base_asset_symbol,quote_asset_symbol,settlement_asset_symbol,contract_size,first_observed_at,last_observed_at)
		VALUES (?,?,'binance','BTCUSDT',?,'linear_perpetual','BTC','USDT','USDT',1,?,?)`,
		p.ID[:], contractID[:], make([]byte, 32), at, at)
	// A long at Mark 100 with a reported liquidation price of 130 is already
	// past that price, so the rating must be HIGH with a zero distance.
	exec(`INSERT INTO futures_positions
		(portfolio_id,report_id,position_key,futures_contract_id,side,position_mode,source_quantity,source_quantity_unit,entry_price,mark_price,liquidation_price)
		VALUES (?,?,?,?,'long','one_way','1','base','100','100','130')`,
		p.ID[:], futuresReport[:], "BTCUSDT-long", contractID[:])
	exec(`INSERT INTO loan_positions (portfolio_id,report_id,position_key,ltv,assets_json)
		VALUES (?,?,?,0.75,?)`, p.ID[:], loansReport[:], "USDT/BTC",
		`{"loanAssets":[{"assetSymbol":"USDT","amount":"500"},{"assetSymbol":"BTC","amount":"0.003"}],"collateralAssets":[{"assetSymbol":"BTC","amount":"0.5"}]}`)

	if _, err := valuation.NewService(db).WritePoint(ctx, p.ID, cycle, at); err != nil {
		t.Fatal(err)
	}
	policy := risk.Policy{
		RealLeverage:           risk.Limits{Medium: big.NewRat(2, 1), High: big.NewRat(3, 1)},
		MaintenanceMarginRatio: risk.Limits{Medium: big.NewRat(1, 40), High: big.NewRat(1, 10)},
		LiquidationDistance:    risk.Limits{Medium: big.NewRat(1, 2), High: big.NewRat(1, 5)},
		LoanLTV:                risk.Limits{Medium: big.NewRat(7, 10), High: big.NewRat(4, 5)},
	}
	overview, err := NewService(db, valuation.NewService(db)).Overview(ctx, p, &policy)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("crossed distance", func(t *testing.T) {
		futures := overviewAccountByType(t, overview, "um_futures")
		if futures.RiskLevel != string(risk.High) || len(futures.RiskFactors) != 1 {
			t.Fatalf("futures rating = %+v", futures)
		}
		distance := futures.RiskFactors[0]
		if distance.Metric != string(risk.MetricLiquidationDistance) || distance.Value != "0" ||
			distance.Threshold != "0.2" || distance.Reference != "BTCUSDT" {
			t.Fatalf("distance factor = %+v", distance)
		}
	})

	t.Run("loan LTV", func(t *testing.T) {
		loans := overviewAccountByType(t, overview, "loans")
		if loans.RiskLevel != string(risk.Medium) || len(loans.RiskFactors) != 1 {
			t.Fatalf("loans rating = %+v", loans)
		}
		ltv := loans.RiskFactors[0]
		if ltv.Metric != string(risk.MetricLoanLTV) || ltv.Value != "0.75" ||
			ltv.Threshold != "0.7" || ltv.Reference != "USDT/BTC" {
			t.Fatalf("loan LTV factor = %+v", ltv)
		}
	})
}

func overviewAccountByType(t *testing.T, overview Overview, accountType string) *valuation.AccountValuation {
	t.Helper()
	for i := range overview.Platforms {
		for j := range overview.Platforms[i].Identities {
			accounts := overview.Platforms[i].Identities[j].Accounts
			for k := range accounts {
				if accounts[k].AccountType == accountType {
					return &accounts[k]
				}
			}
		}
	}
	t.Fatalf("account type %q not in overview %+v", accountType, overview.Platforms)
	return nil
}
