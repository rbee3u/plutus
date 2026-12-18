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
	"github.com/rbee3u/plutus/internal/service/portfolio"
	"github.com/rbee3u/plutus/internal/testsupport/mysqltest"
)

const testToken = "123456:AAH-test-token"

// newRiskOwner creates a user and its initial portfolio because risk_settings
// references users and thresholds reference portfolios.
func newRiskOwner(t *testing.T, db *sql.DB) uuid.UUID {
	t.Helper()
	user, err := auth.NewService(db, time.Hour, 24*time.Hour).CreateUser(t.Context(), "risk-"+uuid.NewString()[:8], "Correct=123456")
	if err != nil {
		t.Fatal(err)
	}
	return user.ID
}

func newRiskPortfolio(t *testing.T, db *sql.DB, owner uuid.UUID, name string) uuid.UUID {
	t.Helper()
	item, err := portfolio.NewService(db).Create(t.Context(), owner, portfolio.CreateInput{Name: name, Timezone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	return item.ID
}

func validThresholdInput() ThresholdInput {
	return ThresholdInput{
		LeverageMedium: "2", LeverageHigh: "3",
		MMRMedium: "0.025", MMRHigh: "0.1",
		LiquidationDistanceMedium: "0.5", LiquidationDistanceHigh: "0.2",
		LoanLTVMedium: "0.7", LoanLTVHigh: "0.8",
	}
}

func thresholdValues(s Thresholds) [8]string {
	return [8]string{
		s.LeverageMedium, s.LeverageHigh,
		s.MMRMedium, s.MMRHigh,
		s.LiquidationDistanceMedium, s.LiquidationDistanceHigh,
		s.LoanLTVMedium, s.LoanLTVHigh,
	}
}

// TestPutThresholdsFirstSaveAndIsolation locks the version-zero contract and
// the portfolio boundary: an absent row is the normal state before the first
// save, and a save on one portfolio leaves every other portfolio alone.
func TestPutThresholdsFirstSaveAndIsolation(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	at := time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC)
	svc, err := NewService(db, Options{Now: func() time.Time { return at }})
	if err != nil {
		t.Fatal(err)
	}
	owner := newRiskOwner(t, db)
	portfolioA := newRiskPortfolio(t, db, owner, "main")
	portfolioB := newRiskPortfolio(t, db, owner, "alt")

	inputA := validThresholdInput()
	inputA.LeverageMedium = "2.5"
	inputA.LeverageHigh = "4"
	inputA.MMRMedium = "0.03"
	inputA.MMRHigh = "0.12"
	inputA.LiquidationDistanceMedium = "0.6"
	inputA.LiquidationDistanceHigh = "0.3"
	inputA.LoanLTVMedium = "0.65"
	inputA.LoanLTVHigh = "0.85"

	saved, err := svc.PutThresholds(ctx, portfolioA, 0, inputA)
	if err != nil {
		t.Fatalf("first threshold save: %v", err)
	}
	wantA := [8]string{"2.5", "4", "0.03", "0.12", "0.6", "0.3", "0.65", "0.85"}
	if thresholdValues(saved) != wantA {
		t.Fatalf("saved thresholds = %v, want %v", thresholdValues(saved), wantA)
	}
	if saved.Version != 1 || saved.UpdatedAt == nil || !saved.UpdatedAt.Equal(at) {
		t.Fatalf("saved metadata = version %d updated %v, want 1 at %v", saved.Version, saved.UpdatedAt, at)
	}

	if _, err := svc.PutThresholds(ctx, portfolioA, 0, validThresholdInput()); !errors.Is(err, ErrThresholdsChanged) {
		t.Fatalf("version zero against an existing row: %v", err)
	}

	other, err := svc.GetThresholds(ctx, portfolioB)
	if err != nil {
		t.Fatalf("read other portfolio: %v", err)
	}
	if thresholdValues(other) != thresholdValues(defaultThresholds()) || other.Version != 0 || other.UpdatedAt != nil {
		t.Fatalf("other portfolio changed: %+v", other)
	}

	inputB := validThresholdInput()
	inputB.LeverageHigh = "5"
	savedB, err := svc.PutThresholds(ctx, portfolioB, 0, inputB)
	if err != nil {
		t.Fatalf("save other portfolio: %v", err)
	}
	if savedB.Version != 1 || savedB.LeverageHigh != "5" {
		t.Fatalf("other portfolio save = %+v", savedB)
	}
	stillA, err := svc.GetThresholds(ctx, portfolioA)
	if err != nil {
		t.Fatal(err)
	}
	if thresholdValues(stillA) != wantA || stillA.Version != 1 {
		t.Fatalf("saving another portfolio changed A: %+v", stillA)
	}

	nextA := inputA
	nextA.LeverageHigh = "4.5"
	updatedA, err := svc.PutThresholds(ctx, portfolioA, 1, nextA)
	if err != nil {
		t.Fatalf("second threshold save: %v", err)
	}
	if updatedA.Version != 2 || updatedA.LeverageHigh != "4.5" {
		t.Fatalf("updated A = %+v", updatedA)
	}
	if _, err := svc.PutThresholds(ctx, portfolioA, 1, inputA); !errors.Is(err, ErrThresholdsChanged) {
		t.Fatalf("stale threshold version: %v", err)
	}
}

// TestPutThresholdsValidates covers the values the owner must fix.
func TestPutThresholdsValidates(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	svc, err := NewService(db, Options{})
	if err != nil {
		t.Fatal(err)
	}
	owner := newRiskOwner(t, db)
	portfolioID := newRiskPortfolio(t, db, owner, "main")

	for _, tc := range []struct {
		name   string
		change func(*ThresholdInput)
		want   error
	}{
		{"leverage order", func(in *ThresholdInput) { in.LeverageMedium = "3"; in.LeverageHigh = "3" }, ErrThresholdOrder},
		{"leverage high below medium", func(in *ThresholdInput) { in.LeverageMedium = "3"; in.LeverageHigh = "2" }, ErrThresholdOrder},
		{"leverage too small", func(in *ThresholdInput) { in.LeverageMedium = "0.01" }, ErrInvalidLeverage},
		{"leverage too many decimals", func(in *ThresholdInput) { in.LeverageHigh = "3.001" }, ErrInvalidLeverage},
		{"mmr order", func(in *ThresholdInput) { in.MMRMedium = "0.1"; in.MMRHigh = "0.1" }, ErrThresholdOrder},
		{"mmr too many decimals", func(in *ThresholdInput) { in.MMRMedium = "0.02501" }, ErrInvalidMMR},
		{"distance order", func(in *ThresholdInput) { in.LiquidationDistanceMedium = "0.2"; in.LiquidationDistanceHigh = "0.5" }, ErrThresholdOrderBelow},
		{"distance equal", func(in *ThresholdInput) { in.LiquidationDistanceMedium = "0.5"; in.LiquidationDistanceHigh = "0.5" }, ErrThresholdOrderBelow},
		{"distance too many decimals", func(in *ThresholdInput) { in.LiquidationDistanceMedium = "0.50001" }, ErrInvalidDistance},
		{"distance too large", func(in *ThresholdInput) { in.LiquidationDistanceHigh = "10.0001" }, ErrInvalidDistance},
		{"ltv order", func(in *ThresholdInput) { in.LoanLTVMedium = "0.9"; in.LoanLTVHigh = "0.7" }, ErrThresholdOrder},
		{"ltv zero", func(in *ThresholdInput) { in.LoanLTVMedium = "0" }, ErrInvalidLoanLTV},
		{"ltv too many decimals", func(in *ThresholdInput) { in.LoanLTVHigh = "0.80001" }, ErrInvalidLoanLTV},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := validThresholdInput()
			tc.change(&in)
			if _, err := svc.PutThresholds(ctx, portfolioID, 0, in); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}

	unchanged, err := svc.GetThresholds(ctx, portfolioID)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Version != 0 || thresholdValues(unchanged) != thresholdValues(defaultThresholds()) {
		t.Fatalf("invalid saves changed the portfolio: %+v", unchanged)
	}
	if _, err := svc.PutThresholds(ctx, portfolioID, 0, validThresholdInput()); err != nil {
		t.Fatalf("valid input: %v", err)
	}
}

// TestPutChannelsFirstSaveAndTokenFallback locks first-save versioning and the
// write-only token contract: an omitted or empty token keeps the stored value.
func TestPutChannelsFirstSaveAndTokenFallback(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	at := time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC)
	svc, err := NewService(db, Options{MasterKey: bytes.Repeat([]byte{7}, 32), Now: func() time.Time { return at }})
	if err != nil {
		t.Fatal(err)
	}
	owner := newRiskOwner(t, db)
	token := testToken

	saved, err := svc.PutChannels(ctx, owner, 0, ChannelsInput{
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_alerts", Token: &token},
	})
	if err != nil {
		t.Fatalf("first channel save: %v", err)
	}
	if saved.Version != 1 || !saved.Critical.Enabled || saved.Critical.ChatID != "@plutus_alerts" ||
		!saved.Critical.TokenConfigured || saved.Critical.TokenSetAt == nil || !saved.Critical.TokenSetAt.Equal(at) {
		t.Fatalf("first channel save returned %+v", saved)
	}
	if saved.Warning.Enabled || saved.Warning.TokenConfigured || saved.Warning.ChatID != "" {
		t.Fatalf("warning channel was not left empty: %+v", saved.Warning)
	}
	if _, err := svc.PutChannels(ctx, owner, 0, ChannelsInput{}); !errors.Is(err, ErrChannelsChanged) {
		t.Fatalf("version zero against an existing row: %v", err)
	}

	if _, err := svc.PutChannels(ctx, owner, 1, ChannelsInput{
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_alerts"},
	}); err != nil {
		t.Fatalf("second channel save: %v", err)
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

	empty := ""
	third, err := svc.PutChannels(ctx, owner, 2, ChannelsInput{
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_alerts", Token: &empty},
	})
	if err != nil {
		t.Fatalf("empty token save: %v", err)
	}
	if third.Version != 3 || !third.Critical.TokenConfigured || third.Critical.TokenSetAt == nil || !third.Critical.TokenSetAt.Equal(at) {
		t.Fatalf("empty token did not keep the stored token: %+v", third.Critical)
	}
	if _, err := svc.PutChannels(ctx, owner, 1, ChannelsInput{}); !errors.Is(err, ErrChannelsChanged) {
		t.Fatalf("stale channel version: %v", err)
	}
}

// TestPutChannelsValidatesDelivery covers the channel checks and the master-key
// failure that still lets messages without a new token save.
func TestPutChannelsValidatesDelivery(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	svc, err := NewService(db, Options{MasterKey: bytes.Repeat([]byte{7}, 32)})
	if err != nil {
		t.Fatal(err)
	}
	owner := newRiskOwner(t, db)
	badToken := "not-a-token"
	for _, tc := range []struct {
		name string
		in   ChannelsInput
		want error
	}{
		{"critical without delivery", ChannelsInput{Critical: ChannelInput{Enabled: true}}, ErrDeliverySetup},
		{"warning without delivery", ChannelsInput{Warning: ChannelInput{Enabled: true, ChatID: "@plutus_warn"}}, ErrDeliverySetup},
		{"bad chat id", ChannelsInput{Critical: ChannelInput{ChatID: "not a chat"}}, ErrInvalidChatID},
		{"bad token", ChannelsInput{Critical: ChannelInput{Enabled: true, ChatID: "@plutus_alerts", Token: &badToken}}, ErrInvalidToken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.PutChannels(ctx, owner, 0, tc.in); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
	if unchanged, err := svc.GetChannels(ctx, owner); err != nil || unchanged.Version != 0 || unchanged.Critical.Enabled {
		t.Fatalf("invalid saves changed channels: %+v %v", unchanged, err)
	}
	if _, err := svc.PutChannels(ctx, owner, 0, ChannelsInput{}); err != nil {
		t.Fatalf("valid channel input: %v", err)
	}

	unkeyed, err := NewService(db, Options{})
	if err != nil {
		t.Fatal(err)
	}
	token := testToken
	if _, err := unkeyed.PutChannels(ctx, newRiskOwner(t, db), 0, ChannelsInput{
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_alerts", Token: &token},
	}); !errors.Is(err, ErrMasterKeyRequired) {
		t.Fatalf("token without a master key: %v", err)
	}
	if _, err := unkeyed.PutChannels(ctx, newRiskOwner(t, db), 0, ChannelsInput{
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_alerts", Token: &badToken},
	}); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("malformed token without a master key: %v", err)
	}
}

// TestPutChannelsSavesWithoutMasterKey keeps channel fields usable when token
// writes are unavailable.
func TestPutChannelsSavesWithoutMasterKey(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	svc, err := NewService(db, Options{})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := svc.PutChannels(ctx, newRiskOwner(t, db), 0, ChannelsInput{
		Critical: ChannelInput{ChatID: "@plutus_alerts"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Version != 1 || saved.Critical.ChatID != "@plutus_alerts" ||
		saved.Critical.TokenConfigured || saved.Critical.Enabled {
		t.Fatalf("unkeyed save: %+v", saved)
	}
}

// TestAlertConfigUsesPortfolioThresholdsAndUserChannels covers the shared
// delivery configuration and the per-portfolio policy together.
func TestAlertConfigUsesPortfolioThresholdsAndUserChannels(t *testing.T) {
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
	portfolioA := newRiskPortfolio(t, db, owner, "main")
	portfolioB := newRiskPortfolio(t, db, owner, "alt")
	thresholdsA := validThresholdInput()
	thresholdsA.LeverageHigh = "3.5"
	if _, err := svc.PutThresholds(ctx, portfolioA, 0, thresholdsA); err != nil {
		t.Fatalf("threshold save: %v", err)
	}
	token := testToken
	savedChannels, err := svc.PutChannels(ctx, owner, 0, ChannelsInput{
		Warning:  ChannelInput{Enabled: true, ChatID: "@plutus_warn", Token: &token},
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_critical", Token: &token},
	})
	if err != nil {
		t.Fatal(err)
	}

	configA, err := svc.AlertConfig(ctx, owner, portfolioA)
	if err != nil {
		t.Fatal(err)
	}
	if policy := configA.Policy.RealLeverage.High; policy == nil || policy.Cmp(big.NewRat(7, 2)) != 0 {
		t.Fatalf("portfolio A high leverage threshold: %v", policy)
	}
	if !configA.Warning.Active() || configA.Warning.ChatID != "@plutus_warn" || configA.Warning.Token != testToken {
		t.Fatalf("warning config: %+v", configA.Warning)
	}
	if !configA.Critical.Active() || configA.Critical.ChatID != "@plutus_critical" || configA.Critical.Token != testToken {
		t.Fatalf("critical config: %+v", configA.Critical)
	}

	configB, err := svc.AlertConfig(ctx, owner, portfolioB)
	if err != nil {
		t.Fatal(err)
	}
	if policy := configB.Policy.RealLeverage.High; policy == nil || policy.Cmp(big.NewRat(3, 1)) != 0 {
		t.Fatalf("portfolio B high leverage threshold: %v", policy)
	}
	if !configB.Warning.Active() || !configB.Critical.Active() {
		t.Fatalf("portfolio B lost the user channels: %+v", configB)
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
	if _, err := svc.PutChannels(ctx, owner, savedChannels.Version, ChannelsInput{
		Warning:  ChannelInput{Enabled: false, ChatID: "@plutus_warn"},
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_critical"},
	}); err != nil {
		t.Fatal(err)
	}
	configA, err = svc.AlertConfig(ctx, owner, portfolioA)
	if err != nil {
		t.Fatal(err)
	}
	if configA.Warning.Active() || configA.Warning.Token != "" || configA.Warning.ChatID != "" {
		t.Fatalf("disabled warning config: %+v", configA.Warning)
	}
	if !configA.Critical.Active() {
		t.Fatalf("critical channel stopped with the warning channel: %+v", configA.Critical)
	}
}

// TestAlertConfigDefaultsWithoutARow locks the documented defaults.
func TestAlertConfigDefaultsWithoutARow(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	svc, err := NewService(db, Options{})
	if err != nil {
		t.Fatal(err)
	}
	owner := newRiskOwner(t, db)
	portfolioID := newRiskPortfolio(t, db, owner, "main")
	config, err := svc.AlertConfig(t.Context(), owner, portfolioID)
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
	if config.Policy.LiquidationDistance.Medium.Cmp(big.NewRat(1, 2)) != 0 || config.Policy.LiquidationDistance.High.Cmp(big.NewRat(1, 5)) != 0 {
		t.Fatalf("default distance policy: %+v", config.Policy.LiquidationDistance)
	}
	if config.Policy.LoanLTV.Medium.Cmp(big.NewRat(7, 10)) != 0 || config.Policy.LoanLTV.High.Cmp(big.NewRat(4, 5)) != 0 {
		t.Fatalf("default loan ltv policy: %+v", config.Policy.LoanLTV)
	}
}

// TestAlertConfigKeepsReadableChannelWhenAnotherTokenFails preserves the
// per-channel isolation: a damaged warning token must not drop the critical
// channel.
func TestAlertConfigKeepsReadableChannelWhenAnotherTokenFails(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	svc, err := NewService(db, Options{MasterKey: bytes.Repeat([]byte{7}, 32)})
	if err != nil {
		t.Fatal(err)
	}
	owner := newRiskOwner(t, db)
	portfolioID := newRiskPortfolio(t, db, owner, "main")
	token := testToken
	if _, err := svc.PutChannels(ctx, owner, 0, ChannelsInput{
		Warning:  ChannelInput{Enabled: true, ChatID: "@plutus_warn", Token: &token},
		Critical: ChannelInput{Enabled: true, ChatID: "@plutus_critical", Token: &token},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE risk_settings SET warning_telegram_token_ciphertext = ? WHERE user_id = ?`, []byte("damaged"), owner[:]); err != nil {
		t.Fatal(err)
	}
	config, err := svc.AlertConfig(ctx, owner, portfolioID)
	if err == nil {
		t.Fatal("damaged warning token did not fail")
	}
	if config.Warning.Active() {
		t.Fatalf("damaged warning token stayed active: %+v", config.Warning)
	}
	if !config.Critical.Active() {
		t.Fatalf("critical channel stopped with the warning token: %+v", config.Critical)
	}
}

// TestStoredTokenNeedsMasterKeyToRead keeps a write failure distinct from a
// stored token that cannot be opened.
func TestStoredTokenNeedsMasterKeyToRead(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	owner := newRiskOwner(t, db)
	portfolioID := newRiskPortfolio(t, db, owner, "main")
	keyed, err := NewService(db, Options{MasterKey: bytes.Repeat([]byte{7}, 32)})
	if err != nil {
		t.Fatal(err)
	}
	token := testToken
	if _, err := keyed.PutChannels(t.Context(), owner, 0, ChannelsInput{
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
	if _, err := unkeyed.AlertConfig(t.Context(), owner, portfolioID); !errors.Is(err, ErrMasterKeyUnavailable) {
		t.Fatalf("alert config without the master key: %v", err)
	}
}
