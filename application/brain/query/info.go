// Package query holds the brain information read use case.
package query

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"telebrain/domain/session"
	settingsdomain "telebrain/domain/settings"
)

// Sources of the agent the brain runs.
const (
	SourceSession = "session"
	SourceConfig  = "config"
)

// ErrNoSettings is asking before the settings were saved.
var ErrNoSettings = errors.New("尚未建立設定")

// SessionReader reads the session record of a conversation; nil when it has none.
type SessionReader interface {
	Handle(ctx context.Context, chatID string, threadID *string) (*session.Record, error)
}

// Info is the agent and model the brain of the home conversation runs with.
type Info struct {
	Agent  string
	Model  *string
	Source string
}

// GetBrainInfo tells which agent the home conversation runs with.
type GetBrainInfo struct {
	settings settingsdomain.Repository
	sessions SessionReader
}

// NewGetBrainInfo creates the query.
func NewGetBrainInfo(settings settingsdomain.Repository, sessions SessionReader) *GetBrainInfo {
	return &GetBrainInfo{settings: settings, sessions: sessions}
}

// Handle reads the agent of the session the home conversation has, else the agent of the settings. The model is the
// one of that agent while it is an enabled agent of the settings; when it is not, the model of the settings only if the
// agent is the configured one. Settings that were not saved are ErrNoSettings.
func (query *GetBrainInfo) Handle(ctx context.Context) (Info, error) {
	result, err := query.settings.Load(ctx)
	if err != nil {
		return Info{}, fmt.Errorf("load settings: %w", err)
	}
	if result.State == settingsdomain.LoadStateEmpty {
		return Info{}, ErrNoSettings
	}
	if result.State == settingsdomain.LoadStateInvalid {
		return Info{}, fmt.Errorf("設定無效：%s", result.Reason)
	}
	config := result.Config
	var thread *string
	if config.Chat.HomeThreadID != nil {
		text := strconv.FormatInt(*config.Chat.HomeThreadID, 10)
		thread = &text
	}
	record, err := query.sessions.Handle(ctx, strconv.FormatInt(config.Chat.GroupID, 10), thread)
	if err != nil {
		return Info{}, fmt.Errorf("read session: %w", err)
	}
	info := Info{Agent: config.Brain.Agent, Source: SourceConfig}
	if record != nil {
		info.Source = SourceSession
		if record.Agent != nil {
			info.Agent = *record.Agent
		}
	}
	info.Model = modelOf(config, info.Agent)
	return info, nil
}

// ConfigInfo is the agent of the settings and its model, for when the session record cannot be read.
func ConfigInfo(config settingsdomain.Config) Info {
	return Info{Agent: config.Brain.Agent, Model: modelOf(config, config.Brain.Agent), Source: SourceConfig}
}

// modelOf is the model of agent while it is an enabled agent of the settings; when it is not, the model of the settings
// only if the agent is the configured one.
func modelOf(config settingsdomain.Config, agent string) *string {
	if configured, isConfigured := config.Agents[agent]; isConfigured && configured.Enabled {
		return configured.Model
	}
	if agent == config.Brain.Agent {
		return config.Brain.Model
	}
	return nil
}
