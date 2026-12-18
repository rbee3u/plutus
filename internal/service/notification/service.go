// Package notification evaluates account risk levels at a completed cycle and
// delivers one Telegram message per alert level.
package notification

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/service/financial"
	"github.com/rbee3u/plutus/internal/service/portfolio"
	"github.com/rbee3u/plutus/internal/service/valuation"
	"github.com/rbee3u/plutus/internal/shared/risk"
)

// Delivery is one configured Telegram channel.
type Delivery struct {
	Enabled bool
	ChatID  string
	Token   string
}

// Active reports whether a delivery has everything it needs to send.
func (d Delivery) Active() bool {
	return d.Enabled && strings.TrimSpace(d.ChatID) != "" && strings.TrimSpace(d.Token) != ""
}

// AlertConfig is one portfolio's risk policy and its owner's delivery settings
// at send time.
type AlertConfig struct {
	Policy   risk.Policy
	Warning  Delivery
	Critical Delivery
}

// ConfigSource supplies the current alert configuration for one portfolio and
// its owner.
// The notifier asks once per cycle so a saved change applies without a restart.
type ConfigSource interface {
	AlertConfig(ctx context.Context, userID, portfolioID uuid.UUID) (AlertConfig, error)
}

// SenderFactory builds a sender for one delivery configuration. Tests replace it
// to capture messages instead of calling Telegram.
type SenderFactory func(chatID, token string) (Sender, error)

// Options configures the cycle notifier.
type Options struct {
	Portfolios *portfolio.Service
	Valuation  *valuation.Service
	Financial  *financial.Service
	Config     ConfigSource
	NewSender  SenderFactory
	Logger     *slog.Logger
}

// Service evaluates one completed cycle and sends risk alerts.
type Service struct {
	portfolios *portfolio.Service
	valuation  *valuation.Service
	financial  *financial.Service
	config     ConfigSource
	newSender  SenderFactory
	logger     *slog.Logger
}

// NewService constructs a cycle notifier.
func NewService(opts Options) (*Service, error) {
	if opts.Portfolios == nil || opts.Valuation == nil || opts.Financial == nil || opts.Config == nil {
		return nil, errors.New("telegram notifier requires portfolios, valuation, financial, and a config source")
	}
	newSender := opts.NewSender
	if newSender == nil {
		newSender = func(chatID, token string) (Sender, error) {
			return NewTelegramSender(TelegramOptions{BotToken: token, ChatID: chatID})
		}
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		portfolios: opts.Portfolios,
		valuation:  opts.Valuation,
		financial:  opts.Financial,
		config:     opts.Config,
		newSender:  newSender,
		logger:     logger,
	}, nil
}

// NotifyCycle rates every supported account at the point and sends the
// messages of each alert level that has accounts and an active channel. A failed
// position or loan read leaves that metric unknown; the remaining known metrics
// still rate. A failed send never fails the cycle.
func (s *Service) NotifyCycle(ctx context.Context, portfolioID, cycleID uuid.UUID) error {
	item, err := s.portfolios.GetByID(ctx, portfolioID)
	if err != nil {
		return fmt.Errorf("load portfolio: %w", err)
	}
	config, err := s.config.AlertConfig(ctx, item.UserID, portfolioID)
	if err != nil {
		if config.Policy.RealLeverage.Medium == nil {
			return fmt.Errorf("load risk settings: %w", err)
		}
		// A single unreadable channel token must not disable the other
		// channel. The policy is still usable; deliver what can be opened.
		s.logger.WarnContext(ctx, "risk channel unavailable", slog.Any("err", err))
	}
	if !config.Warning.Active() && !config.Critical.Active() {
		if err != nil {
			return fmt.Errorf("load risk settings: %w", err)
		}
		return nil
	}
	point, accounts, err := s.valuation.PointByCycleWithAccounts(ctx, portfolioID, cycleID)
	if err != nil {
		return fmt.Errorf("load valuation point: %w", err)
	}
	pctx := financial.PortfolioContext{ID: item.ID, Timezone: item.Timezone}
	warning := make([]riskAlert, 0)
	critical := make([]riskAlert, 0)
	for i := range accounts {
		account := &accounts[i]
		positionRated := risk.SupportsPositions(account.Platform, account.AccountStructure, account.AccountType)
		loanRated := risk.SupportsLoans(account.Platform, account.AccountStructure, account.AccountType)
		if !positionRated && !loanRated {
			continue
		}
		if account.SourceReportID == nil {
			continue
		}
		// A failed position or loan read leaves that metric unknown, but the
		// maintenance margin ratio, a negative adjusted equity, and the other
		// metric still rate.
		var facts risk.Facts
		if positionRated {
			view, err := s.financial.AccountPositionsAt(ctx, pctx, account.AccountID, &cycleID)
			positionsKnown := err == nil
			if err != nil {
				s.logger.WarnContext(ctx, "read positions for telegram alert failed",
					slog.String("account_id", account.AccountID.String()),
					slog.String("platform", account.Platform),
					slog.Any("err", err))
			}
			var positions []financial.PositionRow
			if positionsKnown {
				positions = view.Positions
			}
			facts = positionFacts(positions, positionsKnown)
			facts.AdjustedEquity = account.AdjustedEquity
			facts.MaintenanceMarginRatio = account.MaintenanceMarginRatio
		} else {
			view, err := s.financial.AccountLoanPositionsAt(ctx, pctx, account.AccountID, &cycleID)
			loansKnown := err == nil
			if err != nil {
				s.logger.WarnContext(ctx, "read loan positions for telegram alert failed",
					slog.String("account_id", account.AccountID.String()),
					slog.String("platform", account.Platform),
					slog.Any("err", err))
			}
			var loans []financial.LoanPositionRow
			if loansKnown {
				loans = view.LoanPositions
			}
			facts = loanFacts(loans, loansKnown)
		}
		alert := assess(*account, facts, config.Policy)
		switch alert.Level {
		case risk.Medium:
			warning = append(warning, alert)
		case risk.High:
			critical = append(critical, alert)
		default:
			// NORMAL and unrated accounts send nothing.
		}
	}

	var failures []error
	if err := s.send(ctx, item, &point, config.Warning, risk.Medium, warning); err != nil {
		failures = append(failures, err)
	}
	if err := s.send(ctx, item, &point, config.Critical, risk.High, critical); err != nil {
		failures = append(failures, err)
	}
	return errors.Join(failures...)
}

// send delivers one alert level when its channel is active and it has accounts.
func (s *Service) send(ctx context.Context, item portfolio.Portfolio, point *valuation.Point, delivery Delivery, level risk.Level, alerts []riskAlert) error {
	if len(alerts) == 0 || !delivery.Active() {
		return nil
	}
	sender, err := s.newSender(delivery.ChatID, delivery.Token)
	if err != nil {
		return fmt.Errorf("build telegram sender for %s: %w", level, err)
	}
	messages := formatMessages(item.Name, item.Location(), point.EvaluatedAt, level, alerts)
	for _, message := range messages {
		if err := sender.Send(ctx, message); err != nil {
			return fmt.Errorf("send %s alert: %w", level, err)
		}
	}
	s.logger.InfoContext(ctx, "telegram risk alert sent",
		slog.String("level", string(level)), slog.Int("accounts", len(alerts)), slog.Int("messages", len(messages)),
		slog.String("portfolio_id", item.ID.String()), slog.String("cycle_id", point.CycleID.String()))
	return nil
}
