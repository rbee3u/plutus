package risk

import (
	"bytes"
	"database/sql"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/infra/mysql"
	"github.com/rbee3u/plutus/internal/service/auth"
	"github.com/rbee3u/plutus/internal/service/notification"
	"github.com/rbee3u/plutus/internal/testsupport/mysqltest"
)

const testToken = "123456:AAH-test-token"

// newRiskOwner creates a user because risk_settings.user_id references users.
func newRiskOwner(t *testing.T, db *sql.DB) uuid.UUID {
	t.Helper()
	user, err := auth.NewService(db, time.Hour, 24*time.Hour).CreateUser(t.Context(), "risk-"+uuid.NewString()[:8], "Correct=123456")
	if err != nil {
		t.Fatal(err)
	}
	return user.ID
}

// TestPutFirstSaveCreatesTheRow locks the version-zero contract: an absent row
// is the normal state before the owner saves, not a database failure.
func TestPutFirstSaveCreatesTheRow(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	at := time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)
	svc, err := NewService(db, Options{MasterKey: bytes.Repeat([]byte{7}, 32), Now: func() time.Time { return at }})
	if err != nil {
		t.Fatal(err)
	}
	owner := newRiskOwner(t, db)
	token := testToken

	saved, err := svc.Put(ctx, owner, 0, Input{
		LeverageMedium: "2", LeverageHigh: "3.5", MMRMedium: "0.025", MMRHigh: "0.1",
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_alerts", Token: &token},
	})
	if err != nil {
		t.Fatalf("first save: %v", err)
	}
	if saved.Version != 1 || saved.LeverageHigh != "3.5" || saved.LeverageMedium != "2" ||
		saved.MMRMedium != "0.025" || saved.MMRHigh != "0.1" ||
		!saved.Critical.Enabled || saved.Critical.ChatID != "@plutus_alerts" || !saved.Critical.TokenConfigured {
		t.Fatalf("first save returned %+v", saved)
	}
	if saved.Warning.Enabled || saved.Warning.TokenConfigured || saved.Warning.ChatID != "" {
		t.Fatalf("warning channel was not left empty: %+v", saved.Warning)
	}
	if saved.Critical.TokenSetAt == nil || !saved.Critical.TokenSetAt.Equal(at) {
		t.Fatalf("token set at %v, want %v", saved.Critical.TokenSetAt, at)
	}

	// The row exists now, so version zero is stale.
	if _, err := svc.Put(ctx, owner, 0, Input{LeverageMedium: "2", LeverageHigh: "4", MMRMedium: "0.025", MMRHigh: "0.1"}); !errors.Is(err, ErrPrecondition) {
		t.Fatalf("version zero against an existing row: %v", err)
	}

	// An omitted token keeps the sealed value and its timestamp.
	if _, err := svc.Put(ctx, owner, 1, Input{
		LeverageMedium: "2", LeverageHigh: "4", MMRMedium: "0.025", MMRHigh: "0.1",
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_alerts"},
	}); err != nil {
		t.Fatalf("second save: %v", err)
	}
	stored, err := mysql.Queries(ctx, db).GetRiskSettings(ctx, owner[:])
	if err != nil {
		t.Fatal(err)
	}
	if stored.Version != 2 || !stored.CriticalTelegramTokenSetAt.Valid || !stored.CriticalTelegramTokenSetAt.Time.Equal(at) {
		t.Fatalf("second save stored %+v", stored)
	}
	if bytes.Contains(stored.CriticalTelegramTokenCiphertext, []byte(token)) {
		t.Fatal("the token column contains the plaintext token")
	}
	if len(stored.WarningTelegramTokenCiphertext) != 0 {
		t.Fatal("the warning channel gained a token")
	}
	// The documented PUT contract keeps the stored token for an explicit empty
	// string, not only for an omitted field.
	empty := ""
	third, err := svc.Put(ctx, owner, 2, Input{
		LeverageMedium: "2", LeverageHigh: "4", MMRMedium: "0.025", MMRHigh: "0.1",
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_alerts", Token: &empty},
	})
	if err != nil {
		t.Fatalf("empty token save: %v", err)
	}
	if third.Version != 3 || !third.Critical.TokenConfigured || third.Critical.TokenSetAt == nil || !third.Critical.TokenSetAt.Equal(at) {
		t.Fatalf("empty token did not keep the stored token: %+v", third.Critical)
	}
	if _, err := svc.Put(ctx, owner, 1, Input{LeverageMedium: "2", LeverageHigh: "4", MMRMedium: "0.025", MMRHigh: "0.1"}); !errors.Is(err, ErrPrecondition) {
		t.Fatalf("stale version: %v", err)
	}
}

// TestPutValidatesThresholdsAndDelivery covers the values the owner must fix.
func TestPutValidatesThresholdsAndDelivery(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	svc, err := NewService(db, Options{MasterKey: bytes.Repeat([]byte{7}, 32)})
	if err != nil {
		t.Fatal(err)
	}
	owner := newRiskOwner(t, db)
	valid := Input{LeverageMedium: "2", LeverageHigh: "3", MMRMedium: "0.025", MMRHigh: "0.1"}

	for _, tc := range []struct {
		name string
		in   Input
		want error
	}{
		{"leverage order", Input{LeverageMedium: "3", LeverageHigh: "3", MMRMedium: "0.025", MMRHigh: "0.1"}, ErrThresholdOrder},
		{"leverage high below medium", Input{LeverageMedium: "3", LeverageHigh: "2", MMRMedium: "0.025", MMRHigh: "0.1"}, ErrThresholdOrder},
		{"leverage too small", Input{LeverageMedium: "0.01", LeverageHigh: "3", MMRMedium: "0.025", MMRHigh: "0.1"}, ErrInvalidLeverage},
		{"leverage too many decimals", Input{LeverageMedium: "2", LeverageHigh: "3.001", MMRMedium: "0.025", MMRHigh: "0.1"}, ErrInvalidLeverage},
		{"mmr order", Input{LeverageMedium: "2", LeverageHigh: "3", MMRMedium: "0.1", MMRHigh: "0.1"}, ErrThresholdOrder},
		{"mmr too many decimals", Input{LeverageMedium: "2", LeverageHigh: "3", MMRMedium: "0.02501", MMRHigh: "0.1"}, ErrInvalidMMR},
		{"critical without delivery", Input{LeverageMedium: "2", LeverageHigh: "3", MMRMedium: "0.025", MMRHigh: "0.1", Critical: ChannelInput{Enabled: true}}, ErrDeliverySetup},
		{"warning without delivery", Input{LeverageMedium: "2", LeverageHigh: "3", MMRMedium: "0.025", MMRHigh: "0.1", Warning: ChannelInput{Enabled: true, ChatID: "@plutus_alerts"}}, ErrDeliverySetup},
		{"bad chat id", Input{LeverageMedium: "2", LeverageHigh: "3", MMRMedium: "0.025", MMRHigh: "0.1", Critical: ChannelInput{Enabled: true, ChatID: "not a chat"}}, ErrInvalidChatID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.Put(ctx, owner, 0, tc.in); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}

	if _, err := svc.Put(ctx, owner, 0, valid); err != nil {
		t.Fatalf("valid input: %v", err)
	}

	unkeyed, err := NewService(db, Options{})
	if err != nil {
		t.Fatal(err)
	}
	token := testToken
	if _, err := unkeyed.Put(ctx, newRiskOwner(t, db), 0, Input{
		LeverageMedium: "2", LeverageHigh: "3", MMRMedium: "0.025", MMRHigh: "0.1",
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_alerts", Token: &token},
	}); !errors.Is(err, ErrMasterKeyRequired) {
		t.Fatalf("token without a master key: %v", err)
	}
	bad := "not-a-token"
	if _, err := unkeyed.Put(ctx, newRiskOwner(t, db), 0, Input{
		LeverageMedium: "2", LeverageHigh: "3", MMRMedium: "0.025", MMRHigh: "0.1",
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_alerts", Token: &bad},
	}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("malformed token without a master key: %v", err)
	}
}

// TestAlertConfigAndStoredTokenFallback covers the seal/open round trip, both
// channels, and the delivery test's fallback to a stored token.
func TestAlertConfigAndStoredTokenFallback(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	builtChat := ""
	builtToken := ""
	sender := &captureMessageSender{receipt: notification.Receipt{MessageID: 9, ChatTitle: "Plutus alerts"}}
	svc, err := NewService(db, Options{
		MasterKey: bytes.Repeat([]byte{7}, 32),
		NewSender: func(chatID, token string) (Sender, error) {
			builtChat, builtToken = chatID, token
			return sender, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	owner := newRiskOwner(t, db)
	token := testToken
	saved, err := svc.Put(ctx, owner, 0, Input{
		LeverageMedium: "2", LeverageHigh: "3.5", MMRMedium: "0.025", MMRHigh: "0.1",
		Warning:  ChannelInput{Enabled: true, ChatID: "@plutus_warn", Token: &token},
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_critical", Token: &token},
	})
	if err != nil {
		t.Fatal(err)
	}

	config, err := svc.AlertConfig(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if !config.Warning.Active() || config.Warning.ChatID != "@plutus_warn" || config.Warning.Token != testToken {
		t.Fatalf("warning config: %+v", config.Warning)
	}
	if !config.Critical.Active() || config.Critical.ChatID != "@plutus_critical" || config.Critical.Token != testToken {
		t.Fatalf("critical config: %+v", config.Critical)
	}
	if config.Policy.RealLeverage.High == nil || config.Policy.RealLeverage.High.Cmp(big.NewRat(7, 2)) != 0 {
		t.Fatalf("high leverage threshold: %v", config.Policy.RealLeverage.High)
	}
	if config.Policy.MaintenanceMarginRatio.Medium == nil || config.Policy.MaintenanceMarginRatio.Medium.Cmp(big.NewRat(1, 40)) != 0 {
		t.Fatalf("medium mmr threshold: %v", config.Policy.MaintenanceMarginRatio.Medium)
	}

	receipt, err := svc.TestTelegram(ctx, owner, TestInput{AlertType: AlertWarning, ChatID: "@plutus_warn"})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.MessageID != 9 || receipt.ChatTitle != "Plutus alerts" {
		t.Fatalf("receipt: %+v", receipt)
	}
	if builtChat != "@plutus_warn" || builtToken != testToken {
		t.Fatalf("warning test used chat %q token %q", builtChat, builtToken)
	}
	if _, err := svc.TestTelegram(ctx, owner, TestInput{AlertType: AlertCritical, ChatID: "@plutus_critical"}); err != nil {
		t.Fatal(err)
	}
	if builtChat != "@plutus_critical" {
		t.Fatalf("critical test used chat %q", builtChat)
	}

	// Disabling one channel leaves the other active and keeps the stored token.
	if _, err := svc.Put(ctx, owner, saved.Version, Input{
		LeverageMedium: "2", LeverageHigh: "3.5", MMRMedium: "0.025", MMRHigh: "0.1",
		Warning:  ChannelInput{Enabled: false, ChatID: "@plutus_warn"},
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_critical"},
	}); err != nil {
		t.Fatal(err)
	}
	config, err = svc.AlertConfig(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if config.Warning.Active() || config.Warning.Token != "" || config.Warning.ChatID != "" {
		t.Fatalf("disabled warning config: %+v", config.Warning)
	}
	if !config.Critical.Active() {
		t.Fatalf("critical channel stopped with the warning channel: %+v", config.Critical)
	}
}

// TestAlertConfigDefaultsWithoutARow locks the documented defaults.
func TestAlertConfigDefaultsWithoutARow(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	svc, err := NewService(db, Options{})
	if err != nil {
		t.Fatal(err)
	}
	config, err := svc.AlertConfig(t.Context(), newRiskOwner(t, db))
	if err != nil {
		t.Fatal(err)
	}
	if config.Warning.Active() || config.Critical.Active() {
		t.Fatalf("default config enabled a channel: %+v", config)
	}
	if config.Policy.RealLeverage.Medium.Cmp(big.NewRat(2, 1)) != 0 || config.Policy.RealLeverage.High.Cmp(big.NewRat(3, 1)) != 0 {
		t.Fatalf("default leverage policy: %+v", config.Policy.RealLeverage)
	}
	if config.Policy.MaintenanceMarginRatio.Medium.Cmp(big.NewRat(1, 40)) != 0 || config.Policy.MaintenanceMarginRatio.High.Cmp(big.NewRat(1, 10)) != 0 {
		t.Fatalf("default mmr policy: %+v", config.Policy.MaintenanceMarginRatio)
	}
}

// TestPutSavesWithoutMasterKey keeps the other fields usable when token writes
// are unavailable.
func TestPutSavesWithoutMasterKey(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	svc, err := NewService(db, Options{})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := svc.Put(t.Context(), newRiskOwner(t, db), 0, Input{
		LeverageMedium: "2", LeverageHigh: "4", MMRMedium: "0.03", MMRHigh: "0.12",
		Critical: ChannelInput{ChatID: "@plutus_alerts"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Version != 1 || saved.LeverageHigh != "4" || saved.MMRMedium != "0.03" ||
		saved.Critical.ChatID != "@plutus_alerts" || saved.Critical.TokenConfigured || saved.Critical.Enabled {
		t.Fatalf("unkeyed save: %+v", saved)
	}
}

// TestStoredTokenNeedsMasterKeyToRead keeps a write failure distinct from a
// stored token that cannot be opened.
func TestStoredTokenNeedsMasterKeyToRead(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	owner := newRiskOwner(t, db)
	keyed, err := NewService(db, Options{MasterKey: bytes.Repeat([]byte{7}, 32)})
	if err != nil {
		t.Fatal(err)
	}
	token := testToken
	if _, err := keyed.Put(t.Context(), owner, 0, Input{
		LeverageMedium: "2", LeverageHigh: "3", MMRMedium: "0.025", MMRHigh: "0.1",
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_alerts", Token: &token},
	}); err != nil {
		t.Fatal(err)
	}
	unkeyed, err := NewService(db, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unkeyed.TestTelegram(t.Context(), owner, TestInput{AlertType: AlertCritical, ChatID: "@plutus_alerts"}); !errors.Is(err, ErrMasterKeyUnavailable) {
		t.Fatalf("test without the master key: %v", err)
	}
	if _, err := unkeyed.AlertConfig(t.Context(), owner); !errors.Is(err, ErrMasterKeyUnavailable) {
		t.Fatalf("alert config without the master key: %v", err)
	}
}
