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

// TestTelegramNotifierReadsStoredRiskSettings locks the database-backed
// per-user settings seam: the notifier must honor the stored threshold, the
// enabled switch, and the sealed token instead of process configuration.
func TestTelegramNotifierReadsStoredRiskSettings(t *testing.T) {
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
	settings, err := h.services.Risk.Put(h.ctx, h.userID, 0, risk.Input{
		Threshold: "5", TelegramEnabled: true, ChatID: chatID, Token: &token,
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

	// The seeded account is about 4x, so a stored threshold of 5 suppresses it.
	if err := notifier.NotifyCycle(h.ctx, h.portfolioID, cycleID); err != nil {
		t.Fatal(err)
	}
	if len(sender.messages) != 0 {
		t.Fatalf("threshold 5 sent %d messages", len(sender.messages))
	}

	settings, err = h.services.Risk.Put(h.ctx, h.userID, settings.Version, risk.Input{
		Threshold: "3", TelegramEnabled: true, ChatID: chatID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := notifier.NotifyCycle(h.ctx, h.portfolioID, cycleID); err != nil {
		t.Fatal(err)
	}
	if len(sender.messages) != 1 {
		t.Fatalf("threshold 3 sent %d messages", len(sender.messages))
	}
	if usedToken != token {
		t.Fatalf("notifier used token %q", usedToken)
	}
	message := sender.messages[0]
	for _, part := range []string{
		"High leverage",
		"default · Binance / main / Portfolio margin",
		"Real leverage: ",
		"threshold: above 3x",
		"Adjusted equity: $1,000.00",
		"Gross notional: $",
		"Add margin to reduce risk.",
	} {
		if !strings.Contains(message, part) {
			t.Fatalf("missing %q in:\n%s", part, message)
		}
	}

	if _, err := h.services.Risk.Put(h.ctx, h.userID, settings.Version, risk.Input{
		Threshold: "3", TelegramEnabled: false, ChatID: chatID,
	}); err != nil {
		t.Fatal(err)
	}
	if err := notifier.NotifyCycle(h.ctx, h.portfolioID, cycleID); err != nil {
		t.Fatal(err)
	}
	if len(sender.messages) != 1 {
		t.Fatalf("disabled switch sent %d messages", len(sender.messages))
	}
}
