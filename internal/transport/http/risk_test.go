package httpserver

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/rbee3u/plutus/internal/app"
	"github.com/rbee3u/plutus/internal/service/auth"
	"github.com/rbee3u/plutus/internal/service/notification"
	"github.com/rbee3u/plutus/internal/service/risk"
	"github.com/rbee3u/plutus/internal/testsupport/mysqltest"
	"github.com/rbee3u/plutus/internal/transport/http/api"
)

type riskStubSender struct {
	receipt notification.Receipt
	err     error
	token   string
	chatID  string
	calls   int
}

func (s *riskStubSender) SendMessage(_ context.Context, botToken, chatID, _ string) (notification.Receipt, error) {
	s.token, s.chatID = botToken, chatID
	s.calls++
	return s.receipt, s.err
}

func newRiskHTTPService(t *testing.T, db *sql.DB, key []byte, sender *riskStubSender) *risk.Service {
	t.Helper()
	service, err := risk.NewService(db, risk.Options{
		MasterKey: key,
		NewSender: func(string, string) (risk.Sender, error) { return sender, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

// newRiskHTTPEngine logs in one owner and returns the engine and its session
// cookies. Every risk endpoint is user-scoped, so no portfolio is involved.
func newRiskHTTPEngine(t *testing.T, authSvc *auth.Service, riskSvc *risk.Service) (http.Handler, string, string) {
	t.Helper()
	username := "risk-http-" + uuid.NewString()[:8]
	password := "Correct=123456"
	if _, err := authSvc.CreateUser(t.Context(), username, password); err != nil {
		t.Fatal(err)
	}
	handler := Engine(&EngineOptions{
		Logger:   slog.New(slog.DiscardHandler),
		Services: &app.Services{Auth: authSvc, Risk: riskSvc},
	})
	session, csrf := riskLogin(t, handler, username, password)
	return handler, session, csrf
}

func riskLogin(t *testing.T, handler http.Handler, username, password string) (session, csrf string) {
	t.Helper()
	csrfResponse := httptest.NewRecorder()
	handler.ServeHTTP(csrfResponse, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/auth/csrf", nil))
	if csrfResponse.Code != http.StatusOK {
		t.Fatalf("csrf: %d %s", csrfResponse.Code, csrfResponse.Body.String())
	}
	var token struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(csrfResponse.Body.Bytes(), &token); err != nil {
		t.Fatal(err)
	}
	csrfCookie := cookieValue(csrfResponse, auth.CSRFCookieName)
	if csrfCookie == "" || token.Token == "" {
		t.Fatal("missing CSRF cookie or token")
	}

	body, err := json.Marshal(map[string]string{"username": username, "password": password})
	if err != nil {
		t.Fatal(err)
	}
	login := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Csrf-Token", token.Token)
	request.AddCookie(&http.Cookie{Name: auth.CSRFCookieName, Value: csrfCookie})
	handler.ServeHTTP(login, request)
	if login.Code != http.StatusOK {
		t.Fatalf("login: %d %s", login.Code, login.Body.String())
	}
	return cookieValue(login, auth.SessionCookieName), cookieValue(login, auth.CSRFCookieName)
}

type riskRequestInput struct {
	method  string
	path    string
	session string
	csrf    string
	version string
	body    any
}

func serveRisk(t *testing.T, handler http.Handler, in riskRequestInput) *httptest.ResponseRecorder {
	t.Helper()
	var body io.Reader
	if in.body != nil {
		encoded, err := json.Marshal(in.body)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(encoded)
	}
	request := httptest.NewRequestWithContext(t.Context(), in.method, in.path, body)
	if in.body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if in.session != "" {
		request.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: in.session})
	}
	if in.csrf != "" {
		request.Header.Set("X-Csrf-Token", in.csrf)
		request.AddCookie(&http.Cookie{Name: auth.CSRFCookieName, Value: in.csrf})
	}
	if in.version != "" {
		request.Header.Set("If-Edit-Version", in.version)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func decodeRiskConfig(t *testing.T, response *httptest.ResponseRecorder) api.RiskConfig {
	t.Helper()
	var config api.RiskConfig
	if err := json.Unmarshal(response.Body.Bytes(), &config); err != nil {
		t.Fatalf("decode risk config: %v (%s)", err, response.Body.String())
	}
	return config
}

func decodeProblem(t *testing.T, response *httptest.ResponseRecorder) api.Problem {
	t.Helper()
	var problem api.Problem
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v (%s)", err, response.Body.String())
	}
	return problem
}

func riskMetricsBody(leverageHigh, mmrHigh string) map[string]any {
	return riskMetricsBodyWith(leverageHigh, mmrHigh, "0.5", "0.2")
}

func riskMetricsBodyWith(leverageHigh, mmrHigh, distanceMedium, distanceHigh string) map[string]any {
	return map[string]any{
		"realLeverage":           map[string]any{"mediumThreshold": "2", "highThreshold": leverageHigh},
		"maintenanceMarginRatio": map[string]any{"mediumThreshold": "0.025", "highThreshold": mmrHigh},
		"liquidationDistance":    map[string]any{"mediumThreshold": distanceMedium, "highThreshold": distanceHigh},
		"loanLtv":                map[string]any{"mediumThreshold": "0.7", "highThreshold": "0.8"},
	}
}

func riskChannelsBody(critical map[string]any) map[string]any {
	return map[string]any{
		"warning":  map[string]any{"enabled": false, "chatId": ""},
		"critical": critical,
	}
}

func TestRiskConfigHTTPFlow(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	authSvc := auth.NewService(db, time.Hour, 24*time.Hour)
	sender := &riskStubSender{receipt: notification.Receipt{MessageID: 41, ChatTitle: "Plutus alerts", BotUsername: "plutus_bot"}}
	riskSvc := newRiskHTTPService(t, db, bytes.Repeat([]byte{7}, 32), sender)
	handler, session, csrf := newRiskHTTPEngine(t, authSvc, riskSvc)
	const path = "/api/v1/risk/config"
	const testPath = "/api/v1/risk/config/channels/critical/test"
	const token = "123456:AAH-test-token"

	if response := serveRisk(t, handler, riskRequestInput{method: http.MethodGet, path: path}); response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated read: %d %s", response.Code, response.Body.String())
	}

	defaults := serveRisk(t, handler, riskRequestInput{method: http.MethodGet, path: path, session: session})
	if defaults.Code != http.StatusOK {
		t.Fatalf("defaults: %d %s", defaults.Code, defaults.Body.String())
	}
	config := decodeRiskConfig(t, defaults)
	if config.Metrics.RealLeverage.MediumThreshold != "2" || config.Metrics.RealLeverage.HighThreshold != "3" ||
		config.Metrics.MaintenanceMarginRatio.MediumThreshold != "0.025" || config.Metrics.MaintenanceMarginRatio.HighThreshold != "0.1" ||
		config.Metrics.LiquidationDistance.MediumThreshold != "0.5" || config.Metrics.LiquidationDistance.HighThreshold != "0.2" ||
		config.Metrics.LoanLtv.MediumThreshold != "0.7" || config.Metrics.LoanLtv.HighThreshold != "0.8" ||
		config.Version != 0 || config.Channels.Warning.Enabled || config.Channels.Critical.Enabled ||
		config.Channels.Critical.TokenConfigured {
		t.Fatalf("default config: %+v", config)
	}

	body := map[string]any{
		"metrics":  riskMetricsBody("3.5", "0.1"),
		"channels": riskChannelsBody(map[string]any{"enabled": true, "chatId": "@plutus_alerts", "token": token}),
	}
	if response := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPut, path: path, session: session, body: body, version: "0",
	}); response.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF: %d %s", response.Code, response.Body.String())
	}
	if response := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPut, path: path, session: session, csrf: csrf, version: "0",
		body: map[string]any{
			"metrics":  riskMetricsBody("3.456", "0.1"),
			"channels": riskChannelsBody(map[string]any{"enabled": false, "chatId": ""}),
		},
	}); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid threshold contract: %d %s", response.Code, response.Body.String())
	}
	if response := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPut, path: path, session: session, csrf: csrf, version: "0",
		body: map[string]any{
			"metrics":  riskMetricsBody("1", "0.1"),
			"channels": riskChannelsBody(map[string]any{"enabled": false, "chatId": ""}),
		},
	}); response.Code != http.StatusBadRequest {
		t.Fatalf("threshold order: %d %s", response.Code, response.Body.String())
	}
	// Liquidation distance is the one inverted pair: its medium threshold must
	// be above the high threshold.
	if response := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPut, path: path, session: session, csrf: csrf, version: "0",
		body: map[string]any{
			"metrics":  riskMetricsBodyWith("3", "0.1", "0.2", "0.5"),
			"channels": riskChannelsBody(map[string]any{"enabled": false, "chatId": ""}),
		},
	}); response.Code != http.StatusBadRequest {
		t.Fatalf("distance order: %d %s", response.Code, response.Body.String())
	}
	// The two new metric groups are required, like the existing two.
	if response := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPut, path: path, session: session, csrf: csrf, version: "0",
		body: map[string]any{
			"metrics": map[string]any{
				"realLeverage":           map[string]any{"mediumThreshold": "2", "highThreshold": "3"},
				"maintenanceMarginRatio": map[string]any{"mediumThreshold": "0.025", "highThreshold": "0.1"},
			},
			"channels": riskChannelsBody(map[string]any{"enabled": false, "chatId": ""}),
		},
	}); response.Code != http.StatusBadRequest {
		t.Fatalf("missing metric group: %d %s", response.Code, response.Body.String())
	}

	saved := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPut, path: path, session: session, csrf: csrf, version: "0", body: body,
	})
	if saved.Code != http.StatusOK {
		t.Fatalf("first save: %d %s", saved.Code, saved.Body.String())
	}
	if strings.Contains(saved.Body.String(), token) {
		t.Fatal("save response echoed the plaintext token")
	}
	config = decodeRiskConfig(t, saved)
	if config.Metrics.RealLeverage.HighThreshold != "3.5" ||
		config.Metrics.LiquidationDistance.MediumThreshold != "0.5" || config.Metrics.LoanLtv.HighThreshold != "0.8" ||
		config.Version != 1 ||
		!config.Channels.Critical.Enabled || config.Channels.Critical.ChatId != "@plutus_alerts" ||
		!config.Channels.Critical.TokenConfigured || config.Channels.Critical.TokenSetAt == nil {
		t.Fatalf("saved config: %+v", config)
	}
	if config.Channels.Warning.Enabled || config.Channels.Warning.TokenConfigured {
		t.Fatalf("warning channel changed: %+v", config.Channels.Warning)
	}

	read := serveRisk(t, handler, riskRequestInput{method: http.MethodGet, path: path, session: session})
	if read.Code != http.StatusOK || strings.Contains(read.Body.String(), token) {
		t.Fatalf("read after save: %d %s", read.Code, read.Body.String())
	}

	if response := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPut, path: path, session: session, csrf: csrf, version: "0", body: body,
	}); response.Code != http.StatusPreconditionFailed {
		t.Fatalf("stale version: %d %s", response.Code, response.Body.String())
	}

	updated := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPut, path: path, session: session, csrf: csrf, version: "1",
		body: map[string]any{
			"metrics":  riskMetricsBody("4", "0.12"),
			"channels": riskChannelsBody(map[string]any{"enabled": true, "chatId": "@plutus_alerts"}),
		},
	})
	if updated.Code != http.StatusOK {
		t.Fatalf("second save: %d %s", updated.Code, updated.Body.String())
	}
	config = decodeRiskConfig(t, updated)
	if config.Metrics.RealLeverage.HighThreshold != "4" || config.Metrics.MaintenanceMarginRatio.HighThreshold != "0.12" ||
		config.Version != 2 || !config.Channels.Critical.TokenConfigured {
		t.Fatalf("preserved token: %+v", config)
	}

	// The documented PUT contract keeps the stored token for an explicit
	// empty string, not only for an omitted field.
	emptyToken := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPut, path: path, session: session, csrf: csrf, version: "2",
		body: map[string]any{
			"metrics": riskMetricsBody("4", "0.12"),
			"channels": riskChannelsBody(map[string]any{
				"enabled": true, "chatId": "@plutus_alerts", "token": "",
			}),
		},
	})
	if emptyToken.Code != http.StatusOK {
		t.Fatalf("empty token save: %d %s", emptyToken.Code, emptyToken.Body.String())
	}
	config = decodeRiskConfig(t, emptyToken)
	if config.Version != 3 || !config.Channels.Critical.TokenConfigured {
		t.Fatalf("empty token did not keep the stored token: %+v", config)
	}

	tested := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPost, path: testPath, session: session, csrf: csrf,
		body: map[string]any{"chatId": "@plutus_alerts"},
	})
	if tested.Code != http.StatusOK {
		t.Fatalf("stored token test: %d %s", tested.Code, tested.Body.String())
	}
	var receipt api.RiskChannelTestResult
	if err := json.Unmarshal(tested.Body.Bytes(), &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.MessageId != 41 || receipt.ChatTitle != "Plutus alerts" || receipt.BotUsername != "plutus_bot" {
		t.Fatalf("receipt: %+v", receipt)
	}
	if sender.calls != 1 || sender.token != token || sender.chatID != "@plutus_alerts" {
		t.Fatalf("stored token delivery: %+v", sender)
	}

	typedPath := "/api/v1/risk/config/channels/warning/test"
	if response := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPost, path: typedPath, session: session, csrf: csrf,
		body: map[string]any{"chatId": "@plutus_warn", "token": "654321:typed-token"},
	}); response.Code != http.StatusOK {
		t.Fatalf("typed token test: %d %s", response.Code, response.Body.String())
	}
	if sender.calls != 2 || sender.token != "654321:typed-token" || sender.chatID != "@plutus_warn" {
		t.Fatalf("typed token delivery: %+v", sender)
	}

	if response := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPost, path: typedPath, session: session, csrf: csrf,
		body: map[string]any{"chatId": "@plutus_warn", "token": ""},
	}); response.Code != http.StatusBadRequest {
		t.Fatalf("explicit empty token: %d %s", response.Code, response.Body.String())
	}
	if sender.calls != 2 {
		t.Fatalf("empty token called Telegram: %+v", sender)
	}

	if response := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPost, path: "/api/v1/risk/config/channels/urgent/test", session: session, csrf: csrf,
		body: map[string]any{"chatId": "@plutus_warn", "token": "654321:typed-token"},
	}); response.Code != http.StatusBadRequest {
		t.Fatalf("unknown alert type: %d %s", response.Code, response.Body.String())
	}

	sender.err = errors.New("telegram send failed: chat not found")
	rejected := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPost, path: testPath, session: session, csrf: csrf,
		body: map[string]any{"chatId": "@plutus_alerts"},
	})
	if rejected.Code != http.StatusUnprocessableEntity {
		t.Fatalf("sender failure: %d %s", rejected.Code, rejected.Body.String())
	}
	if problem := decodeProblem(t, rejected); !strings.Contains(problem.Detail, "chat not found") {
		t.Fatalf("sender failure detail: %+v", problem)
	}
}

func TestRiskConfigHTTPMasterKeyFailure(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	authSvc := auth.NewService(db, time.Hour, 24*time.Hour)
	keyed := newRiskHTTPService(t, db, bytes.Repeat([]byte{7}, 32), &riskStubSender{})
	handler, session, csrf := newRiskHTTPEngine(t, authSvc, keyed)
	const path = "/api/v1/risk/config"
	const token = "123456:AAH-test-token"

	body := map[string]any{
		"metrics":  riskMetricsBody("3", "0.1"),
		"channels": riskChannelsBody(map[string]any{"enabled": true, "chatId": "@plutus_alerts", "token": token}),
	}
	if response := serveRisk(t, handler, riskRequestInput{
		method: http.MethodPut, path: path, session: session, csrf: csrf, version: "0", body: body,
	}); response.Code != http.StatusOK {
		t.Fatalf("keyed save: %d %s", response.Code, response.Body.String())
	}

	unkeyed, err := risk.NewService(db, risk.Options{})
	if err != nil {
		t.Fatal(err)
	}
	unkeyedHandler := Engine(&EngineOptions{
		Logger:   slog.New(slog.DiscardHandler),
		Services: &app.Services{Auth: authSvc, Risk: unkeyed},
	})
	response := serveRisk(t, unkeyedHandler, riskRequestInput{
		method: http.MethodPut, path: path, session: session, csrf: csrf, version: "1",
		body: map[string]any{
			"metrics":  riskMetricsBody("4", "0.1"),
			"channels": riskChannelsBody(map[string]any{"enabled": true, "chatId": "@plutus_alerts", "token": token}),
		},
	})
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("unkeyed save: %d %s", response.Code, response.Body.String())
	}
	problem := decodeProblem(t, response)
	if !strings.Contains(problem.Detail, "Clear the token") {
		t.Fatalf("unkeyed save detail: %+v", problem)
	}

	unchanged := serveRisk(t, unkeyedHandler, riskRequestInput{method: http.MethodGet, path: path, session: session})
	if unchanged.Code != http.StatusOK {
		t.Fatalf("unkeyed read: %d %s", unchanged.Code, unchanged.Body.String())
	}
	config := decodeRiskConfig(t, unchanged)
	if config.Metrics.RealLeverage.HighThreshold != "3" || config.Version != 1 {
		t.Fatalf("failed save changed settings: %+v", config)
	}
}

// TestRiskPolicyReportsInvalidStoredThresholds covers the read-side fallback: a
// policy the service would reject must leave every account unrated with one
// disclosure instead of silently applying the defaults.
func TestRiskPolicyReportsInvalidStoredThresholds(t *testing.T) {
	db := mysqltest.OpenTestDB(t)
	ctx := t.Context()
	authSvc := auth.NewService(db, time.Hour, 24*time.Hour)
	user, err := authSvc.CreateUser(ctx, "risk-policy-"+uuid.NewString()[:8], "Correct=123456")
	if err != nil {
		t.Fatal(err)
	}
	svc := newRiskHTTPService(t, db, nil, &riskStubSender{})
	api := &API{Services: &app.Services{Risk: svc}}

	policy, issue := api.riskPolicy(ctx, user.ID)
	if policy == nil || issue != nil {
		t.Fatalf("default policy = %+v issue = %+v", policy, issue)
	}

	if _, err := db.ExecContext(ctx, `INSERT INTO risk_settings
		(user_id, leverage_medium_threshold, leverage_high_threshold,
		 mmr_medium_threshold, mmr_high_threshold, version, created_at, updated_at)
		VALUES (?, 2, 2, 0.025, 0.1, 1, NOW(6), NOW(6))`, user.ID[:]); err != nil {
		t.Fatal(err)
	}
	policy, issue = api.riskPolicy(ctx, user.ID)
	if policy != nil || issue == nil || issue.Code != "risk_policy_unavailable" ||
		!strings.Contains(issue.Detail, "invalid") {
		t.Fatalf("invalid policy = %+v issue = %+v", policy, issue)
	}
}
