package agent_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/agent"
	"telebrain/services/agent/acp"
	"telebrain/services/agent/codex"
)

// underlying is the backend a resolved one logs the turns of.
func underlying(backend domain.Backend) domain.Backend {
	if logged, ok := backend.(interface{ Unwrap() domain.Backend }); ok {
		return logged.Unwrap()
	}
	return backend
}

type storedSettings struct {
	result settingsdomain.LoadResult
	err    error
}

func (stored storedSettings) Load(context.Context) (settingsdomain.LoadResult, error) {
	return stored.result, stored.err
}

func (storedSettings) Save(context.Context, settingsdomain.Config) error { return nil }

func loaded(providers []settingsdomain.ProviderConfig, agents map[string]settingsdomain.AgentConfig) storedSettings {
	return storedSettings{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: settingsdomain.Config{Providers: providers, Agents: agents}}}
}

// providerIDs are the ids of the default providers by kind.
var providerIDs = map[settingsdomain.ProfileName]int64{
	settingsdomain.ProfileClaudeCode: 1, settingsdomain.ProfileCursor: 2, settingsdomain.ProfileAgy: 3,
	settingsdomain.ProfileCodex: 5,
}

// Feature: agent 解析
//
//	Scenario: 依設定的 agent 列建立 backend（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 啟用的 claude-code agent（帶 model 與 effort）、停用的 agent、kind 未支援的 agent、Provider 不存在的 agent
//	  When 依名稱解析啟用的、停用的、不存在的、未支援的、設定載入失敗與尚未設定
//	  Then 啟用的取得 backend 與 model、effort；其餘回對應錯誤文字
//
// spectra-scenario: go-agent-backends / Unregistered profile is reported
func Test_Resolver_Resolve_Table(t *testing.T) {
	model, effort := "opus", "high"
	providers := []settingsdomain.ProviderConfig{
		{ID: 1, Kind: settingsdomain.ProfileClaudeCode, Name: "Claude Code", Command: "fake-agent"},
		{ID: 8, Kind: settingsdomain.ProfileName("later"), Name: "Later"},
	}
	agents := map[string]settingsdomain.AgentConfig{
		"on":    {ProviderID: 1, Enabled: true, Model: &model, Effort: &effort},
		"off":   {ProviderID: 1, Enabled: false},
		"later": {ProviderID: 8, Enabled: true},
		"lost":  {ProviderID: 99, Enabled: true},
	}
	tests := []struct {
		name      string
		settings  storedSettings
		agentName string
		wantError string
	}{
		{name: "enabled", settings: loaded(providers, agents), agentName: "on"},
		{name: "disabled", settings: loaded(providers, agents), agentName: "off", wantError: `agent "off" 已停用`},
		{name: "missing", settings: loaded(providers, agents), agentName: "nope", wantError: `找不到 agent "nope"`},
		{name: "profile that is not registered", settings: loaded(providers, agents), agentName: "later", wantError: `agent profile "later" 尚未支援`},
		{name: "provider that does not exist", settings: loaded(providers, agents), agentName: "lost", wantError: `agent "lost" 指到不存在的 AI Provider`},
		{name: "settings unreadable", settings: storedSettings{err: errors.New("disk")}, agentName: "on", wantError: "load settings: disk"},
		{name: "not configured yet", settings: storedSettings{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}}, agentName: "on", wantError: `找不到 agent "on"`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			resolved, err := agent.NewResolver(testCase.settings, nil).Resolve(t.Context(), testCase.agentName)

			if testCase.wantError != "" {
				if err == nil || err.Error() != testCase.wantError {
					t.Fatalf("err = %v, want %q", err, testCase.wantError)
				}
				return
			}
			if err != nil || resolved.Backend == nil || resolved.Model == nil || *resolved.Model != "opus" || resolved.Effort == nil || *resolved.Effort != "high" {
				t.Fatalf("resolved = %+v err = %v", resolved, err)
			}
		})
	}
}

// Feature: agent 解析
//
//	Scenario: claude-code、cursor、agy 都解析成 backend 並帶 model 與 effort（go-agent-registry: Agent backends are resolved through a registry）
//	  Given 啟用的 claude-code、cursor、agy agent，各帶 model 與 effort
//	  When 依名稱解析
//	  Then 每個都得到 backend 與該 agent 的 model、effort
//
// spectra-scenario: go-agent-backends / Supported profiles resolve to a backend
func Test_Resolver_Resolve_RegisteredProfiles_Table(t *testing.T) {
	model, effort := "m1", "high"
	for _, profile := range []settingsdomain.ProfileName{settingsdomain.ProfileClaudeCode, settingsdomain.ProfileCursor, settingsdomain.ProfileAgy} {
		t.Run(string(profile), func(t *testing.T) {
			settings := loaded(settingsdomain.DefaultProviders(), map[string]settingsdomain.AgentConfig{
				"worker": {ProviderID: providerIDs[profile], Enabled: true, Model: &model, Effort: &effort},
			})

			resolved, err := agent.NewResolver(settings, nil).Resolve(t.Context(), "worker")

			if err != nil || resolved.Backend == nil || resolved.Model == nil || *resolved.Model != "m1" || resolved.Effort == nil || *resolved.Effort != "high" {
				t.Fatalf("resolved = %+v err = %v", resolved, err)
			}
		})
	}
}

// Feature: agent 解析
//
//	Scenario: 指令與參數來自 Provider，空的用 kind 預設（go-agent-registry: Agent backends are resolved through a registry、Profile defaults have a single source）
//	  Given 沒填指令與參數的 cursor、agy、claude-code Provider，以及兩者都有填、args 是空清單的 cursor Provider
//	  When 解析引用它們的 agent 並讀 backend 的指令列
//	  Then 沒填的使用預設（agent acp、agy acp、claude-agent-acp --allowedTools mcp__*），有填的使用填寫的值
//
// spectra-scenario: settings-sqlite-store / Null args_json uses kind defaults
// spectra-scenario: settings-sqlite-store / Empty array args_json is explicit
// spectra-scenario: go-agent-backends / Empty command and arguments use the profile defaults
func Test_Resolver_Resolve_UsesProfileDefaults_Table(t *testing.T) {
	tests := []struct {
		name     string
		provider settingsdomain.ProviderConfig
		want     string
	}{
		{name: "cursor default", provider: settingsdomain.ProviderConfig{Kind: settingsdomain.ProfileCursor}, want: "agent acp"},
		{name: "agy default", provider: settingsdomain.ProviderConfig{Kind: settingsdomain.ProfileAgy}, want: "agy acp"},
		{name: "claude default", provider: settingsdomain.ProviderConfig{Kind: settingsdomain.ProfileClaudeCode}, want: "claude-agent-acp --allowedTools mcp__*"},
		{name: "explicit", provider: settingsdomain.ProviderConfig{Kind: settingsdomain.ProfileCursor, Command: "my-agent", Args: []string{"--custom"}}, want: "my-agent --custom"},
		{name: "no args", provider: settingsdomain.ProviderConfig{Kind: settingsdomain.ProfileCursor, Args: []string{}}, want: "agent"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			testCase.provider.ID = 6
			settings := loaded([]settingsdomain.ProviderConfig{testCase.provider}, map[string]settingsdomain.AgentConfig{"worker": {ProviderID: 6, Enabled: true}})

			resolved, err := agent.NewResolver(settings, nil).Resolve(t.Context(), "worker")

			backend, isACP := underlying(resolved.Backend).(*acp.Backend)
			if err != nil || !isACP || strings.Join(backend.CommandLine(), " ") != testCase.want {
				t.Fatalf("backend = %+v err = %v, want %q", resolved.Backend, err, testCase.want)
			}
		})
	}
}

// Feature: agent 解析
//
//	Scenario: codex agent 解析成 codex 後端，指令預設為 codex（go-codex-headless: Codex is a registered agent profile）
//	  Given 啟用的 codex agent，沒填指令，model 是 gpt-5
//	  When 依名稱解析
//	  Then 得到 codex 後端與 model gpt-5，指令列是 codex 且沒有額外參數
func Test_Resolver_Resolve_CodexProfile(t *testing.T) {
	model := "gpt-5"
	settings := loaded(settingsdomain.DefaultProviders(), map[string]settingsdomain.AgentConfig{"reviewer": {ProviderID: 5, Enabled: true, Model: &model}})

	resolved, err := agent.NewResolver(settings, nil).Resolve(t.Context(), "reviewer")

	if _, isLogged := resolved.Backend.(interface{ Unwrap() domain.Backend }); !isLogged {
		t.Fatalf("the resolved backend does not log its turns: %T", resolved.Backend)
	}
	backend, isCodex := underlying(resolved.Backend).(*codex.Backend)
	if err != nil || !isCodex || strings.Join(backend.CommandLine(), " ") != "codex" || resolved.Model == nil || *resolved.Model != "gpt-5" || resolved.Provider != "Codex" {
		t.Fatalf("resolved = %+v err = %v", resolved, err)
	}
}

// Feature: agent 解析
//
//	Scenario: codex 後端一律 bypass 權限，被標為不尊重閘門；ACP 後端放行（go-inbox-advice: Untrusted inbox content never reaches an ungated agent）
//	  Given 啟用的 codex agent 與 claude-code agent
//	  When 解析後檢查能否處理不可信內容
//	  Then codex 回 ErrUngatedAgent 且錯誤點名該 agent；claude-code 沒有錯誤
func Test_Resolver_CodexIsNotGated(t *testing.T) {
	agents := map[string]settingsdomain.AgentConfig{
		"codex-main": {ProviderID: 5, Enabled: true},
		"claude":     {ProviderID: 1, Enabled: true},
	}
	resolver := agent.NewResolver(loaded(settingsdomain.DefaultProviders(), agents), nil)

	codexResolved, codexErr := resolver.Resolve(t.Context(), "codex-main")
	claudeResolved, claudeErr := resolver.Resolve(t.Context(), "claude")

	ungated := domain.RequireGated("codex-main", codexResolved)
	if codexErr != nil || claudeErr != nil || !errors.Is(ungated, domain.ErrUngatedAgent) || !strings.Contains(ungated.Error(), `"codex-main"`) || domain.RequireGated("claude", claudeResolved) != nil {
		t.Fatalf("codex %v / claude %v, ungated %v", codexErr, claudeErr, ungated)
	}
}

// Feature: 工作室的 AI Provider
//
//	Scenario: 依 Provider 編號解析，不經過 agent：用那個 Provider 的指令；Provider 不存在或不是 claude-code 的回 ErrProviderUnusable 並點名
//	  Given 沒有任何 agent；Provider 6 是 claude-code 帶自訂指令、Provider 5 是 codex
//	  When 解析 6、5、99，並檢查 6、5、99
//	  Then 6 得到 acp 後端、Provider 名稱與自訂指令列、model 與 effort 為空；5 與 99 的錯誤包著 ErrProviderUnusable，文字點名「Codex」與 #99；檢查給同樣的結果
//
// spectra-scenario: studios / Studio works without an agent named claude-code
// spectra-scenario: studios / Provider of another kind is refused
func Test_Resolver_ResolveProvider_NeedsNoAgentAndOnlyClaudeCode(t *testing.T) {
	providers := []settingsdomain.ProviderConfig{
		{ID: 6, Kind: settingsdomain.ProfileClaudeCode, Name: "Claude 工作室", Command: "my-claude", Args: []string{"--x"}},
		{ID: 5, Kind: settingsdomain.ProfileCodex, Name: "Codex"},
	}
	resolver := agent.NewResolver(loaded(providers, nil), nil)

	resolved, err := resolver.ResolveProvider(t.Context(), 6)
	_, codexErr := resolver.ResolveProvider(t.Context(), 5)
	_, missingErr := resolver.ResolveProvider(t.Context(), 99)

	backend, isACP := underlying(resolved.Backend).(*acp.Backend)
	if err != nil || !isACP || strings.Join(backend.CommandLine(), " ") != "my-claude --x" || resolved.Provider != "Claude 工作室" || resolved.Model != nil || resolved.Effort != nil {
		t.Fatalf("resolved %+v, %v", resolved, err)
	}
	if !errors.Is(codexErr, domain.ErrProviderUnusable) || !strings.Contains(codexErr.Error(), "Codex") || !errors.Is(missingErr, domain.ErrProviderUnusable) || !strings.Contains(missingErr.Error(), "#99") {
		t.Errorf("codex %v, missing %v", codexErr, missingErr)
	}
	if resolver.CheckProvider(t.Context(), 6) != nil || !errors.Is(resolver.CheckProvider(t.Context(), 5), domain.ErrProviderUnusable) || !errors.Is(resolver.CheckProvider(t.Context(), 99), domain.ErrProviderUnusable) {
		t.Error("CheckProvider disagrees with ResolveProvider")
	}
}
