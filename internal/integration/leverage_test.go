package integration

import (
	"math/big"
	"strconv"
	"testing"
	"time"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/service/financial"
	"github.com/rbee3u/plutus/internal/service/identity"
	"github.com/rbee3u/plutus/internal/service/valuation"
	"github.com/rbee3u/plutus/internal/shared/decimal"
	"github.com/rbee3u/plutus/internal/shared/risk"
)

// TestOverviewAndHistoryRateAccounts locks the one server-side decision: the
// Overview evaluates the saved policy, and a retained point detail carries the
// ratio for display without evaluating a current level.
func TestOverviewAndHistoryRateAccounts(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	item := h.createIdentity("main", adapter.PlatformBinance, adapter.StructureBinancePM, "portfolio_margin")
	anchor := time.Now().UTC().Unix()
	item = h.storeCredentials(item, "plutus-demo-v1:leverage-warning:"+strconv.FormatInt(anchor, 10))
	if _, outcome, err := h.identities.Enable(h.ctx, h.portfolioID, item.ID, item.Version, identity.ActionInput{ActorUserID: h.userID}); err != nil || !outcome.OK {
		t.Fatalf("enable: err=%v outcome=%+v", err, outcome)
	}
	_, cycleID := h.runCycle()
	pctx := financial.PortfolioContext{ID: h.portfolioID, Timezone: "UTC"}

	policy := policyWithLeverage(big.NewRat(2, 1), big.NewRat(3, 1))
	overview, err := h.services.Financial.Overview(h.ctx, pctx, &policy)
	if err != nil {
		t.Fatal(err)
	}
	account := onlyRatedAccount(t, overviewAccounts(overview))
	if account.RiskLevel != string(risk.High) {
		t.Fatalf("4x did not reach HIGH: %+v", account)
	}
	factor := leverageFactor(t, account.RiskFactors)
	if factor.Value == "" || factor.Threshold != "3" {
		t.Fatalf("real-leverage factor: %+v", factor)
	}

	// A threshold at the ratio now rates; the risk package owns the exact
	// equality boundary because a displayed ratio is rounded.
	ratio, ok := decimal.Parse(*account.RealLeverage)
	if !ok {
		t.Fatalf("parse ratio %q", *account.RealLeverage)
	}
	atThreshold := policyWithLeverage(ratio, new(big.Rat).Add(ratio, big.NewRat(1, 1)))
	overview, err = h.services.Financial.Overview(h.ctx, pctx, &atThreshold)
	if err != nil {
		t.Fatal(err)
	}
	thresholdAccount := onlyRatedAccount(t, overviewAccounts(overview))
	if thresholdAccount.RiskLevel != string(risk.Medium) || len(thresholdAccount.RiskFactors) != 1 {
		t.Fatalf("ratio exactly at the medium threshold did not rate: %+v", thresholdAccount)
	}

	above := policyWithLeverage(new(big.Rat).Add(ratio, big.NewRat(1, 100)), new(big.Rat).Add(ratio, big.NewRat(1, 1)))
	overview, err = h.services.Financial.Overview(h.ctx, pctx, &above)
	if err != nil {
		t.Fatal(err)
	}
	aboveAccount := onlyRatedAccount(t, overviewAccounts(overview))
	if aboveAccount.RiskLevel != string(risk.Normal) || len(aboveAccount.RiskFactors) != 0 {
		t.Fatalf("ratio below the medium threshold rated: %+v", aboveAccount)
	}

	history, err := h.services.Financial.DetailForHistory(h.ctx, pctx, cycleID)
	if err != nil {
		t.Fatal(err)
	}
	historyAccount := onlyRatedAccount(t, history.Accounts)
	if historyAccount.RealLeverage == nil || *historyAccount.RealLeverage != *account.RealLeverage {
		t.Fatalf("history ratio: %v", historyAccount.RealLeverage)
	}
	if historyAccount.RiskLevel != "" || len(historyAccount.RiskFactors) != 0 {
		t.Fatalf("history rated the point: %+v", historyAccount)
	}
}

// policyWithLeverage neutralizes the other metrics so a case isolates the
// leverage metric: MMR and LTV sit above any reported value, and distance sits
// below any gap between Mark and a liquidation price.
func policyWithLeverage(medium, high *big.Rat) risk.Policy {
	return risk.Policy{
		RealLeverage:           risk.Limits{Medium: medium, High: high},
		MaintenanceMarginRatio: risk.Limits{Medium: big.NewRat(10, 1), High: big.NewRat(100, 1)},
		LiquidationDistance:    risk.Limits{Medium: big.NewRat(2, 10000), High: big.NewRat(1, 10000)},
		LoanLTV:                risk.Limits{Medium: big.NewRat(10, 1), High: big.NewRat(100, 1)},
	}
}

func overviewAccounts(overview financial.Overview) []valuation.AccountValuation {
	out := make([]valuation.AccountValuation, 0)
	for i := range overview.Platforms {
		for j := range overview.Platforms[i].Identities {
			out = append(out, overview.Platforms[i].Identities[j].Accounts...)
		}
	}
	return out
}

func onlyRatedAccount(t *testing.T, accounts []valuation.AccountValuation) *valuation.AccountValuation {
	t.Helper()
	for i := range accounts {
		if accounts[i].RealLeverage != nil {
			return &accounts[i]
		}
	}
	t.Fatal("no account exposed real leverage")
	return nil
}

func leverageFactor(t *testing.T, factors []valuation.RiskFactor) valuation.RiskFactor {
	t.Helper()
	for _, factor := range factors {
		if factor.Metric == string(risk.MetricRealLeverage) {
			return factor
		}
	}
	t.Fatalf("no real-leverage factor in %+v", factors)
	return valuation.RiskFactor{}
}
