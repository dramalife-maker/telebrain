// Package query reads the settings.
package query

import (
	"context"
	"log/slog"

	"telebrain/application/settings/dto"
	settingsdomain "telebrain/domain/settings"
)

// GetConfig returns the stored settings with secrets masked, or the first-run template.
type GetConfig struct {
	repository settingsdomain.Repository
}

// NewGetConfig creates the query.
func NewGetConfig(repository settingsdomain.Repository) *GetConfig {
	return &GetConfig{repository: repository}
}

// Handle loads the settings; a missing, invalid or unreadable store yields the template.
func (query *GetConfig) Handle(ctx context.Context) (dto.GetConfigResult, error) {
	defaults := map[string]string{"brain_briefing": settingsdomain.DefaultBrainBriefing()}

	result, err := query.repository.Load(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "load settings failed", "error", err)
		return buildTemplateResult(defaults, dto.NoticeUnreadable), nil
	}
	switch result.State {
	case settingsdomain.LoadStateLoaded:
		return dto.GetConfigResult{
			Source:      dto.SourceStore,
			Config:      result.Config.Masked(),
			Defaults:    defaults,
			SecretHints: result.Config.SecretHints(),
		}, nil
	case settingsdomain.LoadStateInvalid:
		slog.WarnContext(ctx, "stored settings are invalid", "reason", result.Reason)
		return buildTemplateResult(defaults, dto.NoticeUnreadable), nil
	default:
		return buildTemplateResult(defaults, dto.NoticeFirstRun), nil
	}
}

func buildTemplateResult(defaults map[string]string, notice string) dto.GetConfigResult {
	template := settingsdomain.NewFirstRunConfig()
	return dto.GetConfigResult{
		Source:      dto.SourceTemplate,
		Notice:      &notice,
		Config:      template.Masked(),
		Defaults:    defaults,
		SecretHints: template.SecretHints(),
	}
}
