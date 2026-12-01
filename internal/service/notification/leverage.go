package notification

import (
	"math/big"
	"time"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/service/financial"
	"github.com/rbee3u/plutus/internal/service/valuation"
	"github.com/rbee3u/plutus/internal/shared/leverage"
)

// leverageAlert is one account above the threshold at a valuation point.
type leverageAlert struct {
	AccountName      string
	AccountType      string
	IdentityName     string
	Platform         string
	Leverage         *big.Rat
	AdjustedEquity   *big.Rat
	Notional         *big.Rat
	Stale            bool
	ReportObservedAt *time.Time
}

// evaluate applies the Overview condition to one account: a known source
// report, positive adjusted equity, every position notional known, and an
// unrounded ratio strictly above the configured threshold. A stale known value
// still qualifies.
func evaluate(account valuation.AccountValuation, positions []financial.PositionRow, threshold *big.Rat) (leverageAlert, bool) {
	if !leverage.Supports(account.Platform, account.AccountType) {
		return leverageAlert{}, false
	}
	if account.SourceReportID == nil {
		return leverageAlert{}, false
	}
	notionals := make([]*string, len(positions))
	for i := range positions {
		notionals[i] = positions[i].NotionalUSD
	}
	measure, ok := leverage.MeasureOf(account.AdjustedEquity, notionals)
	if !ok || !leverage.Exceeds(measure.Leverage, threshold) {
		return leverageAlert{}, false
	}
	return leverageAlert{
		AccountName:      account.AccountName,
		AccountType:      account.AccountType,
		IdentityName:     account.IdentityName,
		Platform:         adapter.PlatformName(adapter.Platform(account.Platform)),
		Leverage:         measure.Leverage,
		AdjustedEquity:   measure.AdjustedEquity,
		Notional:         measure.Notional,
		Stale:            account.Freshness == valuation.FreshnessStale,
		ReportObservedAt: account.ReportObservedAt,
	}, true
}
