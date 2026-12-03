package query

import (
	"context"

	settingsdomain "telebrain/domain/settings"
)

// GetAssistantName reads the display name of the assistant for the texts the console is answered with.
type GetAssistantName struct {
	repository settingsdomain.Repository
}

// NewGetAssistantName creates the query.
func NewGetAssistantName(repository settingsdomain.Repository) *GetAssistantName {
	return &GetAssistantName{repository: repository}
}

// Handle is the stored display name, the default one when the settings cannot be read or the query is nil.
func (query *GetAssistantName) Handle(ctx context.Context) string {
	if query == nil {
		return settingsdomain.DefaultAssistantName
	}
	result, err := query.repository.Load(ctx)
	if err != nil {
		return settingsdomain.DefaultAssistantName
	}
	return result.Config.Brain.AssistantName()
}
