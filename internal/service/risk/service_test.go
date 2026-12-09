package risk

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/service/notification"
	sharedrisk "github.com/rbee3u/plutus/internal/shared/risk"
)

func TestParseLeverageThreshold(t *testing.T) {
	t.Parallel()

	valid := []string{"0.1", "3", "3.5", "3.55", "50", "100"}
	for _, value := range valid {
		if _, err := parseLeverageThreshold(value); err != nil {
			t.Errorf("parseLeverageThreshold(%q) rejected: %v", value, err)
		}
	}
	invalid := []string{"", "  ", "0", "0.05", "100.01", "101", "3.456", "abc", "-3", "1e2", "3,5"}
	for _, value := range invalid {
		if _, err := parseLeverageThreshold(value); err == nil {
			t.Errorf("parseLeverageThreshold(%q) accepted", value)
		}
	}
}

func TestParseMMRThreshold(t *testing.T) {
	t.Parallel()

	valid := []string{"0.0001", "0.025", "0.1", "9.9999", "10"}
	for _, value := range valid {
		if _, err := parseRateThreshold(value, ErrInvalidMMR); err != nil {
			t.Errorf("parseRateThreshold(%q) rejected: %v", value, err)
		}
	}
	invalid := []string{"", "0", "0.00001", "10.0001", "100", "0.02501", "abc", "-0.1", "1e-2"}
	for _, value := range invalid {
		if _, err := parseRateThreshold(value, ErrInvalidMMR); err == nil {
			t.Errorf("parseRateThreshold(%q) accepted", value)
		}
	}
}

func TestValidChatID(t *testing.T) {
	t.Parallel()

	valid := []string{"-1002123456789", "2123456789", "@plutus_risk", "@abcd5"}
	for _, value := range valid {
		if !validChatID(value) {
			t.Errorf("validChatID(%q) rejected", value)
		}
	}
	invalid := []string{"", " ", "plutus-risk", "@ab", "@1abcde", "12a45", "-", "@", "-100212345678901234567"}
	for _, value := range invalid {
		if validChatID(value) {
			t.Errorf("validChatID(%q) accepted", value)
		}
	}
}

func TestValidToken(t *testing.T) {
	t.Parallel()

	valid := []string{"123456789:AAHfoo_bar-baz", "123456:ABC-def"}
	for _, value := range valid {
		if !validToken(value) {
			t.Errorf("validToken(%q) rejected", value)
		}
	}
	invalid := []string{
		"", "123456789", "123456789:", ":AAH", "123 456:AAH", "12:34:56",
		"abc:def", "123:abc/def", "123:abc?def",
	}
	for _, value := range invalid {
		if validToken(value) {
			t.Errorf("validToken(%q) accepted", value)
		}
	}
}

type captureMessageSender struct {
	chatID  string
	token   string
	text    string
	receipt notification.Receipt
	err     error
}

func (s *captureMessageSender) SendMessage(_ context.Context, botToken, chatID, text string) (notification.Receipt, error) {
	s.token, s.chatID, s.text = botToken, chatID, text
	return s.receipt, s.err
}

func TestTestTelegramValidatesBeforeBuildingASender(t *testing.T) {
	t.Parallel()

	sender := &captureMessageSender{receipt: notification.Receipt{MessageID: 7, ChatTitle: "Plutus alerts", BotUsername: "plutus_bot"}}
	built := 0
	svc, err := NewService(nil, Options{NewSender: func(string, string) (Sender, error) {
		built++
		return sender, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	token := testToken
	if _, err := svc.TestTelegram(t.Context(), uuid.New(), TestInput{AlertType: "urgent", ChatID: "@plutus_alerts", Token: &token}); !errors.Is(err, ErrInvalidAlertType) {
		t.Fatalf("invalid alert type: %v", err)
	}
	if _, err := svc.TestTelegram(t.Context(), uuid.New(), TestInput{AlertType: AlertWarning, ChatID: "not a chat", Token: &token}); !errors.Is(err, ErrInvalidChatID) {
		t.Fatalf("invalid chat: %v", err)
	}
	bad := "not-a-token"
	if _, err := svc.TestTelegram(t.Context(), uuid.New(), TestInput{AlertType: AlertWarning, ChatID: "@plutus_alerts", Token: &bad}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("invalid token: %v", err)
	}
	empty := ""
	if _, err := svc.TestTelegram(t.Context(), uuid.New(), TestInput{AlertType: AlertWarning, ChatID: "@plutus_alerts", Token: &empty}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("explicit empty token: %v", err)
	}
	if built != 0 {
		t.Fatalf("built %d senders for invalid input", built)
	}
	receipt, err := svc.TestTelegram(t.Context(), uuid.New(), TestInput{AlertType: AlertWarning, ChatID: "@plutus_alerts", Token: &token})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.MessageID != 7 || receipt.ChatTitle != "Plutus alerts" || receipt.BotUsername != "plutus_bot" {
		t.Fatalf("receipt: %+v", receipt)
	}
	if receipt.SentAt.IsZero() {
		t.Fatal("receipt has no sent time")
	}
	if built != 1 || sender.token != testToken || sender.chatID != "@plutus_alerts" {
		t.Fatalf("sender call: built=%d token=%q chat=%q", built, sender.token, sender.chatID)
	}
}

func TestTestTelegramNamesTheChatWhenTheReceiptHasNoTitle(t *testing.T) {
	t.Parallel()

	svc, err := NewService(nil, Options{NewSender: func(string, string) (Sender, error) {
		return &captureMessageSender{}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	token := testToken
	receipt, err := svc.TestTelegram(t.Context(), uuid.New(), TestInput{AlertType: AlertCritical, ChatID: "-1001234567890", Token: &token})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.ChatTitle != "-1001234567890" {
		t.Fatalf("chat title: %q", receipt.ChatTitle)
	}
}

func TestTestTelegramReportsSenderFailure(t *testing.T) {
	t.Parallel()

	svc, err := NewService(nil, Options{NewSender: func(string, string) (Sender, error) {
		return &captureMessageSender{err: errors.New("telegram send failed: chat not found")}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	token := testToken
	_, err = svc.TestTelegram(t.Context(), uuid.New(), TestInput{AlertType: AlertWarning, ChatID: "@plutus_alerts", Token: &token})
	if err == nil || !strings.Contains(err.Error(), "chat not found") {
		t.Fatalf("sender failure: %v", err)
	}
}

func TestParseDistanceAndLoanLTVThresholds(t *testing.T) {
	t.Parallel()

	valid := []string{"0.0001", "0.2", "0.5", "0.7", "9.9999", "10"}
	for _, value := range valid {
		if _, err := parseRateThreshold(value, ErrInvalidDistance); err != nil {
			t.Errorf("parseRateThreshold(%q) rejected: %v", value, err)
		}
		if _, err := parseRateThreshold(value, ErrInvalidLoanLTV); err != nil {
			t.Errorf("parseRateThreshold(%q) rejected: %v", value, err)
		}
	}
	invalid := []string{"", "0", "0.00001", "10.0001", "0.50001", "abc", "-0.1", "1e-2"}
	for _, value := range invalid {
		if _, err := parseRateThreshold(value, ErrInvalidDistance); err == nil {
			t.Errorf("parseRateThreshold(%q) accepted", value)
		}
		if _, err := parseRateThreshold(value, ErrInvalidLoanLTV); err == nil {
			t.Errorf("parseRateThreshold(%q) accepted", value)
		}
	}
}

func TestValidatePolicyDirections(t *testing.T) {
	t.Parallel()

	policy := func(distanceMedium, distanceHigh, ltvMedium, ltvHigh string) sharedrisk.Policy {
		return sharedrisk.Policy{
			RealLeverage:           sharedrisk.Limits{Medium: rat("2"), High: rat("3")},
			MaintenanceMarginRatio: sharedrisk.Limits{Medium: rat("0.025"), High: rat("0.1")},
			LiquidationDistance:    sharedrisk.Limits{Medium: rat(distanceMedium), High: rat(distanceHigh)},
			LoanLTV:                sharedrisk.Limits{Medium: rat(ltvMedium), High: rat(ltvHigh)},
		}
	}

	if err := validatePolicy(policy("0.5", "0.2", "0.7", "0.8")); err != nil {
		t.Fatalf("defaults rejected: %v", err)
	}
	for _, tc := range []struct {
		name string
		in   sharedrisk.Policy
		want error
	}{
		{"distance equal", policy("0.5", "0.5", "0.7", "0.8"), ErrThresholdOrderBelow},
		{"distance rising", policy("0.2", "0.5", "0.7", "0.8"), ErrThresholdOrderBelow},
		{"ltv equal", policy("0.5", "0.2", "0.7", "0.7"), ErrThresholdOrder},
		{"ltv inverted", policy("0.5", "0.2", "0.9", "0.7"), ErrThresholdOrder},
		{"missing limit", sharedrisk.Policy{
			RealLeverage:           sharedrisk.Limits{Medium: rat("2"), High: rat("3")},
			MaintenanceMarginRatio: sharedrisk.Limits{Medium: rat("0.025"), High: rat("0.1")},
			LiquidationDistance:    sharedrisk.Limits{Medium: rat("0.5")},
			LoanLTV:                sharedrisk.Limits{Medium: rat("0.7"), High: rat("0.8")},
		}, ErrThresholdOrderBelow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := validatePolicy(tc.in); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func rat(value string) *big.Rat {
	parsed, ok := new(big.Rat).SetString(value)
	if !ok {
		panic(value)
	}
	return parsed
}
