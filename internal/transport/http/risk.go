package httpserver

import (
	"context"

	"github.com/rbee3u/plutus/internal/service/risk"
	"github.com/rbee3u/plutus/internal/transport/http/api"
)

// GetRiskConfig reads the signed-in owner's risk policy and channels. The
// resource is user-owned, so it is not nested under a portfolio.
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
		LeverageMedium:            request.Body.Metrics.RealLeverage.MediumThreshold,
		LeverageHigh:              request.Body.Metrics.RealLeverage.HighThreshold,
		MMRMedium:                 request.Body.Metrics.MaintenanceMarginRatio.MediumThreshold,
		MMRHigh:                   request.Body.Metrics.MaintenanceMarginRatio.HighThreshold,
		LiquidationDistanceMedium: request.Body.Metrics.LiquidationDistance.MediumThreshold,
		LiquidationDistanceHigh:   request.Body.Metrics.LiquidationDistance.HighThreshold,
		LoanLTVMedium:             request.Body.Metrics.LoanLtv.MediumThreshold,
		LoanLTVHigh:               request.Body.Metrics.LoanLtv.HighThreshold,
		Warning: risk.ChannelInput{
			Enabled: request.Body.Channels.Warning.Enabled,
			ChatID:  request.Body.Channels.Warning.ChatId,
			Token:   request.Body.Channels.Warning.Token,
		},
		Critical: risk.ChannelInput{
			Enabled: request.Body.Channels.Critical.Enabled,
			ChatID:  request.Body.Channels.Critical.ChatId,
			Token:   request.Body.Channels.Critical.Token,
		},
	})
	if err != nil {
		return nil, err
	}
	return api.PutRiskConfig200JSONResponse(toAPIRiskConfig(settings)), nil
}

// PostRiskChannelTest sends one real message and saves nothing.
func (a *API) PostRiskChannelTest(ctx context.Context, request api.PostRiskChannelTestRequestObject) (api.PostRiskChannelTestResponseObject, error) {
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
	alertType, ok := riskAlertType(request.AlertType)
	if !ok {
		return nil, validationError("Alert type must be warning or critical.")
	}
	receipt, err := a.Risk.TestTelegram(ctx, user.ID, risk.TestInput{
		AlertType: alertType,
		ChatID:    request.Body.ChatId,
		Token:     request.Body.Token,
	})
	if err != nil {
		return nil, err
	}
	return api.PostRiskChannelTest200JSONResponse{
		MessageId:   receipt.MessageID,
		ChatTitle:   receipt.ChatTitle,
		BotUsername: receipt.BotUsername,
		SentAt:      receipt.SentAt,
	}, nil
}

func riskAlertType(value api.PostRiskChannelTestParamsAlertType) (risk.AlertType, bool) {
	switch value {
	case api.Warning:
		return risk.AlertWarning, true
	case api.Critical:
		return risk.AlertCritical, true
	default:
		return "", false
	}
}

func toAPIRiskConfig(settings risk.Settings) api.RiskConfig {
	out := api.RiskConfig{
		Metrics: api.RiskMetrics{
			RealLeverage: api.LeverageThresholds{
				MediumThreshold: settings.LeverageMedium,
				HighThreshold:   settings.LeverageHigh,
			},
			MaintenanceMarginRatio: api.MaintenanceMarginRatioThresholds{
				MediumThreshold: settings.MMRMedium,
				HighThreshold:   settings.MMRHigh,
			},
			LiquidationDistance: api.LiquidationDistanceThresholds{
				MediumThreshold: settings.LiquidationDistanceMedium,
				HighThreshold:   settings.LiquidationDistanceHigh,
			},
			LoanLtv: api.LoanLTVThresholds{
				MediumThreshold: settings.LoanLTVMedium,
				HighThreshold:   settings.LoanLTVHigh,
			},
		},
		Channels: api.RiskChannels{
			Warning:  toAPIRiskChannel(settings.Warning),
			Critical: toAPIRiskChannel(settings.Critical),
		},
		Version: int(settings.Version), //nolint:gosec // edit versions are bounded small counters
	}
	if settings.UpdatedAt != nil {
		out.UpdatedAt = settings.UpdatedAt
	}
	return out
}

func toAPIRiskChannel(channel risk.Channel) api.RiskChannelConfig {
	out := api.RiskChannelConfig{
		Enabled:         channel.Enabled,
		ChatId:          channel.ChatID,
		TokenConfigured: channel.TokenConfigured,
	}
	if channel.TokenSetAt != nil {
		out.TokenSetAt = channel.TokenSetAt
	}
	return out
}
