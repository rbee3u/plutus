package notification

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rbee3u/plutus/internal/platform/httpclient"
)

const (
	telegramAPIBaseURL = "https://api.telegram.org"
	telegramTimeout    = 10 * time.Second
	maxTelegramBody    = 1 << 20
)

// Sender delivers one already-rendered message.
type Sender interface {
	Send(ctx context.Context, text string) error
}

// Receipt identifies the message the Bot API accepted.
type Receipt struct {
	MessageID   int64
	ChatTitle   string
	BotUsername string
	SentAt      time.Time
}

// TelegramOptions configures the Bot API sender. A nil Client builds the
// standard IPv4 client, optionally through ProxyURL.
type TelegramOptions struct {
	BotToken string
	ChatID   string
	ProxyURL *url.URL
	Client   *http.Client
	BaseURL  string
}

// TelegramSender sends messages through the Telegram Bot API.
type TelegramSender struct {
	client   *http.Client
	baseURL  string
	botToken string
	chatID   string
}

// NewTelegramSender validates the bot settings and constructs a sender.
func NewTelegramSender(opts TelegramOptions) (*TelegramSender, error) {
	botToken := strings.TrimSpace(opts.BotToken)
	chatID := strings.TrimSpace(opts.ChatID)
	if botToken == "" || chatID == "" {
		return nil, errors.New("telegram bot token and chat id are required")
	}
	client := opts.Client
	if client == nil {
		if opts.ProxyURL != nil {
			proxy := *opts.ProxyURL
			client = httpclient.NewIPv4WithProxy(telegramTimeout, func(*http.Request) (*url.URL, error) {
				return &proxy, nil
			})
		} else {
			client = httpclient.NewIPv4(telegramTimeout)
		}
	}
	baseURL := strings.TrimRight(opts.BaseURL, "/")
	if baseURL == "" {
		baseURL = telegramAPIBaseURL
	}
	return &TelegramSender{client: client, baseURL: baseURL, botToken: botToken, chatID: chatID}, nil
}

// Send posts one plain-text message with the configured credentials.
func (s *TelegramSender) Send(ctx context.Context, text string) error {
	_, err := s.SendMessage(ctx, s.botToken, s.chatID, text)
	return err
}

// SendMessage posts one plain-text message with explicit credentials and
// reports who accepted it. Errors never include the bot token.
func (s *TelegramSender) SendMessage(ctx context.Context, botToken, chatID, text string) (Receipt, error) {
	payload, err := json.Marshal(struct {
		ChatID                string `json:"chat_id"`
		Text                  string `json:"text"`
		DisableWebPagePreview bool   `json:"disable_web_page_preview"`
	}{ChatID: chatID, Text: text, DisableWebPagePreview: true})
	if err != nil {
		return Receipt{}, fmt.Errorf("encode telegram message: %w", err)
	}
	// The bot token is part of the URL path. Never wrap or log the request URL.
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/bot"+botToken+"/sendMessage", bytes.NewReader(payload))
	if err != nil {
		return Receipt{}, errors.New("build telegram request failed")
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := s.client.Do(request)
	if err != nil {
		return Receipt{}, telegramRequestError(err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(response.Body, maxTelegramBody))
	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Result      struct {
			MessageID int64 `json:"message_id"`
			Chat      struct {
				Title     string `json:"title"`
				Username  string `json:"username"`
				FirstName string `json:"first_name"`
				LastName  string `json:"last_name"`
			} `json:"chat"`
			From struct {
				Username string `json:"username"`
			} `json:"from"`
		} `json:"result"`
	}
	_ = json.Unmarshal(raw, &result)
	if response.StatusCode != http.StatusOK || !result.OK {
		description := strings.TrimSpace(result.Description)
		if description == "" {
			description = response.Status
		}
		return Receipt{}, fmt.Errorf("telegram send failed: %s", description)
	}
	title := strings.TrimSpace(result.Result.Chat.Title)
	if title == "" && result.Result.Chat.Username != "" {
		title = "@" + result.Result.Chat.Username
	}
	if title == "" {
		// A private chat exposes a person's name instead of a title.
		title = strings.TrimSpace(result.Result.Chat.FirstName + " " + result.Result.Chat.LastName)
	}
	return Receipt{
		MessageID:   result.Result.MessageID,
		ChatTitle:   title,
		BotUsername: result.Result.From.Username,
	}, nil
}

// telegramRequestError strips every url.Error wrapper, because the URL
// contains the token and a transport may nest another url.Error inside it.
func telegramRequestError(err error) error {
	for {
		var urlErr *url.Error
		if !errors.As(err, &urlErr) {
			break
		}
		if urlErr.Err == nil {
			return errors.New("telegram request failed")
		}
		err = urlErr.Err
	}
	if err == nil {
		return errors.New("telegram request failed")
	}
	return fmt.Errorf("telegram request failed: %w", err)
}
