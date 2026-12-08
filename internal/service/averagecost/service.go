// Package averagecost stores owner-entered average costs for portfolio assets.
// A cost is user input that only derives a holding PnL estimate; it never
// changes valuation, exposure quantities, or account totals.
package averagecost

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/infra/mysql"
	"github.com/rbee3u/plutus/internal/infra/mysql/sqlcgen"
	"github.com/rbee3u/plutus/internal/service/catalog"
	"github.com/rbee3u/plutus/internal/shared/apperr"
	"github.com/rbee3u/plutus/internal/shared/decimal"
)

var (
	// ErrInvalid is returned when the symbol or the value is malformed.
	ErrInvalid = apperr.Invalid("Enter a positive average cost in USD.")
	// ErrAssetNotFound is returned when no catalog asset in the portfolio has the symbol.
	ErrAssetNotFound = apperr.NotFound("The portfolio has no asset with that canonical symbol.")
)

// Service writes owner average costs.
type Service struct {
	db  *sql.DB
	now func() time.Time
}

// NewService constructs a writer over the shared database.
func NewService(db *sql.DB) *Service {
	return &Service{db: db, now: time.Now}
}

// List returns one portfolio's stored average costs by canonical symbol. It is
// called inside the exposure read transaction, so it shares that snapshot.
func List(ctx context.Context, db *sql.DB, portfolioID uuid.UUID) (map[string]*big.Rat, error) {
	rows, err := mysql.Queries(ctx, db).ListExposureAverageCosts(ctx, portfolioID[:])
	if err != nil {
		return nil, err
	}
	costs := make(map[string]*big.Rat, len(rows))
	for _, row := range rows {
		cost, ok := decimal.Parse(row.AverageCostUsd)
		if !ok {
			return nil, fmt.Errorf("average cost for %s is not a decimal", row.CanonicalAssetSymbol)
		}
		costs[row.CanonicalAssetSymbol] = cost
	}
	return costs, nil
}

// Put stores one average cost, or clears it when the value is null, empty, or
// zero. It returns the normalized symbol and the stored value; nil means the
// asset now has no average cost.
func (s *Service) Put(ctx context.Context, portfolioID uuid.UUID, symbol string, value *string) (string, *string, error) {
	normalized, err := catalog.NormalizeSymbol(symbol)
	if err != nil {
		return "", nil, ErrInvalid
	}
	stored, err := parseCost(value)
	if err != nil {
		return "", nil, err
	}
	now := s.now().UTC()
	err = mysql.ExecTx(ctx, s.db, func(q *sqlcgen.Queries) error {
		if _, err := q.GetPortfolioCanonicalAsset(ctx, sqlcgen.GetPortfolioCanonicalAssetParams{
			PortfolioID:          portfolioID[:],
			CanonicalAssetSymbol: normalized,
		}); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrAssetNotFound
			}
			return err
		}
		if stored == nil {
			_, err := q.DeleteExposureAverageCost(ctx, sqlcgen.DeleteExposureAverageCostParams{
				PortfolioID:          portfolioID[:],
				CanonicalAssetSymbol: normalized,
			})
			return err
		}
		return q.UpsertExposureAverageCost(ctx, sqlcgen.UpsertExposureAverageCostParams{
			PortfolioID:          portfolioID[:],
			CanonicalAssetSymbol: normalized,
			AverageCostUsd:       decimal.Compact(decimal.Format(stored)),
			CreatedAt:            now,
			UpdatedAt:            now,
		})
	})
	if err != nil {
		return "", nil, err
	}
	if stored == nil {
		return normalized, nil, nil
	}
	text := decimal.Compact(decimal.Format(stored))
	return normalized, &text, nil
}

// parseCost turns the request value into a positive rational. Nil, empty, and
// zero all mean "no average cost".
func parseCost(value *string) (*big.Rat, error) {
	if value == nil {
		return nil, nil
	}
	raw := strings.TrimSpace(*value)
	if raw == "" {
		return nil, nil
	}
	if !decimal.Valid(raw) {
		return nil, ErrInvalid
	}
	cost, ok := decimal.Parse(raw)
	if !ok || cost.Sign() < 0 {
		return nil, ErrInvalid
	}
	if cost.Sign() == 0 {
		return nil, nil
	}
	return cost, nil
}
