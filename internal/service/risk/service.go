// Package risk owns the portfolio risk thresholds and the per-user Telegram
// delivery settings behind Risk > Config. Each portfolio has two thresholds
// per metric; the owner has one independent channel per alert level. Bot
// tokens are write-only and sealed with the instance master key, so plaintext
// never reaches SQL, logs, or an API response.
package risk

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/infra/mysql"
	"github.com/rbee3u/plutus/internal/infra/mysql/sqlcgen"
	"github.com/rbee3u/plutus/internal/infra/secret"
	"github.com/rbee3u/plutus/internal/service/notification"
	"github.com/rbee3u/plutus/internal/shared/apperr"
	"github.com/rbee3u/plutus/internal/shared/decimal"
	sharedrisk "github.com/rbee3u/plutus/internal/shared/risk"
)

// Defaults apply until the owner saves a value.
const (
	DefaultLeverageMedium            = "2"
	DefaultLeverageHigh              = "3"
	DefaultMMRMedium                 = "0.025"
	DefaultMMRHigh                   = "0.1"
	DefaultLiquidationDistanceMedium = "0.5"
	DefaultLiquidationDistanceHigh   = "0.2"
	DefaultLoanLTVMedium             = "0.7"
	DefaultLoanLTVHigh               = "0.8"
)

// tokenPurpose binds the sealed bot token to this use.
const tokenPurpose = "risk.telegram.token"

// AlertType selects one delivery channel.
type AlertType string

const (
	AlertWarning  AlertType = "WARNING"
	AlertCritical AlertType = "CRITICAL"
)

// testMessages are the bodies of the per-channel delivery tests.
var testMessages = map[AlertType]string{
	AlertWarning:  "Plutus risk alert test.\n\nThis message confirms this channel can deliver WARNING alerts.",
	AlertCritical: "Plutus risk alert test.\n\nThis message confirms this channel can deliver CRITICAL alerts.",
}

// Errors returned to the transport. Each names what the owner must fix.
var (
	ErrThresholdsChanged   = apperr.Precondition("These thresholds changed elsewhere. Reload the latest values before saving.")
	ErrChannelsChanged     = apperr.Precondition("These alert channels changed elsewhere. Reload the latest values before saving.")
	ErrInvalidLeverage     = apperr.Invalid("Enter 0.1 to 100 with up to 2 decimals.")
	ErrInvalidMMR          = apperr.Invalid("Enter 0.0001 to 10 with up to 4 decimals.")
	ErrInvalidDistance     = apperr.Invalid("Enter 0.0001 to 10 with up to 4 decimals.")
	ErrInvalidLoanLTV      = apperr.Invalid("Enter 0.0001 to 10 with up to 4 decimals.")
	ErrThresholdOrder      = apperr.Invalid("The medium threshold must be below the high threshold.")
	ErrThresholdOrderBelow = apperr.Invalid("The medium threshold must be above the high threshold.")
	ErrInvalidChatID       = apperr.Invalid("Enter a numeric chat ID or an @username.")
	ErrInvalidAlertType    = apperr.Invalid("Alert type must be warning or critical.")
	ErrInvalidToken        = apperr.Invalid("Enter the Telegram bot token from BotFather in the form id:secret.")
	ErrDeliverySetup       = apperr.Unprocessable("Telegram alerts need a bot token and a chat ID.")
	ErrMasterKeyRequired   = apperr.Unavailable("The instance master key is required to store the bot token. Clear the token to save the other settings.")
	// ErrMasterKeyUnavailable reports a stored token that cannot be opened
	// without the master key; unlike a write, clearing the token is not a fix.
	ErrMasterKeyUnavailable = apperr.Unavailable("The instance master key is required to read the stored bot token.")
)

// Channel is one delivery configuration as the API presents it.
type Channel struct {
	Enabled         bool
	ChatID          string
	TokenConfigured bool
	TokenSetAt      *time.Time
}

// Thresholds is one portfolio's risk thresholds as the API presents them.
type Thresholds struct {
	LeverageMedium            string
	LeverageHigh              string
	MMRMedium                 string
	MMRHigh                   string
	LiquidationDistanceMedium string
	LiquidationDistanceHigh   string
	LoanLTVMedium             string
	LoanLTVHigh               string
	Version                   uint64
	UpdatedAt                 *time.Time
}

// Policy parses the saved thresholds into the shared risk policy.
func (s Thresholds) Policy() (sharedrisk.Policy, error) {
	return parseThresholdInput(ThresholdInput{
		LeverageMedium:            s.LeverageMedium,
		LeverageHigh:              s.LeverageHigh,
		MMRMedium:                 s.MMRMedium,
		MMRHigh:                   s.MMRHigh,
		LiquidationDistanceMedium: s.LiquidationDistanceMedium,
		LiquidationDistanceHigh:   s.LiquidationDistanceHigh,
		LoanLTVMedium:             s.LoanLTVMedium,
		LoanLTVHigh:               s.LoanLTVHigh,
	})
}

// ThresholdInput is one portfolio's threshold save.
type ThresholdInput struct {
	LeverageMedium            string
	LeverageHigh              string
	MMRMedium                 string
	MMRHigh                   string
	LiquidationDistanceMedium string
	LiquidationDistanceHigh   string
	LoanLTVMedium             string
	LoanLTVHigh               string
}

// ChannelInput is one save's delivery settings. A nil Token keeps the stored token.
type ChannelInput struct {
	Enabled bool
	ChatID  string
	Token   *string
}

// ChannelsInput is one user's alert-channel save.
type ChannelsInput struct {
	Warning  ChannelInput
	Critical ChannelInput
}

// ChannelSettings is one user's alert-channel configuration as the API presents it.
type ChannelSettings struct {
	Warning   Channel
	Critical  Channel
	Version   uint64
	UpdatedAt *time.Time
}

// TestInput is one delivery test. An empty Token uses the stored token.
type TestInput struct {
	AlertType AlertType
	ChatID    string
	Token     *string
}

// Sender delivers one message with explicit credentials and reports who accepted it.
type Sender interface {
	SendMessage(ctx context.Context, botToken, chatID, text string) (notification.Receipt, error)
}

// SenderFactory builds one sender for a delivery test. Tests replace it to
// capture the message and receipt instead of calling Telegram.
type SenderFactory func(chatID, token string) (Sender, error)

// Options configures the service.
type Options struct {
	MasterKey []byte
	Proxy     *url.URL
	Now       func() time.Time
	NewSender SenderFactory
}

// Service reads and writes risk settings.
type Service struct {
	db        *sql.DB
	box       *secret.Box
	newSender SenderFactory
	now       func() time.Time
}

// NewService constructs the service. A missing master key disables token writes.
func NewService(db *sql.DB, opts Options) (*Service, error) {
	s := &Service{db: db, now: opts.Now}
	if s.now == nil {
		s.now = time.Now
	}
	if len(opts.MasterKey) > 0 {
		box, err := secret.NewBox(opts.MasterKey)
		if err != nil {
			return nil, err
		}
		s.box = box
	}
	s.newSender = opts.NewSender
	if s.newSender == nil {
		s.newSender = func(chatID, token string) (Sender, error) {
			return notification.NewTelegramSender(notification.TelegramOptions{BotToken: token, ChatID: chatID, ProxyURL: opts.Proxy})
		}
	}
	return s, nil
}

// GetThresholds returns the portfolio's saved thresholds, or the defaults when
// nothing is saved yet.
func (s *Service) GetThresholds(ctx context.Context, portfolioID uuid.UUID) (Thresholds, error) {
	row, err := mysql.Queries(ctx, s.db).GetPortfolioRiskThresholds(ctx, portfolioID[:])
	if errors.Is(err, sql.ErrNoRows) {
		return defaultThresholds(), nil
	}
	if err != nil {
		return Thresholds{}, err
	}
	return thresholdsOf(row), nil
}

// PutThresholds stores one portfolio's thresholds at the expected edit version.
// Version zero expects no saved row for this portfolio.
func (s *Service) PutThresholds(ctx context.Context, portfolioID uuid.UUID, version uint64, in ThresholdInput) (Thresholds, error) {
	policy, err := parseThresholdInput(in)
	if err != nil {
		return Thresholds{}, err
	}
	now := s.now().UTC()
	if version == 0 {
		err = mysql.Queries(ctx, s.db).InsertPortfolioRiskThresholds(ctx, sqlcgen.InsertPortfolioRiskThresholdsParams{
			PortfolioID:                        portfolioID[:],
			LeverageMediumThreshold:            canonical(policy.RealLeverage.Medium),
			LeverageHighThreshold:              canonical(policy.RealLeverage.High),
			MmrMediumThreshold:                 canonical(policy.MaintenanceMarginRatio.Medium),
			MmrHighThreshold:                   canonical(policy.MaintenanceMarginRatio.High),
			LiquidationDistanceMediumThreshold: canonical(policy.LiquidationDistance.Medium),
			LiquidationDistanceHighThreshold:   canonical(policy.LiquidationDistance.High),
			LtvMediumThreshold:                 canonical(policy.LoanLTV.Medium),
			LtvHighThreshold:                   canonical(policy.LoanLTV.High),
			Version:                            1,
			CreatedAt:                          now,
			UpdatedAt:                          now,
		})
		if mysql.IsDuplicate(err) {
			return Thresholds{}, ErrThresholdsChanged
		}
		if err != nil {
			return Thresholds{}, err
		}
		return s.GetThresholds(ctx, portfolioID)
	}
	n, err := mysql.Queries(ctx, s.db).UpdatePortfolioRiskThresholds(ctx, sqlcgen.UpdatePortfolioRiskThresholdsParams{
		LeverageMediumThreshold:            canonical(policy.RealLeverage.Medium),
		LeverageHighThreshold:              canonical(policy.RealLeverage.High),
		MmrMediumThreshold:                 canonical(policy.MaintenanceMarginRatio.Medium),
		MmrHighThreshold:                   canonical(policy.MaintenanceMarginRatio.High),
		LiquidationDistanceMediumThreshold: canonical(policy.LiquidationDistance.Medium),
		LiquidationDistanceHighThreshold:   canonical(policy.LiquidationDistance.High),
		LtvMediumThreshold:                 canonical(policy.LoanLTV.Medium),
		LtvHighThreshold:                   canonical(policy.LoanLTV.High),
		UpdatedAt:                          now,
		PortfolioID:                        portfolioID[:],
		Version:                            version,
	})
	if err != nil {
		return Thresholds{}, err
	}
	if n == 0 {
		return Thresholds{}, ErrThresholdsChanged
	}
	return s.GetThresholds(ctx, portfolioID)
}

// GetChannels returns the owner's saved alert channels, or the disabled
// defaults when nothing is saved yet.
func (s *Service) GetChannels(ctx context.Context, userID uuid.UUID) (ChannelSettings, error) {
	row, err := mysql.Queries(ctx, s.db).GetRiskSettings(ctx, userID[:])
	if errors.Is(err, sql.ErrNoRows) {
		return ChannelSettings{}, nil
	}
	if err != nil {
		return ChannelSettings{}, err
	}
	return channelSettingsOf(row), nil
}

// PutChannels stores the owner's alert channels at the expected edit version.
// Version zero expects no saved row for this owner.
func (s *Service) PutChannels(ctx context.Context, userID uuid.UUID, version uint64, in ChannelsInput) (ChannelSettings, error) {
	warningChatID := strings.TrimSpace(in.Warning.ChatID)
	if warningChatID != "" && !validChatID(warningChatID) {
		return ChannelSettings{}, ErrInvalidChatID
	}
	criticalChatID := strings.TrimSpace(in.Critical.ChatID)
	if criticalChatID != "" && !validChatID(criticalChatID) {
		return ChannelSettings{}, ErrInvalidChatID
	}
	// A missing row is the expected state at version zero, so the first save
	// continues with the zero value row instead of failing the request.
	current, err := s.row(ctx, userID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ChannelSettings{}, err
	}
	if currentVersion(current) != version {
		return ChannelSettings{}, ErrChannelsChanged
	}
	now := s.now().UTC()
	warningToken, err := s.sealedToken(userID, in.Warning.Token, warningTokenOf(current), now)
	if err != nil {
		return ChannelSettings{}, err
	}
	criticalToken, err := s.sealedToken(userID, in.Critical.Token, criticalTokenOf(current), now)
	if err != nil {
		return ChannelSettings{}, err
	}
	if in.Warning.Enabled && (warningChatID == "" || len(warningToken.ciphertext) == 0) {
		return ChannelSettings{}, ErrDeliverySetup
	}
	if in.Critical.Enabled && (criticalChatID == "" || len(criticalToken.ciphertext) == 0) {
		return ChannelSettings{}, ErrDeliverySetup
	}
	if version == 0 {
		err = mysql.Queries(ctx, s.db).InsertRiskSettings(ctx, sqlcgen.InsertRiskSettingsParams{
			UserID:                 userID[:],
			WarningTelegramEnabled: in.Warning.Enabled, WarningTelegramChatID: nullString(warningChatID),
			WarningTelegramTokenCiphertext: warningToken.ciphertext, WarningTelegramTokenNonce: warningToken.nonce,
			WarningTelegramTokenKeyVersion: warningToken.keyVersion, WarningTelegramTokenSetAt: warningToken.setAt,
			CriticalTelegramEnabled: in.Critical.Enabled, CriticalTelegramChatID: nullString(criticalChatID),
			CriticalTelegramTokenCiphertext: criticalToken.ciphertext, CriticalTelegramTokenNonce: criticalToken.nonce,
			CriticalTelegramTokenKeyVersion: criticalToken.keyVersion, CriticalTelegramTokenSetAt: criticalToken.setAt,
			Version: 1, CreatedAt: now, UpdatedAt: now,
		})
		if mysql.IsDuplicate(err) {
			return ChannelSettings{}, ErrChannelsChanged
		}
		if err != nil {
			return ChannelSettings{}, err
		}
		return s.GetChannels(ctx, userID)
	}
	n, err := mysql.Queries(ctx, s.db).UpdateRiskSettings(ctx, sqlcgen.UpdateRiskSettingsParams{
		WarningTelegramEnabled: in.Warning.Enabled, WarningTelegramChatID: nullString(warningChatID),
		WarningTelegramTokenCiphertext: warningToken.ciphertext, WarningTelegramTokenNonce: warningToken.nonce,
		WarningTelegramTokenKeyVersion: warningToken.keyVersion, WarningTelegramTokenSetAt: warningToken.setAt,
		CriticalTelegramEnabled: in.Critical.Enabled, CriticalTelegramChatID: nullString(criticalChatID),
		CriticalTelegramTokenCiphertext: criticalToken.ciphertext, CriticalTelegramTokenNonce: criticalToken.nonce,
		CriticalTelegramTokenKeyVersion: criticalToken.keyVersion, CriticalTelegramTokenSetAt: criticalToken.setAt,
		UpdatedAt: now, UserID: userID[:], Version: version,
	})
	if err != nil {
		return ChannelSettings{}, err
	}
	if n == 0 {
		return ChannelSettings{}, ErrChannelsChanged
	}
	return s.GetChannels(ctx, userID)
}

// AlertConfig supplies one portfolio's policy and the owner's delivery
// configuration to the notifier.
func (s *Service) AlertConfig(ctx context.Context, userID, portfolioID uuid.UUID) (notification.AlertConfig, error) {
	thresholds, err := s.GetThresholds(ctx, portfolioID)
	if err != nil {
		return notification.AlertConfig{}, err
	}
	policy, err := thresholds.Policy()
	if err != nil {
		return notification.AlertConfig{}, err
	}
	config := notification.AlertConfig{Policy: policy}
	row, err := s.row(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return config, nil
	}
	if err != nil {
		return notification.AlertConfig{}, err
	}
	var channelErrors []error
	if row.WarningTelegramEnabled {
		token, err := s.openToken(userID, warningTokenOf(row))
		if err != nil {
			channelErrors = append(channelErrors, fmt.Errorf("warning channel: %w", err))
		} else {
			config.Warning = notification.Delivery{Enabled: true, ChatID: row.WarningTelegramChatID.String, Token: token}
		}
	}
	if row.CriticalTelegramEnabled {
		token, err := s.openToken(userID, criticalTokenOf(row))
		if err != nil {
			channelErrors = append(channelErrors, fmt.Errorf("critical channel: %w", err))
		} else {
			config.Critical = notification.Delivery{Enabled: true, ChatID: row.CriticalTelegramChatID.String, Token: token}
		}
	}
	return config, errors.Join(channelErrors...)
}

// TestTelegram sends one real message with the form's values, falling back to
// the selected channel's stored token when the form leaves the token untouched.
// It saves nothing.
func (s *Service) TestTelegram(ctx context.Context, userID uuid.UUID, in TestInput) (notification.Receipt, error) {
	if in.AlertType != AlertWarning && in.AlertType != AlertCritical {
		return notification.Receipt{}, ErrInvalidAlertType
	}
	chatID := strings.TrimSpace(in.ChatID)
	if !validChatID(chatID) {
		return notification.Receipt{}, ErrInvalidChatID
	}
	var token string
	if in.Token == nil {
		row, err := s.row(ctx, userID)
		if errors.Is(err, sql.ErrNoRows) {
			return notification.Receipt{}, ErrDeliverySetup
		}
		if err != nil {
			return notification.Receipt{}, err
		}
		columns := warningTokenOf(row)
		if in.AlertType == AlertCritical {
			columns = criticalTokenOf(row)
		}
		token, err = s.openToken(userID, columns)
		if err != nil {
			return notification.Receipt{}, err
		}
	} else {
		token = strings.TrimSpace(*in.Token)
		if !validToken(token) {
			return notification.Receipt{}, ErrInvalidToken
		}
	}
	sender, err := s.newSender(chatID, token)
	if err != nil {
		return notification.Receipt{}, ErrDeliverySetup
	}
	receipt, err := sender.SendMessage(ctx, token, chatID, testMessages[in.AlertType])
	if err != nil {
		return notification.Receipt{}, apperr.Unprocessable(err.Error())
	}
	if receipt.ChatTitle == "" {
		// A private chat may expose no title or username; name the configured
		// chat so the browser can still report where the test arrived.
		receipt.ChatTitle = chatID
	}
	receipt.SentAt = s.now().UTC()
	return receipt, nil
}

// tokenColumns groups the four sealed-token columns of one channel.
type tokenColumns struct {
	ciphertext []byte
	nonce      []byte
	keyVersion sql.NullInt16
	setAt      sql.NullTime
}

func warningTokenOf(row sqlcgen.GetRiskSettingsRow) tokenColumns {
	return tokenColumns{
		ciphertext: row.WarningTelegramTokenCiphertext,
		nonce:      row.WarningTelegramTokenNonce,
		keyVersion: row.WarningTelegramTokenKeyVersion,
		setAt:      row.WarningTelegramTokenSetAt,
	}
}

func criticalTokenOf(row sqlcgen.GetRiskSettingsRow) tokenColumns {
	return tokenColumns{
		ciphertext: row.CriticalTelegramTokenCiphertext,
		nonce:      row.CriticalTelegramTokenNonce,
		keyVersion: row.CriticalTelegramTokenKeyVersion,
		setAt:      row.CriticalTelegramTokenSetAt,
	}
}

// row loads the stored row, leaving sql.ErrNoRows to the caller.
func (s *Service) row(ctx context.Context, userID uuid.UUID) (sqlcgen.GetRiskSettingsRow, error) {
	return mysql.Queries(ctx, s.db).GetRiskSettings(ctx, userID[:])
}

func (s *Service) sealedToken(userID uuid.UUID, token *string, current tokenColumns, now time.Time) (tokenColumns, error) {
	if token == nil {
		return current, nil
	}
	value := strings.TrimSpace(*token)
	if value == "" {
		// The configuration API treats an explicit empty token as unchanged,
		// matching its documented write-only contract.
		return current, nil
	}
	if !validToken(value) {
		return tokenColumns{}, ErrInvalidToken
	}
	if s.box == nil {
		return tokenColumns{}, ErrMasterKeyRequired
	}
	keyVersion := secret.CurrentKeyVersion()
	if keyVersion == 0 || keyVersion > math.MaxInt16 {
		return tokenColumns{}, errors.New("secret key version exceeds the SQL driver representation")
	}
	ciphertext, nonce, err := s.box.SealToken(userID, tokenPurpose, keyVersion, value)
	if err != nil {
		return tokenColumns{}, err
	}
	return tokenColumns{
		ciphertext: ciphertext,
		nonce:      nonce,
		keyVersion: sql.NullInt16{Int16: int16(keyVersion), Valid: true},
		setAt:      sql.NullTime{Time: now, Valid: true},
	}, nil
}

func (s *Service) openToken(userID uuid.UUID, columns tokenColumns) (string, error) {
	if len(columns.ciphertext) == 0 || !columns.keyVersion.Valid || columns.keyVersion.Int16 <= 0 {
		return "", ErrDeliverySetup
	}
	if s.box == nil {
		return "", ErrMasterKeyUnavailable
	}
	return s.box.OpenToken(userID, tokenPurpose, uint16(columns.keyVersion.Int16), columns.ciphertext, columns.nonce)
}

func defaultThresholds() Thresholds {
	return Thresholds{
		LeverageMedium:            DefaultLeverageMedium,
		LeverageHigh:              DefaultLeverageHigh,
		MMRMedium:                 DefaultMMRMedium,
		MMRHigh:                   DefaultMMRHigh,
		LiquidationDistanceMedium: DefaultLiquidationDistanceMedium,
		LiquidationDistanceHigh:   DefaultLiquidationDistanceHigh,
		LoanLTVMedium:             DefaultLoanLTVMedium,
		LoanLTVHigh:               DefaultLoanLTVHigh,
	}
}

func thresholdsOf(row sqlcgen.PortfolioRiskThreshold) Thresholds {
	out := Thresholds{
		LeverageMedium:            compactDecimal(row.LeverageMediumThreshold),
		LeverageHigh:              compactDecimal(row.LeverageHighThreshold),
		MMRMedium:                 compactDecimal(row.MmrMediumThreshold),
		MMRHigh:                   compactDecimal(row.MmrHighThreshold),
		LiquidationDistanceMedium: compactDecimal(row.LiquidationDistanceMediumThreshold),
		LiquidationDistanceHigh:   compactDecimal(row.LiquidationDistanceHighThreshold),
		LoanLTVMedium:             compactDecimal(row.LtvMediumThreshold),
		LoanLTVHigh:               compactDecimal(row.LtvHighThreshold),
		Version:                   row.Version,
	}
	if !row.UpdatedAt.IsZero() {
		at := row.UpdatedAt.UTC()
		out.UpdatedAt = &at
	}
	return out
}

func channelSettingsOf(row sqlcgen.GetRiskSettingsRow) ChannelSettings {
	out := ChannelSettings{
		Warning: Channel{
			Enabled:         row.WarningTelegramEnabled,
			ChatID:          row.WarningTelegramChatID.String,
			TokenConfigured: len(row.WarningTelegramTokenCiphertext) > 0,
		},
		Critical: Channel{
			Enabled:         row.CriticalTelegramEnabled,
			ChatID:          row.CriticalTelegramChatID.String,
			TokenConfigured: len(row.CriticalTelegramTokenCiphertext) > 0,
		},
		Version: row.Version,
	}
	if row.WarningTelegramTokenSetAt.Valid {
		at := row.WarningTelegramTokenSetAt.Time.UTC()
		out.Warning.TokenSetAt = &at
	}
	if row.CriticalTelegramTokenSetAt.Valid {
		at := row.CriticalTelegramTokenSetAt.Time.UTC()
		out.Critical.TokenSetAt = &at
	}
	if !row.UpdatedAt.IsZero() {
		at := row.UpdatedAt.UTC()
		out.UpdatedAt = &at
	}
	return out
}

func currentVersion(row sqlcgen.GetRiskSettingsRow) uint64 {
	if row.UserID == nil {
		return 0
	}
	return row.Version
}

func parseThresholdInput(in ThresholdInput) (sharedrisk.Policy, error) {
	leverageMedium, err := parseLeverageThreshold(in.LeverageMedium)
	if err != nil {
		return sharedrisk.Policy{}, err
	}
	leverageHigh, err := parseLeverageThreshold(in.LeverageHigh)
	if err != nil {
		return sharedrisk.Policy{}, err
	}
	mmrMedium, err := parseRateThreshold(in.MMRMedium, ErrInvalidMMR)
	if err != nil {
		return sharedrisk.Policy{}, err
	}
	mmrHigh, err := parseRateThreshold(in.MMRHigh, ErrInvalidMMR)
	if err != nil {
		return sharedrisk.Policy{}, err
	}
	distanceMedium, err := parseRateThreshold(in.LiquidationDistanceMedium, ErrInvalidDistance)
	if err != nil {
		return sharedrisk.Policy{}, err
	}
	distanceHigh, err := parseRateThreshold(in.LiquidationDistanceHigh, ErrInvalidDistance)
	if err != nil {
		return sharedrisk.Policy{}, err
	}
	ltvMedium, err := parseRateThreshold(in.LoanLTVMedium, ErrInvalidLoanLTV)
	if err != nil {
		return sharedrisk.Policy{}, err
	}
	ltvHigh, err := parseRateThreshold(in.LoanLTVHigh, ErrInvalidLoanLTV)
	if err != nil {
		return sharedrisk.Policy{}, err
	}
	policy := sharedrisk.Policy{
		RealLeverage:           sharedrisk.Limits{Medium: leverageMedium, High: leverageHigh},
		MaintenanceMarginRatio: sharedrisk.Limits{Medium: mmrMedium, High: mmrHigh},
		LiquidationDistance:    sharedrisk.Limits{Medium: distanceMedium, High: distanceHigh},
		LoanLTV:                sharedrisk.Limits{Medium: ltvMedium, High: ltvHigh},
	}
	if err := validatePolicy(policy); err != nil {
		return sharedrisk.Policy{}, err
	}
	return policy, nil
}

func nullString(value string) sql.NullString {
	return sql.NullString{String: value, Valid: value != ""}
}

func compactDecimal(value string) string {
	if compact := decimal.Compact(value); compact != "" {
		return compact
	}
	return value
}

func canonical(value *big.Rat) string { return decimal.Format(value) }

// thresholdPattern is the only accepted threshold shape.
var thresholdPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

// parseLeverageThreshold accepts 0.1 through 100 with at most two fractional digits.
func parseLeverageThreshold(value string) (*big.Rat, error) {
	return parseBounded(value, 2, big.NewRat(1, 10), big.NewRat(100, 1), ErrInvalidLeverage)
}

// parseRateThreshold accepts a ratio from 0.0001 through 10 with at most four
// fractional digits. MMR, liquidation distance, and loan LTV share the bounds
// but keep distinct errors so a message names the metric the owner must fix.
func parseRateThreshold(value string, invalid error) (*big.Rat, error) {
	return parseBounded(value, 4, big.NewRat(1, 10000), big.NewRat(10, 1), invalid)
}

// validatePolicy enforces the two threshold directions once, so a saved row and
// a parsed policy cannot disagree: rising metrics need a strictly lower medium
// threshold, and liquidation distance needs a strictly higher one.
func validatePolicy(policy sharedrisk.Policy) error {
	if !orderedLimits(policy.RealLeverage) || !orderedLimits(policy.MaintenanceMarginRatio) || !orderedLimits(policy.LoanLTV) {
		return ErrThresholdOrder
	}
	if !invertedLimits(policy.LiquidationDistance) {
		return ErrThresholdOrderBelow
	}
	return nil
}

func orderedLimits(limits sharedrisk.Limits) bool {
	return limits.Medium != nil && limits.High != nil && limits.Medium.Cmp(limits.High) < 0
}

func invertedLimits(limits sharedrisk.Limits) bool {
	return limits.Medium != nil && limits.High != nil && limits.Medium.Cmp(limits.High) > 0
}

func parseBounded(value string, digits int, min, max *big.Rat, invalid error) (*big.Rat, error) {
	trimmed := strings.TrimSpace(value)
	if !thresholdPattern.MatchString(trimmed) {
		return nil, invalid
	}
	ratio, ok := decimal.Parse(trimmed)
	if !ok || ratio.Cmp(min) < 0 || ratio.Cmp(max) > 0 {
		return nil, invalid
	}
	if !new(big.Rat).Mul(ratio, new(big.Rat).SetInt(pow10(digits))).IsInt() {
		return nil, invalid
	}
	return ratio, nil
}

func pow10(digits int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
}

// validChatID accepts a numeric ID or an @username.
func validChatID(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	if strings.HasPrefix(value, "@") {
		handle := value[1:]
		if len(handle) < 5 || len(handle) > 32 {
			return false
		}
		for i, r := range handle {
			letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
			digit := r >= '0' && r <= '9'
			if i == 0 && !letter {
				return false
			}
			if !letter && !digit && r != '_' {
				return false
			}
		}
		return true
	}
	digits := strings.TrimPrefix(value, "-")
	if digits == "" || len(digits) > 20 {
		return false
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// tokenPattern is the BotFather token shape. Restricting it also keeps URL
// metacharacters out of the Bot API request path.
var tokenPattern = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)

// validToken checks the shape only; the delivery test proves the token works.
func validToken(value string) bool {
	return tokenPattern.MatchString(value)
}
