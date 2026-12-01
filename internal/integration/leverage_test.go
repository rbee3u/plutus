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
)

// TestOverviewAndHistoryExposeLeverage locks the one server-side decision: the
// Overview evaluates the configured threshold, and a retained point detail
// carries the same ratio for display without evaluating a current warning.
func TestOverviewAndHistoryExposeLeverage(t *testing.T) {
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

	overview, err := h.services.Financial.Overview(h.ctx, pctx, big.NewRat(3, 1))
	if err != nil {
		t.Fatal(err)
	}
	ratio, high := onlyLeverage(t, overviewAccounts(overview))
	if !high {
		t.Fatalf("4x did not exceed 3: %s", ratio)
	}
	if overview.LeverageThreshold == nil || *overview.LeverageThreshold != "3" {
		t.Fatalf("overview threshold: %v", overview.LeverageThreshold)
	}

	atThreshold, ok := decimal.Parse(ratio)
	if !ok {
		t.Fatalf("parse ratio %q", ratio)
	}
	strict, err := h.services.Financial.Overview(h.ctx, pctx, atThreshold)
	if err != nil {
		t.Fatal(err)
	}
	if strictRatio, strictHigh := onlyLeverage(t, overviewAccounts(strict)); strictHigh || strictRatio != ratio {
		t.Fatalf("ratio exactly at the threshold warned: %s %v", strictRatio, strictHigh)
	}

	history, err := h.services.Financial.DetailForHistory(h.ctx, pctx, cycleID)
	if err != nil {
		t.Fatal(err)
	}
	historyRatio, historyHigh := onlyLeverage(t, history.Accounts)
	if historyHigh || historyRatio != ratio {
		t.Fatalf("history ratio: %s high=%v, want %s high=false", historyRatio, historyHigh, ratio)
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

func onlyLeverage(t *testing.T, accounts []valuation.AccountValuation) (string, bool) {
	t.Helper()
	for i := range accounts {
		if accounts[i].RealLeverage != nil {
			return *accounts[i].RealLeverage, accounts[i].HighLeverage
		}
	}
	t.Fatal("no account exposed real leverage")
	return "", false
}
