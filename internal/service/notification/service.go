// Package notification evaluates the Overview high-leverage condition and
// delivers one Telegram message per completed collection cycle.
package notification

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/service/financial"
	"github.com/rbee3u/plutus/internal/service/portfolio"
	"github.com/rbee3u/plutus/internal/service/valuation"
	"github.com/rbee3u/plutus/internal/shared/leverage"
)

// AlertConfig is one owner's current alert settings at send time.
type AlertConfig struct {
	Threshold *big.Rat
	Enabled   bool
	ChatID    string
	Token     string
}

// ConfigSource supplies the current alert configuration for a portfolio owner.
// The notifier asks once per cycle so a saved change applies without a restart.
type ConfigSource interface {
	AlertConfig(ctx context.Context, userID uuid.UUID) (AlertConfig, error)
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

// Service evaluates one completed cycle and sends high-leverage alerts.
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

// NotifyCycle sends one message when any supported account at the point has a
// known, unrounded real leverage strictly above the configured threshold. A
// failed position read skips only that account; the cycle itself is never
// failed, and a disabled or incomplete configuration simply sends nothing.
func (s *Service) NotifyCycle(ctx context.Context, portfolioID, cycleID uuid.UUID) error {
	item, err := s.portfolios.GetByID(ctx, portfolioID)
	if err != nil {
		return fmt.Errorf("load portfolio: %w", err)
	}
	config, err := s.config.AlertConfig(ctx, item.UserID)
	if err != nil {
		return fmt.Errorf("load risk settings: %w", err)
	}
	if !config.Enabled || strings.TrimSpace(config.ChatID) == "" || strings.TrimSpace(config.Token) == "" {
		return nil
	}
	point, accounts, err := s.valuation.PointByCycleWithAccounts(ctx, portfolioID, cycleID)
	if err != nil {
		return fmt.Errorf("load valuation point: %w", err)
	}
	pctx := financial.PortfolioContext{ID: item.ID, Timezone: item.Timezone}
	alerts := make([]leverageAlert, 0)
	for i := range accounts {
		account := &accounts[i]
		if !leverage.Supports(account.Platform, account.AccountType) {
			continue
		}
		if account.SourceReportID == nil {
			continue
		}
		view, err := s.financial.AccountPositionsAt(ctx, pctx, account.AccountID, &cycleID)
		if err != nil {
			s.logger.WarnContext(ctx, "read positions for telegram alert failed",
				slog.String("account_id", account.AccountID.String()),
				slog.String("platform", account.Platform),
				slog.Any("err", err))
			continue
		}
		if alert, ok := evaluate(view.Account, view.Positions, config.Threshold); ok {
			alerts = append(alerts, alert)
		}
	}
	if len(alerts) == 0 {
		return nil
	}
	sender, err := s.newSender(config.ChatID, config.Token)
	if err != nil {
		return fmt.Errorf("build telegram sender: %w", err)
	}
	messages := formatMessages(item.Name, item.Location(), point.EvaluatedAt, alerts, config.Threshold)
	for _, message := range messages {
		if err := sender.Send(ctx, message); err != nil {
			return err
		}
	}
	s.logger.InfoContext(ctx, "telegram risk alert sent",
		slog.Int("accounts", len(alerts)), slog.Int("messages", len(messages)),
		slog.String("portfolio_id", portfolioID.String()), slog.String("cycle_id", cycleID.String()))
	return nil
}
