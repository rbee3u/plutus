package httpserver

import (
	"context"

	"github.com/rbee3u/plutus/internal/service/risk"
	"github.com/rbee3u/plutus/internal/transport/http/api"
)

// GetRiskConfig reads the signed-in owner's risk settings. The resource is
// user-owned, so it is not nested under a portfolio.
func (a *API) GetRiskConfig(ctx context.Context, _ api.GetRiskConfigRequestObject) (api.GetRiskConfigResponseObject, error) {
	user, _, err := a.currentSession(ctx)
	if err != nil {
		return nil, err
	}
	if a.Risk == nil {
		return nil, ErrNotImplemented
	}
	settings, err := a.Risk.Get(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	return api.GetRiskConfig200JSONResponse(toAPIRiskConfig(settings)), nil
}

// PutRiskConfig saves the owner's risk settings at the expected edit version.
func (a *API) PutRiskConfig(ctx context.Context, request api.PutRiskConfigRequestObject) (api.PutRiskConfigResponseObject, error) {
	user, session, err := a.currentSession(ctx)
	if err != nil {
		return nil, err
	}
	if a.Risk == nil {
		return nil, ErrNotImplemented
	}
	if err := a.requireCSRF(ctx, request.Params.XCSRFToken, &session); err != nil {
		return nil, err
	}
	version, ok := parseEditVersion(request.Params.IfEditVersion, true)
	if !ok {
		return nil, validationError("If-Edit-Version must be a valid edit version.")
	}
	if request.Body == nil {
		return nil, validationError("A request body is required.")
	}
	settings, err := a.Risk.Put(ctx, user.ID, version, risk.Input{
		Threshold:       request.Body.LeverageThreshold,
		TelegramEnabled: request.Body.Telegram.Enabled,
		ChatID:          request.Body.Telegram.ChatId,
		Token:           request.Body.Telegram.Token,
	})
	if err != nil {
		return nil, err
	}
	return api.PutRiskConfig200JSONResponse(toAPIRiskConfig(settings)), nil
}

// PostRiskTelegramTest sends one real message and saves nothing.
func (a *API) PostRiskTelegramTest(ctx context.Context, request api.PostRiskTelegramTestRequestObject) (api.PostRiskTelegramTestResponseObject, error) {
	user, session, err := a.currentSession(ctx)
	if err != nil {
		return nil, err
	}
	if a.Risk == nil {
		return nil, ErrNotImplemented
	}
	if err := a.requireCSRF(ctx, request.Params.XCSRFToken, &session); err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, validationError("A request body is required.")
	}
	receipt, err := a.Risk.TestTelegram(ctx, user.ID, risk.TestInput{
		ChatID: request.Body.ChatId,
		Token:  request.Body.Token,
	})
	if err != nil {
		return nil, err
	}
	return api.PostRiskTelegramTest200JSONResponse{
		MessageId:   receipt.MessageID,
		ChatTitle:   receipt.ChatTitle,
		BotUsername: receipt.BotUsername,
		SentAt:      receipt.SentAt,
	}, nil
}

func toAPIRiskConfig(settings risk.Settings) api.RiskConfig {
	out := api.RiskConfig{
		LeverageThreshold: settings.Threshold,
		Telegram: api.RiskTelegramConfig{
			Enabled:         settings.TelegramEnabled,
			ChatId:          settings.ChatID,
			TokenConfigured: settings.TokenConfigured,
		},
		Version: int(settings.Version), //nolint:gosec // edit versions are bounded small counters
	}
	if settings.TokenSetAt != nil {
		out.Telegram.TokenSetAt = settings.TokenSetAt
	}
	if settings.UpdatedAt != nil {
		out.UpdatedAt = settings.UpdatedAt
	}
	return out
}
