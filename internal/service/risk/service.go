// Package risk owns the per-user risk settings behind the Risk > Config view:
// the high-leverage threshold and the Telegram delivery configuration. The bot
// token is write-only and sealed with the instance master key, so the plaintext
// never reaches SQL, logs, or an API response.
package risk

import (
	"context"
	"database/sql"
	"errors"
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
)

// DefaultThreshold applies until the owner saves a value.
const DefaultThreshold = "3"

// tokenPurpose binds the sealed bot token to this use.
const tokenPurpose = "risk.telegram.token"

// testMessage is the body of the delivery test.
const testMessage = "Plutus risk alert test.\n\nThis message confirms the bot token and chat ID can deliver high-leverage alerts."

// Errors returned to the transport. Each names what the owner must fix.
var (
	ErrPrecondition      = apperr.Precondition("Risk settings changed elsewhere. Reload before saving.")
	ErrInvalidThreshold  = apperr.Invalid("Enter a threshold between 0.1 and 100 with up to two decimals.")
	ErrInvalidChatID     = apperr.Invalid("Enter a numeric chat ID or an @username.")
	ErrInvalidToken      = apperr.Invalid("Enter the Telegram bot token from BotFather in the form id:secret.")
	ErrDeliverySetup     = apperr.Unprocessable("Telegram alerts need a bot token and a chat ID.")
	ErrMasterKeyRequired = apperr.Unavailable("The instance master key is required to store the bot token. Clear the token to save the other settings.")
	// ErrMasterKeyUnavailable reports a stored token that cannot be opened
	// without the master key; unlike a write, clearing the token is not a fix.
	ErrMasterKeyUnavailable = apperr.Unavailable("The instance master key is required to read the stored bot token.")
)

// Settings is one owner's risk configuration as the API presents it.
type Settings struct {
	Threshold       string
	TelegramEnabled bool
	ChatID          string
	TokenConfigured bool
	TokenSetAt      *time.Time
	Version         uint64
	UpdatedAt       *time.Time
}

// Input is one save. A nil Token leaves the stored token unchanged.
type Input struct {
	Threshold       string
	TelegramEnabled bool
	ChatID          string
	Token           *string
}

// TestInput is one delivery test. An empty Token uses the stored token.
type TestInput struct {
	ChatID string
	Token  *string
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

// Get returns the saved settings, or the defaults when nothing is saved yet.
func (s *Service) Get(ctx context.Context, userID uuid.UUID) (Settings, error) {
	row, err := mysql.Queries(ctx, s.db).GetRiskSettings(ctx, userID[:])
	if errors.Is(err, sql.ErrNoRows) {
		return Settings{Threshold: DefaultThreshold}, nil
	}
	if err != nil {
		return Settings{}, err
	}
	return settingsOf(row), nil
}

// Put stores one save at the expected version. Version zero expects no row.
func (s *Service) Put(ctx context.Context, userID uuid.UUID, version uint64, in Input) (Settings, error) {
	threshold, err := parseThreshold(in.Threshold)
	if err != nil {
		return Settings{}, err
	}
	chatID := strings.TrimSpace(in.ChatID)
	if chatID != "" && !validChatID(chatID) {
		return Settings{}, ErrInvalidChatID
	}
	// A missing row is the expected state at version zero, so the first save
	// continues with the zero value row instead of failing the request.
	current, err := s.row(ctx, userID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Settings{}, err
	}
	if currentVersion(current) != version {
		return Settings{}, ErrPrecondition
	}
	now := s.now().UTC()
	ciphertext, nonce, keyVersion, setAt, err := s.tokenColumns(userID, in.Token, current, now)
	if err != nil {
		return Settings{}, err
	}
	if in.TelegramEnabled && (chatID == "" || len(ciphertext) == 0) {
		return Settings{}, ErrDeliverySetup
	}
	if version == 0 {
		err = mysql.Queries(ctx, s.db).InsertRiskSettings(ctx, sqlcgen.InsertRiskSettingsParams{
			UserID: userID[:], LeverageThreshold: canonical(threshold), TelegramEnabled: in.TelegramEnabled,
			TelegramChatID: nullString(chatID), TelegramTokenCiphertext: ciphertext, TelegramTokenNonce: nonce,
			TelegramTokenKeyVersion: keyVersion, TelegramTokenSetAt: setAt,
			Version: 1, CreatedAt: now, UpdatedAt: now,
		})
		if mysql.IsDuplicate(err) {
			return Settings{}, ErrPrecondition
		}
		if err != nil {
			return Settings{}, err
		}
		return s.Get(ctx, userID)
	}
	n, err := mysql.Queries(ctx, s.db).UpdateRiskSettings(ctx, sqlcgen.UpdateRiskSettingsParams{
		LeverageThreshold: canonical(threshold), TelegramEnabled: in.TelegramEnabled, TelegramChatID: nullString(chatID),
		TelegramTokenCiphertext: ciphertext, TelegramTokenNonce: nonce, TelegramTokenKeyVersion: keyVersion,
		TelegramTokenSetAt: setAt, UpdatedAt: now, UserID: userID[:], Version: version,
	})
	if err != nil {
		return Settings{}, err
	}
	if n == 0 {
		return Settings{}, ErrPrecondition
	}
	return s.Get(ctx, userID)
}

// AlertConfig supplies the current delivery configuration to the notifier.
func (s *Service) AlertConfig(ctx context.Context, userID uuid.UUID) (notification.AlertConfig, error) {
	row, err := s.row(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return notification.AlertConfig{Threshold: mustRatio(DefaultThreshold)}, nil
	}
	if err != nil {
		return notification.AlertConfig{}, err
	}
	threshold, ok := decimal.Parse(row.LeverageThreshold)
	if !ok {
		threshold = mustRatio(DefaultThreshold)
	}
	if !row.TelegramEnabled {
		return notification.AlertConfig{Threshold: threshold}, nil
	}
	token, err := s.openToken(userID, row)
	if err != nil {
		return notification.AlertConfig{}, err
	}
	return notification.AlertConfig{
		Threshold: threshold,
		Enabled:   true,
		ChatID:    row.TelegramChatID.String,
		Token:     token,
	}, nil
}

// TestTelegram sends one real message with the form's values, falling back to
// the stored token when the form leaves the token untouched. It saves nothing.
func (s *Service) TestTelegram(ctx context.Context, userID uuid.UUID, in TestInput) (notification.Receipt, error) {
	chatID := strings.TrimSpace(in.ChatID)
	if !validChatID(chatID) {
		return notification.Receipt{}, ErrInvalidChatID
	}
	var token string
	if in.Token == nil {
		row, err := s.row(ctx, userID)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && len(row.TelegramTokenCiphertext) == 0) {
			return notification.Receipt{}, ErrDeliverySetup
		}
		if err != nil {
			return notification.Receipt{}, err
		}
		token, err = s.openToken(userID, row)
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
	receipt, err := sender.SendMessage(ctx, token, chatID, testMessage)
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

// row loads the stored row, leaving sql.ErrNoRows to the caller.
func (s *Service) row(ctx context.Context, userID uuid.UUID) (sqlcgen.RiskSetting, error) {
	return mysql.Queries(ctx, s.db).GetRiskSettings(ctx, userID[:])
}

func (s *Service) tokenColumns(userID uuid.UUID, token *string, current sqlcgen.RiskSetting, now time.Time) ([]byte, []byte, sql.NullInt16, sql.NullTime, error) {
	if token != nil {
		value := strings.TrimSpace(*token)
		if !validToken(value) {
			return nil, nil, sql.NullInt16{}, sql.NullTime{}, ErrInvalidToken
		}
		if s.box == nil {
			return nil, nil, sql.NullInt16{}, sql.NullTime{}, ErrMasterKeyRequired
		}
		keyVersion := secret.CurrentKeyVersion()
		if keyVersion == 0 || keyVersion > math.MaxInt16 {
			return nil, nil, sql.NullInt16{}, sql.NullTime{}, errors.New("secret key version exceeds the SQL driver representation")
		}
		ciphertext, nonce, err := s.box.SealToken(userID, tokenPurpose, keyVersion, value)
		if err != nil {
			return nil, nil, sql.NullInt16{}, sql.NullTime{}, err
		}
		return ciphertext, nonce, sql.NullInt16{Int16: int16(keyVersion), Valid: true}, sql.NullTime{Time: now, Valid: true}, nil
	}
	return current.TelegramTokenCiphertext, current.TelegramTokenNonce, current.TelegramTokenKeyVersion, current.TelegramTokenSetAt, nil
}

func (s *Service) openToken(userID uuid.UUID, row sqlcgen.RiskSetting) (string, error) {
	if len(row.TelegramTokenCiphertext) == 0 || !row.TelegramTokenKeyVersion.Valid || row.TelegramTokenKeyVersion.Int16 <= 0 {
		return "", ErrDeliverySetup
	}
	if s.box == nil {
		return "", ErrMasterKeyUnavailable
	}
	return s.box.OpenToken(userID, tokenPurpose, uint16(row.TelegramTokenKeyVersion.Int16), row.TelegramTokenCiphertext, row.TelegramTokenNonce)
}

func settingsOf(row sqlcgen.RiskSetting) Settings {
	out := Settings{
		Threshold:       compactDecimal(row.LeverageThreshold),
		TelegramEnabled: row.TelegramEnabled,
		ChatID:          row.TelegramChatID.String,
		TokenConfigured: len(row.TelegramTokenCiphertext) > 0,
		Version:         row.Version,
	}
	if row.TelegramTokenSetAt.Valid {
		at := row.TelegramTokenSetAt.Time.UTC()
		out.TokenSetAt = &at
	}
	if !row.UpdatedAt.IsZero() {
		at := row.UpdatedAt.UTC()
		out.UpdatedAt = &at
	}
	return out
}

func currentVersion(row sqlcgen.RiskSetting) uint64 { return row.Version }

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

// mustRatio parses a stored threshold, falling back to the documented default
// so one source owns the value.
func mustRatio(value string) *big.Rat {
	if ratio, ok := decimal.Parse(value); ok {
		return ratio
	}
	return decimal.ParseOrZero(DefaultThreshold)
}

// thresholdPattern is the only accepted shape, matching the API's Decimal.
var thresholdPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

// parseThreshold accepts 0.1 through 100 with at most two fractional digits.
func parseThreshold(value string) (*big.Rat, error) {
	trimmed := strings.TrimSpace(value)
	if !thresholdPattern.MatchString(trimmed) {
		return nil, ErrInvalidThreshold
	}
	ratio, ok := decimal.Parse(trimmed)
	if !ok {
		return nil, ErrInvalidThreshold
	}
	if ratio.Sign() <= 0 || ratio.Cmp(big.NewRat(1, 10)) < 0 || ratio.Cmp(big.NewRat(100, 1)) > 0 {
		return nil, ErrInvalidThreshold
	}
	if !new(big.Rat).Mul(ratio, big.NewRat(100, 1)).IsInt() {
		return nil, ErrInvalidThreshold
	}
	return ratio, nil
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
