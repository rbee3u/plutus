package integration

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/service/identity"
	"github.com/rbee3u/plutus/internal/service/notification"
	"github.com/rbee3u/plutus/internal/service/risk"
)

type captureSender struct {
	messages []string
}

func (s *captureSender) Send(_ context.Context, text string) error {
	s.messages = append(s.messages, text)
	return nil
}

// TestTelegramNotifierRoutesByStoredRiskLevel locks the database-backed
// per-user policy seam: the notifier rates the point, routes MEDIUM to the
// warning channel and HIGH to the critical channel, and honors each switch.
func TestTelegramNotifierRoutesByStoredRiskLevel(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	item := h.createIdentity("main", adapter.PlatformBinance, adapter.StructureBinancePM, "portfolio_margin")
	anchor := time.Now().UTC().Unix()
	item = h.storeCredentials(item, "plutus-demo-v1:leverage-warning:"+strconv.FormatInt(anchor, 10))
	if _, outcome, err := h.identities.Enable(h.ctx, h.portfolioID, item.ID, item.Version, identity.ActionInput{ActorUserID: h.userID}); err != nil || !outcome.OK {
		t.Fatalf("enable: err=%v outcome=%+v", err, outcome)
	}
	_, cycleID := h.runCycle()

	token := "123456:AAH-integration"
	const chatID = "@plutus_alerts"
	// The seeded account is about 4x. MMR and distance thresholds are
	// neutralized so the cases isolate leverage routing.
	settings, err := h.services.Risk.Put(h.ctx, h.userID, 0, risk.Input{
		LeverageMedium: "2", LeverageHigh: "5", MMRMedium: "1", MMRHigh: "10",
		LiquidationDistanceMedium: "0.0002", LiquidationDistanceHigh: "0.0001", LoanLTVMedium: "0.7", LoanLTVHigh: "0.8",
		Warning:  risk.ChannelInput{Enabled: true, ChatID: chatID, Token: &token},
		Critical: risk.ChannelInput{Enabled: true, ChatID: chatID, Token: &token},
	})
	if err != nil {
		t.Fatal(err)
	}

	sender := &captureSender{}
	var usedToken string
	notifier, err := notification.NewService(notification.Options{
		Portfolios: h.services.Portfolios,
		Valuation:  h.services.Valuation,
		Financial:  h.services.Financial,
		Config:     h.services.Risk,
		NewSender: func(_ string, delivered string) (notification.Sender, error) {
			usedToken = delivered
			return sender, nil
		},
		Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatal(err)
	}

	// 4x is above the medium threshold and below the high threshold.
	if err := notifier.NotifyCycle(h.ctx, h.portfolioID, cycleID); err != nil {
		t.Fatal(err)
	}
	if len(sender.messages) != 1 {
		t.Fatalf("medium level sent %d messages", len(sender.messages))
	}
	if usedToken != token {
		t.Fatalf("notifier used token %q", usedToken)
	}
	message := sender.messages[0]
	for _, part := range []string{
		"Risk warning · MEDIUM",
		"Binance / main / Portfolio margin",
		"Real leverage: ",
		"x (at or above 2x)",
		"Adjusted equity: $1,000.00",
		"Watch this account; no action is required yet.",
	} {
		if !strings.Contains(message, part) {
			t.Fatalf("missing %q in:\n%s", part, message)
		}
	}
	if strings.Contains(message, "Risk critical") {
		t.Fatalf("medium level reached the critical channel:\n%s", message)
	}

	settings, err = h.services.Risk.Put(h.ctx, h.userID, settings.Version, risk.Input{
		LeverageMedium: "2", LeverageHigh: "3", MMRMedium: "1", MMRHigh: "10",
		LiquidationDistanceMedium: "0.0002", LiquidationDistanceHigh: "0.0001", LoanLTVMedium: "0.7", LoanLTVHigh: "0.8",
		Warning:  risk.ChannelInput{Enabled: true, ChatID: chatID},
		Critical: risk.ChannelInput{Enabled: true, ChatID: chatID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := notifier.NotifyCycle(h.ctx, h.portfolioID, cycleID); err != nil {
		t.Fatal(err)
	}
	if len(sender.messages) != 2 {
		t.Fatalf("high level sent %d messages", len(sender.messages))
	}
	message = sender.messages[1]
	for _, part := range []string{
		"Risk critical · HIGH",
		"(at or above 3x)",
		"Add margin or reduce position size.",
	} {
		if !strings.Contains(message, part) {
			t.Fatalf("missing %q in:\n%s", part, message)
		}
	}
	if strings.Contains(message, "Risk warning") {
		t.Fatalf("high level reached the warning channel:\n%s", message)
	}

	// A disabled critical channel drops the HIGH account; the warning channel
	// must not receive an account rated HIGH.
	if _, err := h.services.Risk.Put(h.ctx, h.userID, settings.Version, risk.Input{
		LeverageMedium: "2", LeverageHigh: "3", MMRMedium: "1", MMRHigh: "10",
		LiquidationDistanceMedium: "0.0002", LiquidationDistanceHigh: "0.0001", LoanLTVMedium: "0.7", LoanLTVHigh: "0.8",
		Warning:  risk.ChannelInput{Enabled: true, ChatID: chatID},
		Critical: risk.ChannelInput{Enabled: false, ChatID: chatID},
	}); err != nil {
		t.Fatal(err)
	}
	if err := notifier.NotifyCycle(h.ctx, h.portfolioID, cycleID); err != nil {
		t.Fatal(err)
	}
	if len(sender.messages) != 2 {
		t.Fatalf("disabled critical channel sent %d messages", len(sender.messages))
	}
}
