package notification

import (
	"time"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/service/financial"
	"github.com/rbee3u/plutus/internal/service/valuation"
	"github.com/rbee3u/plutus/internal/shared/risk"
)

// riskAlert is one account at MEDIUM or HIGH at a valuation point.
type riskAlert struct {
	Level            risk.Level
	AccountName      string
	IdentityName     string
	Platform         string
	Factors          []risk.Factor
	AdjustedEquity   *string
	Stale            bool
	ReportObservedAt *time.Time
}

// assess applies the owner's policy to one account. A failed position read
// leaves real leverage unknown rather than making the whole account unrated.
func assess(account valuation.AccountValuation, positions []financial.PositionRow, positionsKnown bool, policy risk.Policy) riskAlert {
	notionals := make([]*string, len(positions))
	for i := range positions {
		notionals[i] = positions[i].NotionalUSD
	}
	assessment := risk.Evaluate(risk.Facts{
		AdjustedEquity:         account.AdjustedEquity,
		NotionalsKnown:         positionsKnown,
		Notionals:              notionals,
		MaintenanceMarginRatio: account.MaintenanceMarginRatio,
	}, policy)
	return riskAlert{
		Level:            assessment.Level,
		AccountName:      account.AccountName,
		IdentityName:     account.IdentityName,
		Platform:         adapter.PlatformName(adapter.Platform(account.Platform)),
		Factors:          assessment.Factors,
		AdjustedEquity:   account.AdjustedEquity,
		Stale:            account.Freshness == valuation.FreshnessStale,
		ReportObservedAt: account.ReportObservedAt,
	}
}
