package financial

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/infra/mysql"
	"github.com/rbee3u/plutus/internal/infra/mysql/sqlcgen"
	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/service/valuation"
)

// LoanPositionRow is one platform-reported collateralized loan. Its assets are
// descriptive; the account's balances carry the value. LTV and thresholds are
// passed through exactly as reported.
type LoanPositionRow struct {
	AccountID        uuid.UUID
	AccountName      string
	AccountType      string
	IdentityID       uuid.UUID
	IdentityName     string
	Platform         string
	PositionKey      string
	LoanAssets       []adapter.LoanAsset
	CollateralAssets []adapter.LoanAsset
	LTV              *string
	MarginCallLTV    *string
	LiquidationLTV   *string
	Freshness        string
	ReportObservedAt *time.Time
	Issues           []valuation.Issue
}

// LoanPositionList is a filtered page of loan positions. It deliberately has no
// USD total, so it is not FlatList: platform collateral bases are not comparable
// and Binance reports no loan USD value. TotalCompleteness and TotalFreshness
// qualify the filtered position count, and Platforms lists the platforms of the
// matching rows in account order.
type LoanPositionList struct {
	Context               Context
	Items                 []LoanPositionRow
	Offset                int
	Limit                 int
	Total                 int
	ValuationCompleteness string
	TotalCompleteness     string
	TotalFreshness        string
	Platforms             []string
	Coverage              ReportCoverage
	Issues                []valuation.Issue
}

func loanPositionRow(account *valuation.AccountValuation, p *sqlcgen.LoanPosition) (LoanPositionRow, error) {
	var assets adapter.LoanPositionAssets
	if err := json.Unmarshal(p.AssetsJson, &assets); err != nil {
		return LoanPositionRow{}, err
	}
	row := LoanPositionRow{
		AccountID: account.AccountID, AccountName: account.AccountName, AccountType: account.AccountType,
		IdentityID: account.IdentityID, IdentityName: account.IdentityName, Platform: account.Platform,
		PositionKey: p.PositionKey, LoanAssets: assets.LoanAssets, CollateralAssets: assets.CollateralAssets,
		LTV: nullDecimal(p.Ltv), MarginCallLTV: nullDecimal(p.MarginCallLtv), LiquidationLTV: nullDecimal(p.LiquidationLtv),
		Freshness: account.Freshness, ReportObservedAt: account.ReportObservedAt,
	}
	if row.LTV == nil {
		symbol := ""
		if len(row.LoanAssets) > 0 {
			symbol = row.LoanAssets[0].AssetSymbol
		}
		row.Issues = append(row.Issues, valuation.Issue{Code: "loan_ltv_missing", AccountID: &row.AccountID, AccountName: row.AccountName, Symbol: symbol, Detail: "The platform did not report an LTV for this loan position."})
	}
	if account.Freshness == valuation.FreshnessStale {
		row.Issues = append(row.Issues, staleAccountIssue(account))
	}
	return row, nil
}

// AccountLoanPositions uses the same source report as AccountBalances, including
// stale reads. It is the account-detail read.
func (s *Service) AccountLoanPositions(ctx context.Context, p PortfolioContext, accountID uuid.UUID) (AccountView, error) {
	return s.AccountLoanPositionsAt(ctx, p, accountID, nil)
}

func (s *Service) AccountLoanPositionsAt(ctx context.Context, p PortfolioContext, accountID uuid.UUID, cycleID *uuid.UUID) (AccountView, error) {
	return mysql.WithReadContext(ctx, s.db, func(ctx context.Context) (AccountView, error) {
		view, source, err := s.accountView(ctx, p, accountID, cycleID)
		if err != nil {
			return AccountView{}, err
		}
		return s.readAccountLoans(ctx, p, view, source)
	})
}

func (s *Service) readAccountLoans(ctx context.Context, p PortfolioContext, view AccountView, source *uuid.UUID) (AccountView, error) {
	view.LoanPositions = []LoanPositionRow{}
	if source == nil {
		return view, nil
	}
	rows, err := mysql.Queries(ctx, s.db).ListLoanPositionsByReport(ctx, sqlcgen.ListLoanPositionsByReportParams{PortfolioID: p.ID[:], ReportID: source[:]})
	if err != nil {
		return AccountView{}, err
	}
	for i := range rows {
		row, err := loanPositionRow(&view.Account, &rows[i])
		if err != nil {
			return AccountView{}, err
		}
		view.LoanPositions = append(view.LoanPositions, row)
		view.Issues = append(view.Issues, row.Issues...)
	}
	return view, nil
}

// FlatLoanPositions lists only positions in selected loans accounts at the
// latest or requested point.
func (s *Service) FlatLoanPositions(ctx context.Context, p PortfolioContext, f *ListFilter) (LoanPositionList, error) {
	return mysql.WithReadContext(ctx, s.db, func(ctx context.Context) (LoanPositionList, error) {
		limit, offset, err := normalizePage(f.Limit, f.Offset)
		if err != nil {
			return LoanPositionList{}, err
		}
		c, point, accounts, err := s.contextAt(ctx, p, f.CycleID)
		if err != nil {
			return LoanPositionList{}, err
		}
		out := LoanPositionList{
			Context: c, Items: []LoanPositionRow{}, Offset: offset, Limit: limit,
			Coverage: reportCoverage(accounts, f, "loans", point != nil),
			Issues:   []valuation.Issue{}, Platforms: []string{},
		}
		out.ValuationCompleteness = valuation.CompletenessIncomplete
		if point == nil {
			out.Issues = append(out.Issues, valuation.Issue{Code: "no_point", Detail: "No collection cycle has produced a valuation point yet."})
			out.TotalCompleteness = valuation.CompletenessIncomplete
			out.TotalFreshness = valuation.FreshnessFresh
			return out, nil
		}
		out.ValuationCompleteness = point.Completeness()
		out.Issues = append(out.Issues, point.Issues...)
		byAccount := indexAccounts(accounts)
		for i := range accounts {
			account := &accounts[i]
			if !matchesHoldingAccount(f, account, "loans") {
				continue
			}
			if account.SourceReportID == nil {
				out.Issues = append(out.Issues, valuation.Issue{Code: "missing", AccountID: &account.AccountID, AccountName: account.AccountName, Detail: "No compatible successful account report supplies loan positions."})
			}
		}
		rows, err := mysql.Queries(ctx, s.db).ListLoanPositionsByCycle(ctx, sqlcgen.ListLoanPositionsByCycleParams{PortfolioID: p.ID[:], CycleID: point.CycleID[:]})
		if err != nil {
			return LoanPositionList{}, err
		}
		var all []LoanPositionRow
		complete := out.Coverage.Complete
		freshness := valuation.FreshnessFresh
		for i := range rows {
			r := &rows[i]
			id, err := uuid.FromBytes(r.AccountID)
			if err != nil {
				return LoanPositionList{}, err
			}
			account := byAccount[id]
			if account == nil || !matchesHoldingAccount(f, account, "loans") {
				continue
			}
			row, err := loanPositionRow(account, &r.LoanPosition)
			if err != nil {
				return LoanPositionList{}, err
			}
			symbols := make([]string, 0, len(row.LoanAssets)+len(row.CollateralAssets))
			for _, asset := range row.LoanAssets {
				symbols = append(symbols, asset.AssetSymbol)
			}
			for _, asset := range row.CollateralAssets {
				symbols = append(symbols, asset.AssetSymbol)
			}
			if !matchesSymbol(f.Symbol, symbols...) {
				continue
			}
			all = append(all, row)
			if row.LTV == nil {
				complete = false
			}
			if row.Freshness == valuation.FreshnessStale {
				freshness = valuation.FreshnessStale
			}
			out.Issues = append(out.Issues, row.Issues...)
		}
		sortLoanPositions(all, accountRanks(accounts))
		seenPlatforms := map[string]bool{}
		for i := range all {
			if !seenPlatforms[all[i].Platform] {
				seenPlatforms[all[i].Platform] = true
				out.Platforms = append(out.Platforms, all[i].Platform)
			}
		}
		out.Total = len(all)
		if offset < len(all) {
			out.Items = all[offset:min(offset+limit, len(all))]
		}
		out.TotalCompleteness = valuation.CompletenessComplete
		if !complete {
			out.TotalCompleteness = valuation.CompletenessIncomplete
		}
		out.TotalFreshness = freshness
		return out, nil
	})
}

// Reference names the loan position by its borrowed assets, falling back to
// the platform position key. It is display-only and never changes a reported
// value or a rating.
func (r LoanPositionRow) Reference() string {
	return loanAssetReference(r.LoanAssets, r.PositionKey)
}

// loanReference reads a stored loan position's assets for Reference.
func loanReference(position *sqlcgen.LoanPosition) string {
	var assets adapter.LoanPositionAssets
	if err := json.Unmarshal(position.AssetsJson, &assets); err != nil {
		return position.PositionKey
	}
	return loanAssetReference(assets.LoanAssets, position.PositionKey)
}

func loanAssetReference(assets []adapter.LoanAsset, positionKey string) string {
	symbols := make([]string, 0, len(assets))
	for _, asset := range assets {
		if asset.AssetSymbol != "" {
			symbols = append(symbols, asset.AssetSymbol)
		}
	}
	if len(symbols) == 0 {
		return positionKey
	}
	return strings.Join(symbols, "/")
}

func sortLoanPositions(rows []LoanPositionRow, ranks map[uuid.UUID]int) {
	// Account order first, then the platform position key.
	slices.SortFunc(rows, func(a, b LoanPositionRow) int {
		if ranks[a.AccountID] != ranks[b.AccountID] {
			if ranks[a.AccountID] < ranks[b.AccountID] {
				return -1
			}
			return 1
		}
		return strings.Compare(a.PositionKey, b.PositionKey)
	})
}
