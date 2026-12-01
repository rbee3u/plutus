package financial

import (
	"context"
	"math/big"

	"github.com/rbee3u/plutus/internal/infra/mysql"
	"github.com/rbee3u/plutus/internal/infra/mysql/sqlcgen"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/service/valuation"
	"github.com/rbee3u/plutus/internal/shared/decimal"
	"github.com/rbee3u/plutus/internal/shared/leverage"
)

// Overview reads the latest point and ownership tree from one snapshot.
func (s *Service) Overview(ctx context.Context, p PortfolioContext, threshold *big.Rat) (Overview, error) {
	return mysql.WithReadContext(ctx, s.db, func(ctx context.Context) (Overview, error) {
		c, point, accounts, err := s.latestContext(ctx, p)
		if err != nil {
			return Overview{}, err
		}
		out := Overview{Context: c, Point: point, LeverageThreshold: decimal.FormatPtr(threshold), Platforms: []TreePlatform{}, Issues: []valuation.Issue{}}
		if point == nil {
			out.Issues = append(out.Issues, valuation.Issue{Code: "no_point", Detail: "No collection cycle has produced a valuation point yet."})
		} else {
			out.Issues = point.Issues
		}
		collectedIdentities := make(map[uuid.UUID]bool)
		collectedPlatforms := make(map[string]bool)
		for _, account := range accounts {
			collectedIdentities[account.IdentityID] = true
			collectedPlatforms[account.Platform] = true
		}
		accounts, err = s.withManualAccounts(ctx, p, accounts)
		if err != nil {
			return Overview{}, err
		}
		out.Issues = append(out.Issues, s.applyRealLeverage(ctx, p, point, accounts, threshold)...)
		current, err := s.currentManualBalances(ctx, p)
		if err != nil {
			return Overview{}, err
		}
		empty, err := s.emptyReports(ctx, p, accounts, current)
		if err != nil {
			return Overview{}, err
		}
		platformIndex := map[string]int{}
		for i := range accounts {
			a := &accounts[i]
			pi, ok := platformIndex[a.Platform]
			if !ok {
				pi = len(out.Platforms)
				platformIndex[a.Platform] = pi
				out.Platforms = append(out.Platforms, TreePlatform{Platform: a.Platform, Label: adapter.PlatformName(adapter.Platform(a.Platform)), Completeness: valuation.CompletenessComplete})
			}
			platform := &out.Platforms[pi]
			var identity *TreeIdentity
			for j := range platform.Identities {
				if platform.Identities[j].ID == a.IdentityID {
					identity = &platform.Identities[j]
					break
				}
			}
			if identity == nil {
				platform.Identities = append(platform.Identities, TreeIdentity{ID: a.IdentityID, DisplayName: a.IdentityName, Status: a.IdentityStatus, ConnectionStatus: a.ConnectionStatus, Completeness: valuation.CompletenessComplete})
				identity = &platform.Identities[len(platform.Identities)-1]
			}
			hidden := (a.ReportID == uuid.Nil || empty[a.ReportID]) && len(current[a.AccountID]) == 0
			if !hidden {
				identity.Accounts = append(identity.Accounts, *a)
			}
		}
		for pi := range out.Platforms {
			platform := &out.Platforms[pi]
			platformSum := decimal.Zero()
			for ii := range platform.Identities {
				identity := &platform.Identities[ii]
				sum := decimal.Zero()
				for k := range identity.Accounts {
					a := &identity.Accounts[k]
					if a.ReportID == uuid.Nil {
						continue
					}
					if a.ValueUSD != nil {
						if value, ok := decimal.Parse(*a.ValueUSD); ok {
							sum = decimal.Add(sum, value)
						}
					}
					if a.Completeness() == valuation.CompletenessIncomplete {
						identity.Completeness = valuation.CompletenessIncomplete
						platform.Completeness = valuation.CompletenessIncomplete
					}
				}
				if collectedIdentities[identity.ID] {
					identity.ValueUSD = decimal.FormatPtr(sum)
				} else {
					identity.Completeness = valuation.CompletenessIncomplete
				}
				platformSum = decimal.Add(platformSum, sum)
			}
			if collectedPlatforms[platform.Platform] {
				platform.ValueUSD = decimal.FormatPtr(platformSum)
			} else {
				platform.Completeness = valuation.CompletenessIncomplete
			}
		}
		return out, nil
	})
}

// applyRealLeverage fills the derived leverage fields for supported accounts
// from the point's stored positions. One cycle-scoped read covers every
// account; a failure leaves the fields unknown and reports one issue rather
// than failing the read, because the warning is advisory.
func (s *Service) applyRealLeverage(ctx context.Context, p PortfolioContext, point *valuation.Point, accounts []valuation.AccountValuation, threshold *big.Rat) []valuation.Issue {
	if point == nil {
		return nil
	}
	supported := make(map[uuid.UUID]*valuation.AccountValuation)
	for i := range accounts {
		a := &accounts[i]
		if a.SourceReportID != nil && leverage.Supports(a.Platform, a.AccountType) {
			supported[a.AccountID] = a
		}
	}
	if len(supported) == 0 {
		return nil
	}
	unavailable := valuation.Issue{Code: "leverage_unavailable", Detail: "Real leverage could not be checked for every account at this valuation point."}
	positions, err := mysql.Queries(ctx, s.db).ListPositionsByCycle(ctx, sqlcgen.ListPositionsByCycleParams{PortfolioID: p.ID[:], CycleID: point.CycleID[:]})
	if err != nil {
		return []valuation.Issue{unavailable}
	}
	notionals := make(map[uuid.UUID][]*string, len(supported))
	for i := range positions {
		r := &positions[i]
		accountID, err := uuid.FromBytes(r.AccountID)
		if err != nil {
			return []valuation.Issue{unavailable}
		}
		a, ok := supported[accountID]
		if !ok {
			continue
		}
		row, err := positionRow(a, reportPositionRow(r))
		if err != nil {
			return []valuation.Issue{unavailable}
		}
		notionals[accountID] = append(notionals[accountID], row.NotionalUSD)
	}
	for accountID, a := range supported {
		measure, ok := leverage.MeasureOf(a.AdjustedEquity, notionals[accountID])
		if !ok {
			continue
		}
		a.RealLeverage = decimal.FormatPtr(measure.Leverage)
		a.HighLeverage = leverage.Exceeds(measure.Leverage, threshold)
	}
	return nil
}
