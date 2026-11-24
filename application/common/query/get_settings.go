// Package query holds read use cases shared by several features.
package query

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	settingsdomain "telebrain/domain/settings"
)

// GetExternalDestination returns the name of the external todo destination of the inbox, or nil.
type GetExternalDestination struct {
	repository settingsdomain.Repository
}

// NewGetExternalDestination creates the query.
func NewGetExternalDestination(repository settingsdomain.Repository) *GetExternalDestination {
	return &GetExternalDestination{repository: repository}
}

// Handle returns the destination name when the inbox writes todos to an external MCP service.
func (query *GetExternalDestination) Handle(ctx context.Context) (*string, error) {
	result, err := query.repository.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	if result.State != settingsdomain.LoadStateLoaded || result.Config.Inbox.TodoDestination != settingsdomain.TodoDestinationMCPAgent {
		return nil, nil
	}
	name := strings.TrimSpace(result.Config.Inbox.TodoMCPName)
	if name == "" {
		return nil, nil
	}
	return &name, nil
}

// GetChatLabels returns the display labels of the allowed chats.
type GetChatLabels struct {
	repository settingsdomain.Repository
}

// NewGetChatLabels creates the query.
func NewGetChatLabels(repository settingsdomain.Repository) *GetChatLabels {
	return &GetChatLabels{repository: repository}
}

// Handle returns the non-blank label of each allowed chat by chat id; no labels while the settings are unusable.
func (query *GetChatLabels) Handle(ctx context.Context) (map[string]string, error) {
	result, err := query.repository.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	labels := map[string]string{}
	if result.State != settingsdomain.LoadStateLoaded {
		return labels, nil
	}
	for chatID, access := range result.Config.Chat.Allowed {
		if access.Label != nil && strings.TrimSpace(*access.Label) != "" {
			labels[strconv.FormatInt(chatID, 10)] = *access.Label
		}
	}
	return labels, nil
}
