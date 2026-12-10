package todosync

import (
	"context"
	"fmt"
	"time"

	"telebrain/application/todosync/query"
	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
	agentservice "telebrain/services/agent"
)

// AgentSuggester has the agent the brain runs on propose the settings of a connector. The prompt carries the tool list
// of an external server, so the turn is an isolated session (new, in a temporary directory, no MCP server, every
// permission refused) and starts only on an agent that passes domain.RequireGated.
type AgentSuggester struct {
	Resolver domain.Resolver
	Settings settingsdomain.Repository
	// Timeout bounds one analysis; zero is query.SuggestTimeout.
	Timeout time.Duration
}

var _ query.Suggester = AgentSuggester{}

// Suggest implements query.Suggester.
func (suggester AgentSuggester) Suggest(ctx context.Context, prompt string) (string, error) {
	loaded, err := suggester.Settings.Load(ctx)
	if err != nil {
		return "", fmt.Errorf("load settings: %w", err)
	}
	brain := loaded.Config.Brain
	if loaded.State != settingsdomain.LoadStateLoaded || brain.Agent == "" {
		return "", fmt.Errorf("找不到設定的 agent: %s", brain.Agent)
	}
	resolved, err := suggester.Resolver.Resolve(ctx, brain.Agent)
	if err != nil {
		return "", err
	}
	if err := domain.RequireGated(brain.Agent, resolved); err != nil {
		return "", err
	}
	if brain.Model != nil {
		resolved.Model = brain.Model
	}
	if brain.Effort != nil {
		resolved.Effort = brain.Effort
	}
	timeout := suggester.Timeout
	if timeout <= 0 {
		timeout = query.SuggestTimeout
	}
	return agentservice.IsolatedTurn{
		DirectoryPrefix: "telebrain-suggest-", Timeout: timeout, Kind: domain.RunTodosyncSuggest,
		OpenFailed: "開啟 ACP 分析 session 失敗：", PromptFailed: "ACP 分析推論失敗：",
	}.Run(ctx, resolved, prompt)
}
