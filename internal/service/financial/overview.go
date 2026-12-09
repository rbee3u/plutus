package financial

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/infra/mysql"
	"github.com/rbee3u/plutus/internal/infra/mysql/sqlcgen"
	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/service/valuation"
	"github.com/rbee3u/plutus/internal/shared/decimal"
	"github.com/rbee3u/plutus/internal/shared/risk"
)

// Overview reads the latest point and ownership tree from one snapshot.
func (s *Service) Overview(ctx context.Context, p PortfolioContext, policy *risk.Policy) (Overview, error) {
	return mysql.WithReadContext(ctx, s.db, func(ctx context.Context) (Overview, error) {
		c, point, accounts, err := s.latestContext(ctx, p)
		if err != nil {
			return Overview{}, err
		}
		out := Overview{Context: c, Point: point, Platforms: []TreePlatform{}, Issues: []valuation.Issue{}}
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
		out.Issues = append(out.Issues, s.applyRisk(ctx, p, point, accounts, policy)...)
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

// applyRisk fills derived real leverage for position-rated accounts and, when a
// policy is supplied, each account's risk level and factors. One cycle-scoped
// position read and one cycle-scoped loan read cover every account; a failure
// leaves that metric unknown and reports one issue rather than failing the
// read, because the warning is advisory. MMR and the negative-equity rule do
// not need positions.
func (s *Service) applyRisk(ctx context.Context, p PortfolioContext, point *valuation.Point, accounts []valuation.AccountValuation, policy *risk.Policy) []valuation.Issue {
	if point == nil {
		return nil
	}
	positionAccounts := make(map[uuid.UUID]*valuation.AccountValuation)
	loanAccounts := make(map[uuid.UUID]*valuation.AccountValuation)
	for i := range accounts {
		a := &accounts[i]
		if a.SourceReportID == nil {
			continue
		}
		if risk.SupportsPositions(a.Platform, a.AccountStructure, a.AccountType) {
			positionAccounts[a.AccountID] = a
		} else if policy != nil && risk.SupportsLoans(a.Platform, a.AccountStructure, a.AccountType) {
			// The map is populated only with a policy, so the rating loop can
			// read it without repeating the nil check.
			loanAccounts[a.AccountID] = a
		}
	}
	if len(positionAccounts) == 0 && len(loanAccounts) == 0 {
		return nil
	}
	issues := make([]valuation.Issue, 0, 3)
	notionals := make(map[uuid.UUID][]*string, len(positionAccounts))
	prices := make(map[uuid.UUID][]risk.PositionPrices, len(positionAccounts))
	positionsKnown := true
	if len(positionAccounts) > 0 {
		positions, err := mysql.Queries(ctx, s.db).ListPositionsByCycle(ctx, sqlcgen.ListPositionsByCycleParams{PortfolioID: p.ID[:], CycleID: point.CycleID[:]})
		if err != nil {
			positionsKnown = false
		} else {
			for i := range positions {
				r := &positions[i]
				accountID, err := uuid.FromBytes(r.AccountID)
				if err != nil {
					positionsKnown = false
					break
				}
				a, ok := positionAccounts[accountID]
				if !ok {
					continue
				}
				row, err := positionRow(a, reportPositionRow(r))
				if err != nil {
					positionsKnown = false
					break
				}
				notionals[accountID] = append(notionals[accountID], row.NotionalUSD)
				if row.MarkPrice != nil && row.LiquidationPrice != nil {
					prices[accountID] = append(prices[accountID], risk.PositionPrices{
						Side: row.Side, MarkPrice: row.MarkPrice, LiquidationPrice: row.LiquidationPrice, Reference: row.FuturesSymbol,
					})
				}
			}
		}
		if !positionsKnown {
			issues = append(issues, valuation.Issue{Code: "risk_unavailable", Detail: "Real leverage and liquidation distance could not be checked for every account at this valuation point."})
		}
	}

	loansKnown := true
	loanLTVs := make(map[uuid.UUID][]risk.LoanLTV, len(loanAccounts))
	if len(loanAccounts) > 0 {
		rows, err := mysql.Queries(ctx, s.db).ListLoanPositionsByCycle(ctx, sqlcgen.ListLoanPositionsByCycleParams{PortfolioID: p.ID[:], CycleID: point.CycleID[:]})
		if err != nil {
			loansKnown = false
		} else {
			for i := range rows {
				r := &rows[i]
				accountID, err := uuid.FromBytes(r.AccountID)
				if err != nil {
					loansKnown = false
					break
				}
				if _, ok := loanAccounts[accountID]; !ok {
					continue
				}
				loanLTVs[accountID] = append(loanLTVs[accountID], risk.LoanLTV{
					Value: nullDecimal(r.LoanPosition.Ltv), Reference: loanReference(&r.LoanPosition),
				})
			}
		}
		if !loansKnown {
			issues = append(issues, valuation.Issue{Code: "risk_unavailable", Detail: "Loan LTV could not be checked for every account at this valuation point."})
		}
	}

	unrated := make([]unratedAccount, 0)
	for accountID, a := range positionAccounts {
		if positionsKnown {
			if measure, ok := risk.MeasureOf(a.AdjustedEquity, notionals[accountID]); ok {
				a.RealLeverage = decimal.FormatTruncatedPtr(measure.Leverage)
			}
		}
		if policy == nil {
			continue
		}
		facts := risk.Facts{
			AdjustedEquity:         a.AdjustedEquity,
			NotionalsKnown:         positionsKnown,
			Notionals:              notionals[accountID],
			MaintenanceMarginRatio: a.MaintenanceMarginRatio,
		}
		if positionsKnown {
			facts.Positions = prices[accountID]
		}
		assessment := risk.Evaluate(facts, *policy)
		a.RiskLevel = string(assessment.Level)
		a.RiskFactors = toValuationRiskFactors(assessment.Factors)
		if assessment.Level == "" {
			unrated = append(unrated, unratedEntry(a, positionsKnown))
		}
	}
	for accountID, a := range loanAccounts {
		assessment := risk.Evaluate(risk.Facts{LoansKnown: loansKnown, LoanLTVs: loanLTVs[accountID]}, *policy)
		a.RiskLevel = string(assessment.Level)
		a.RiskFactors = toValuationRiskFactors(assessment.Factors)
		if assessment.Level == "" {
			unrated = append(unrated, unratedLoanEntry(a, loansKnown))
		}
	}
	if len(unrated) > 0 {
		issues = append(issues, riskUnratedIssue(unrated))
	}
	return issues
}

// unratedAccount names one account that has a report but no known metric.
type unratedAccount struct {
	path   string
	reason string
}

func unratedEntry(account *valuation.AccountValuation, positionsKnown bool) unratedAccount {
	reason := "real leverage, maintenance margin ratio, and liquidation distance are unavailable"
	switch {
	case account.AdjustedEquity == nil:
		reason = "adjusted equity is unavailable"
	case !positionsKnown:
		reason = "position notionals and liquidation prices are unavailable"
	}
	return unratedAccount{path: accountPath(account), reason: reason}
}

// unratedLoanEntry names a loans account whose LTV could not rate it.
func unratedLoanEntry(account *valuation.AccountValuation, loansKnown bool) unratedAccount {
	reason := "loan LTV is unavailable"
	if !loansKnown {
		reason = "loan positions are unavailable"
	}
	return unratedAccount{path: accountPath(account), reason: reason}
}

func accountPath(account *valuation.AccountValuation) string {
	path := adapter.PlatformName(adapter.Platform(account.Platform))
	if account.IdentityName != "" {
		path += " / " + account.IdentityName
	}
	return path + " / " + account.AccountName
}

// riskUnratedIssue is one disclosure naming up to three unrated accounts.
func riskUnratedIssue(entries []unratedAccount) valuation.Issue {
	sort.Slice(entries, func(i, j int) bool { return entries[i].path < entries[j].path })
	names := make([]string, 0, 3)
	for i := range entries {
		if i == 3 {
			break
		}
		names = append(names, entries[i].path+" ("+entries[i].reason+")")
	}
	noun := "accounts"
	if len(entries) == 1 {
		noun = "account"
	}
	detail := fmt.Sprintf("Risk could not be rated for %d %s: %s", len(entries), noun, strings.Join(names, ", "))
	if len(entries) > 3 {
		detail += fmt.Sprintf(" and %d more", len(entries)-3)
	}
	return valuation.Issue{Code: "risk_unrated", Detail: detail + "."}
}

func toValuationRiskFactors(factors []risk.Factor) []valuation.RiskFactor {
	out := make([]valuation.RiskFactor, len(factors))
	for i := range factors {
		out[i] = valuation.RiskFactor{
			Metric:    string(factors[i].Metric),
			Value:     factors[i].Value,
			Level:     string(factors[i].Level),
			Threshold: factors[i].Threshold,
			Reference: factors[i].Reference,
		}
	}
	return out
}
