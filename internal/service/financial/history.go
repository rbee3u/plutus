package financial

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rbee3u/plutus/internal/infra/mysql"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/infra/mysql/sqlcgen"
	"github.com/rbee3u/plutus/internal/service/valuation"
)

// Points returns the series between from and to, sampled by granularity (raw, hour, day).
func (s *Service) Points(ctx context.Context, p PortfolioContext, from, to time.Time, granularity string) ([]valuation.Point, error) {
	return s.PointsWithLimit(ctx, p, from, to, granularity, 10000)
}

func (s *Service) PointsWithLimit(ctx context.Context, p PortfolioContext, from, to time.Time, granularity string, maxPoints int) ([]valuation.Point, error) {
	return mysql.WithReadContext(ctx, s.db, func(ctx context.Context) ([]valuation.Point, error) {
		if !to.After(from) || maxPoints < 1 || maxPoints > 10000 {
			return nil, ErrInvalid
		}
		switch granularity {
		case "", "raw", "hour", "day":
		default:
			return nil, ErrInvalid
		}
		return s.pointSeries(ctx, p, from, to, granularity, maxPoints)
	})
}

func appendSample(out, points []sqlcgen.ListValuationPointHeadersBetweenRow, granularity string, loc *time.Location) []sqlcgen.ListValuationPointHeadersBetweenRow {
	if granularity == "" || granularity == "raw" || len(points) == 0 {
		return append(out, points...)
	}
	var lastBucket time.Time
	for i := range points {
		local := points[i].EvaluatedAt.In(loc)
		var bucket time.Time
		if granularity == "hour" {
			bucket = time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), 0, 0, 0, loc)
		} else {
			bucket = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
		}
		if i > 0 && bucket.Equal(lastBucket) {
			out[len(out)-1] = points[i]
			continue
		}
		out = append(out, points[i])
		lastBucket = bucket
	}
	return out
}

// Detail returns one point with every account valuation inside its boundary.
func (s *Service) Detail(ctx context.Context, p PortfolioContext, cycleID uuid.UUID) (PointDetail, error) {
	return mysql.WithReadContext(ctx, s.db, func(ctx context.Context) (PointDetail, error) {
		return s.detail(ctx, p, cycleID)
	})
}

// DetailForHistory returns one point without confirmed-empty account rows.
// The point's account count still includes them, as Overview's tree does. The
// displayed accounts carry real leverage for display; the warning itself is
// never evaluated because History does not present one.
func (s *Service) DetailForHistory(ctx context.Context, p PortfolioContext, cycleID uuid.UUID) (PointDetail, error) {
	return mysql.WithReadContext(ctx, s.db, func(ctx context.Context) (PointDetail, error) {
		detail, err := s.detail(ctx, p, cycleID)
		if err != nil {
			return PointDetail{}, err
		}
		empty, err := s.historicalEmptyReports(ctx, p, detail.Accounts)
		if err != nil {
			return PointDetail{}, err
		}
		detail.Accounts = hideHistoricalEmpty(detail.Accounts, empty)
		s.applyHistoricalRealLeverage(ctx, p, &detail)
		return detail, nil
	})
}

func (s *Service) detail(ctx context.Context, p PortfolioContext, cycleID uuid.UUID) (PointDetail, error) {
	available, err := mysql.Queries(ctx, s.db).IsPointInRetainedHistory(ctx, sqlcgen.IsPointInRetainedHistoryParams{PortfolioID: p.ID[:], CycleID: cycleID[:]})
	if err != nil {
		return PointDetail{}, err
	}
	if !available {
		return PointDetail{}, valuation.ErrNotFound
	}
	point, accounts, err := s.valuation.PointByCycleWithAccounts(ctx, p.ID, cycleID)
	if err != nil {
		return PointDetail{}, err
	}
	return PointDetail{Point: point, Accounts: accounts}, nil
}

// BoundaryEvents lists derived boundary events between two instants.
func (s *Service) BoundaryEvents(ctx context.Context, p PortfolioContext, from, to time.Time) ([]valuation.BoundaryEvent, error) {
	return mysql.WithReadContext(ctx, s.db, func(ctx context.Context) ([]valuation.BoundaryEvent, error) {
		if !to.After(from) {
			return nil, ErrInvalid
		}
		headers, err := mysql.Queries(ctx, s.db).ListBoundaryPointHeadersBetween(ctx, sqlcgen.ListBoundaryPointHeadersBetweenParams{PortfolioID: p.ID[:], FromAt: from.UTC(), ToAt: to.UTC()})
		if err != nil {
			return nil, err
		}
		ids := make([][]byte, 0, len(headers))
		for _, header := range headers {
			ids = append(ids, header.CycleID)
		}
		rows, err := s.pointRowsByIDs(ctx, p.ID, ids)
		if err != nil {
			return nil, err
		}
		points, err := s.pointsFromRows(ctx, rows)
		if err != nil {
			return nil, err
		}
		out := []valuation.BoundaryEvent{}
		for i := range points {
			out = append(out, points[i].BoundaryEvents...)
		}
		return out, nil
	})
}

func (s *Service) pointsFromRows(ctx context.Context, rows []sqlcgen.ValuationPoint) ([]valuation.Point, error) {
	return s.valuation.PointsWithEvents(ctx, rows)
}

// Snapshot returns an actual retained point before the requested day's end.
// It never combines one point's total with a different point's holdings.
func (s *Service) Snapshot(ctx context.Context, p PortfolioContext, day string) (PointDetail, error) {
	local, err := time.ParseInLocation("2006-01-02", day, p.location())
	if err != nil {
		return PointDetail{}, ErrInvalid
	}
	return mysql.WithReadContext(ctx, s.db, func(ctx context.Context) (PointDetail, error) {
		row, err := mysql.Queries(ctx, s.db).GetRetainedSnapshotBefore(ctx, sqlcgen.GetRetainedSnapshotBeforeParams{PortfolioID: p.ID[:], EvaluatedAt: local.AddDate(0, 0, 1).UTC()})
		if errors.Is(err, sql.ErrNoRows) {
			return PointDetail{}, valuation.ErrNotFound
		}
		if err != nil {
			return PointDetail{}, err
		}
		points, accounts, err := s.valuation.PointsWithAccounts(ctx, []sqlcgen.ValuationPoint{row}, nil)
		if err != nil {
			return PointDetail{}, err
		}
		detail := PointDetail{Point: points[0], Accounts: accounts[points[0].CycleID]}
		empty, err := s.historicalEmptyReports(ctx, p, detail.Accounts)
		if err != nil {
			return PointDetail{}, err
		}
		detail.Accounts = hideHistoricalEmpty(detail.Accounts, empty)
		s.applyHistoricalRealLeverage(ctx, p, &detail)
		return detail, nil
	})
}

// applyHistoricalRealLeverage fills display-only real leverage for a retained
// point so History shows the same ratio as Overview. It never evaluates the
// warning because History does not present a current warning, and it skips a
// point whose detail is being pruned so missing positions cannot read as zero.
func (s *Service) applyHistoricalRealLeverage(ctx context.Context, p PortfolioContext, detail *PointDetail) {
	if detail.Point.DetailState != "full" && detail.Point.DetailState != "daily" {
		return
	}
	_ = s.applyRealLeverage(ctx, p, &detail.Point, detail.Accounts, nil)
}
