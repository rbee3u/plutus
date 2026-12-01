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
		Threshold: "3.5", TelegramEnabled: true, ChatID: "@plutus_alerts", Token: &token,
	})
	if err != nil {
		t.Fatalf("first save: %v", err)
	}
	if saved.Version != 1 || saved.Threshold != "3.5" || !saved.TelegramEnabled ||
		saved.ChatID != "@plutus_alerts" || !saved.TokenConfigured {
		t.Fatalf("first save returned %+v", saved)
	}
	if saved.TokenSetAt == nil || !saved.TokenSetAt.Equal(at) {
		t.Fatalf("token set at %v, want %v", saved.TokenSetAt, at)
	}

	// The row exists now, so version zero is stale.
	if _, err := svc.Put(ctx, owner, 0, Input{Threshold: "4", ChatID: "@plutus_alerts"}); !errors.Is(err, ErrPrecondition) {
		t.Fatalf("version zero against an existing row: %v", err)
	}

	// An omitted token keeps the sealed value and its timestamp.
	if _, err := svc.Put(ctx, owner, 1, Input{Threshold: "4", TelegramEnabled: true, ChatID: "@plutus_alerts"}); err != nil {
		t.Fatalf("second save: %v", err)
	}
	stored, err := mysql.Queries(ctx, db).GetRiskSettings(ctx, owner[:])
	if err != nil {
		t.Fatal(err)
	}
	if stored.Version != 2 || !stored.TelegramTokenSetAt.Valid || !stored.TelegramTokenSetAt.Time.Equal(at) {
		t.Fatalf("second save stored %+v", stored)
	}
	if bytes.Contains(stored.TelegramTokenCiphertext, []byte(token)) {
		t.Fatal("the token column contains the plaintext token")
	}
	if _, err := svc.Put(ctx, owner, 1, Input{Threshold: "4"}); !errors.Is(err, ErrPrecondition) {
		t.Fatalf("stale version: %v", err)
	}
}

// TestPutRequiresADeliveryChannelAndMasterKey covers the two setup failures the
// owner must fix instead of a generic server error.
func TestPutRequiresADeliveryChannelAndMasterKey(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	svc, err := NewService(db, Options{MasterKey: bytes.Repeat([]byte{7}, 32)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Put(ctx, newRiskOwner(t, db), 0, Input{Threshold: "3", TelegramEnabled: true}); !errors.Is(err, ErrDeliverySetup) {
		t.Fatalf("enabled without a channel: %v", err)
	}

	unkeyed, err := NewService(db, Options{})
	if err != nil {
		t.Fatal(err)
	}
	token := testToken
	if _, err := unkeyed.Put(ctx, newRiskOwner(t, db), 0, Input{Threshold: "3", ChatID: "@plutus_alerts", Token: &token}); !errors.Is(err, ErrMasterKeyRequired) {
		t.Fatalf("token without a master key: %v", err)
	}
	bad := "not-a-token"
	if _, err := unkeyed.Put(ctx, newRiskOwner(t, db), 0, Input{Threshold: "3", ChatID: "@plutus_alerts", Token: &bad}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("malformed token without a master key: %v", err)
	}
}

// TestAlertConfigAndStoredTokenFallback covers the seal/open round trip and the
// delivery test's fallback to the stored token.
func TestAlertConfigAndStoredTokenFallback(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	var builtToken string
	sender := &captureMessageSender{receipt: notification.Receipt{MessageID: 9, ChatTitle: "Plutus alerts"}}
	svc, err := NewService(db, Options{
		MasterKey: bytes.Repeat([]byte{7}, 32),
		NewSender: func(chatID, token string) (Sender, error) {
			if chatID != "@plutus_alerts" {
				t.Fatalf("sender chat id: %q", chatID)
			}
			builtToken = token
			return sender, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	owner := newRiskOwner(t, db)
	token := testToken
	saved, err := svc.Put(ctx, owner, 0, Input{Threshold: "3.5", TelegramEnabled: true, ChatID: "@plutus_alerts", Token: &token})
	if err != nil {
		t.Fatal(err)
	}

	config, err := svc.AlertConfig(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if !config.Enabled || config.ChatID != "@plutus_alerts" || config.Token != testToken {
		t.Fatalf("alert config: %+v", config)
	}
	if config.Threshold == nil || config.Threshold.Cmp(big.NewRat(7, 2)) != 0 {
		t.Fatalf("threshold: %v", config.Threshold)
	}

	receipt, err := svc.TestTelegram(ctx, owner, TestInput{ChatID: "@plutus_alerts"})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.MessageID != 9 || receipt.ChatTitle != "Plutus alerts" {
		t.Fatalf("receipt: %+v", receipt)
	}
	if builtToken != testToken || sender.token != testToken || sender.chatID != "@plutus_alerts" {
		t.Fatalf("stored token was not used: built=%q sender=%+v", builtToken, sender)
	}

	if _, err := svc.Put(ctx, owner, saved.Version, Input{Threshold: "3.5", TelegramEnabled: false, ChatID: "@plutus_alerts"}); err != nil {
		t.Fatal(err)
	}
	config, err = svc.AlertConfig(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if config.Enabled || config.Token != "" || config.ChatID != "" {
		t.Fatalf("disabled config: %+v", config)
	}
}

// TestAlertConfigDefaultsWithoutARow locks the version-zero default threshold.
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
	if config.Enabled || config.Token != "" || config.ChatID != "" {
		t.Fatalf("default config: %+v", config)
	}
	if config.Threshold == nil || config.Threshold.Cmp(big.NewRat(3, 1)) != 0 {
		t.Fatalf("default threshold: %v", config.Threshold)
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
	saved, err := svc.Put(t.Context(), newRiskOwner(t, db), 0, Input{Threshold: "4", ChatID: "@plutus_alerts"})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Version != 1 || saved.Threshold != "4" || saved.ChatID != "@plutus_alerts" || saved.TokenConfigured {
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
		Threshold: "3", TelegramEnabled: true, ChatID: "@plutus_alerts", Token: &token,
	}); err != nil {
		t.Fatal(err)
	}
	unkeyed, err := NewService(db, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unkeyed.TestTelegram(t.Context(), owner, TestInput{ChatID: "@plutus_alerts"}); !errors.Is(err, ErrMasterKeyUnavailable) {
		t.Fatalf("test without the master key: %v", err)
	}
	if _, err := unkeyed.AlertConfig(t.Context(), owner); !errors.Is(err, ErrMasterKeyUnavailable) {
		t.Fatalf("alert config without the master key: %v", err)
	}
}
