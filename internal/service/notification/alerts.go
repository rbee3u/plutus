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

// assess applies the owner's policy to one account's retained facts. A failed
// position or loan read leaves that metric unknown rather than making the whole
// account unrated.
func assess(account valuation.AccountValuation, facts risk.Facts, policy risk.Policy) riskAlert {
	assessment := risk.Evaluate(facts, policy)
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

// positionFacts keeps the notionals and the price pairs a rating reads from one
// successful position read. A failed read leaves every position metric
// unknown.
func positionFacts(positions []financial.PositionRow, known bool) risk.Facts {
	facts := risk.Facts{NotionalsKnown: known}
	if !known {
		return facts
	}
	facts.Notionals = make([]*string, len(positions))
	facts.Positions = make([]risk.PositionPrices, 0, len(positions))
	for i := range positions {
		position := &positions[i]
		facts.Notionals[i] = position.NotionalUSD
		if position.MarkPrice != nil && position.LiquidationPrice != nil {
			facts.Positions = append(facts.Positions, risk.PositionPrices{
				Side:             position.Side,
				MarkPrice:        position.MarkPrice,
				LiquidationPrice: position.LiquidationPrice,
				Reference:        position.FuturesSymbol,
			})
		}
	}
	return facts
}

// loanFacts keeps the reported LTVs a rating reads from one successful loan
// read. A missing LTV stays in the list as unknown; a failed read leaves the
// metric unknown.
func loanFacts(positions []financial.LoanPositionRow, known bool) risk.Facts {
	facts := risk.Facts{LoansKnown: known}
	if !known {
		return facts
	}
	facts.LoanLTVs = make([]risk.LoanLTV, len(positions))
	for i := range positions {
		facts.LoanLTVs[i] = risk.LoanLTV{Value: positions[i].LTV, Reference: positions[i].Reference()}
	}
	return facts
}
