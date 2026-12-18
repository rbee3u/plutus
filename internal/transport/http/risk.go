package httpserver

import (
	"context"

	"github.com/rbee3u/plutus/internal/service/risk"
	"github.com/rbee3u/plutus/internal/transport/http/api"
)

// GetPortfolioRiskThresholds reads the signed-in owner's thresholds for one
// owned portfolio.
func (a *API) GetPortfolioRiskThresholds(ctx context.Context, request api.GetPortfolioRiskThresholdsRequestObject) (api.GetPortfolioRiskThresholdsResponseObject, error) {
	sc, err := a.scoped(ctx, request.PortfolioId)
	if err != nil {
		return nil, err
	}
	if a.Risk == nil {
		return nil, ErrNotImplemented
	}
	thresholds, err := a.Risk.GetThresholds(ctx, sc.portfolio.ID)
	if err != nil {
		return nil, err
	}
	return api.GetPortfolioRiskThresholds200JSONResponse(toAPIRiskThresholds(thresholds)), nil
}

// PutPortfolioRiskThresholds saves one owned portfolio's thresholds at the
// expected edit version.
func (a *API) PutPortfolioRiskThresholds(ctx context.Context, request api.PutPortfolioRiskThresholdsRequestObject) (api.PutPortfolioRiskThresholdsResponseObject, error) {
	sc, err := a.mutating(ctx, request.PortfolioId, request.Params.XCSRFToken)
	if err != nil {
		return nil, err
	}
	if a.Risk == nil {
		return nil, ErrNotImplemented
	}
	version, ok := parseEditVersion(request.Params.IfEditVersion, true)
	if !ok {
		return nil, validationError("If-Edit-Version must be a valid edit version.")
	}
	if request.Body == nil {
		return nil, validationError("A request body is required.")
	}
	thresholds, err := a.Risk.PutThresholds(ctx, sc.portfolio.ID, version, risk.ThresholdInput{
		LeverageMedium:            request.Body.Metrics.RealLeverage.MediumThreshold,
		LeverageHigh:              request.Body.Metrics.RealLeverage.HighThreshold,
		MMRMedium:                 request.Body.Metrics.MaintenanceMarginRatio.MediumThreshold,
		MMRHigh:                   request.Body.Metrics.MaintenanceMarginRatio.HighThreshold,
		LiquidationDistanceMedium: request.Body.Metrics.LiquidationDistance.MediumThreshold,
		LiquidationDistanceHigh:   request.Body.Metrics.LiquidationDistance.HighThreshold,
		LoanLTVMedium:             request.Body.Metrics.LoanLtv.MediumThreshold,
		LoanLTVHigh:               request.Body.Metrics.LoanLtv.HighThreshold,
	})
	if err != nil {
		return nil, err
	}
	return api.PutPortfolioRiskThresholds200JSONResponse(toAPIRiskThresholds(thresholds)), nil
}

// GetRiskChannels reads the signed-in user's alert channels. Alert channels are
// user-owned, so this resource is not nested under a portfolio.
func (a *API) GetRiskChannels(ctx context.Context, _ api.GetRiskChannelsRequestObject) (api.GetRiskChannelsResponseObject, error) {
	user, _, err := a.currentSession(ctx)
	if err != nil {
		return nil, err
	}
	if a.Risk == nil {
		return nil, ErrNotImplemented
	}
	settings, err := a.Risk.GetChannels(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	return api.GetRiskChannels200JSONResponse(toAPIRiskChannelSettings(settings)), nil
}

// PutRiskChannels saves the signed-in user's alert channels at the expected
// edit version.
func (a *API) PutRiskChannels(ctx context.Context, request api.PutRiskChannelsRequestObject) (api.PutRiskChannelsResponseObject, error) {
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
	settings, err := a.Risk.PutChannels(ctx, user.ID, version, risk.ChannelsInput{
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
	return api.PutRiskChannels200JSONResponse(toAPIRiskChannelSettings(settings)), nil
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

func toAPIRiskThresholds(thresholds risk.Thresholds) api.RiskThresholds {
	out := api.RiskThresholds{
		Metrics: api.RiskMetrics{
			RealLeverage: api.LeverageThresholds{
				MediumThreshold: thresholds.LeverageMedium,
				HighThreshold:   thresholds.LeverageHigh,
			},
			MaintenanceMarginRatio: api.MaintenanceMarginRatioThresholds{
				MediumThreshold: thresholds.MMRMedium,
				HighThreshold:   thresholds.MMRHigh,
			},
			LiquidationDistance: api.LiquidationDistanceThresholds{
				MediumThreshold: thresholds.LiquidationDistanceMedium,
				HighThreshold:   thresholds.LiquidationDistanceHigh,
			},
			LoanLtv: api.LoanLTVThresholds{
				MediumThreshold: thresholds.LoanLTVMedium,
				HighThreshold:   thresholds.LoanLTVHigh,
			},
		},
		Version: int(thresholds.Version), //nolint:gosec // edit versions are bounded small counters
	}
	if thresholds.UpdatedAt != nil {
		out.UpdatedAt = thresholds.UpdatedAt
	}
	return out
}

func toAPIRiskChannelSettings(settings risk.ChannelSettings) api.RiskChannelSettings {
	out := api.RiskChannelSettings{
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
