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
