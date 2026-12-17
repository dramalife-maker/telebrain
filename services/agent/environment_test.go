package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/agent"
)

// reportFileEnv turns the test binary into an agent CLI that writes what it was started with to the named file and
// leaves.
const reportFileEnv = "TELEBRAIN_TEST_AGENT_REPORT"

type startReport struct {
	Args       []string
	ConfigDir  string
	Inherited  string
	TokenValue string
}

func TestMain(m *testing.M) {
	if mode := os.Getenv(modelCLIEnv); mode != "" {
		runModelCLI(mode)
	}
	if path := os.Getenv(reportFileEnv); path != "" {
		encoded, _ := json.Marshal(startReport{
			Args: os.Args[1:], ConfigDir: os.Getenv("CLAUDE_CONFIG_DIR"),
			Inherited: os.Getenv("TELEBRAIN_TEST_INHERITED"), TokenValue: os.Getenv("TELEBRAIN_MCP_TOKEN"),
		})
		_ = os.WriteFile(path, encoded, 0o600)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// reportingProvider is a provider of kind that starts the test binary with a config folder variable.
func reportingProvider(kind settingsdomain.ProfileName, report string) settingsdomain.ProviderConfig {
	return settingsdomain.ProviderConfig{
		ID: 1, Kind: kind, Name: "reporting", Command: os.Args[0], Args: []string{"--from-provider"},
		Env: settingsdomain.EnvVars{reportFileEnv: report, "CLAUDE_CONFIG_DIR": `D:\claude-work`, "TELEBRAIN_MCP_TOKEN": "from-provider"},
	}
}

func readReport(t *testing.T, path string) startReport {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("the agent process did not start: %v", err)
	}
	var report startReport
	if err := json.Unmarshal(content, &report); err != nil {
		t.Fatal(err)
	}
	return report
}

// Feature: 啟動 agent
//
//	Scenario: Provider 的指令、參數與環境變數進到 agent 行程（settings-sqlite-store: AI Providers hold how a tool is launched）
//	  Given 指向回報用假 agent 的 claude-code 與 codex Provider，父行程另有自己的 CLAUDE_CONFIG_DIR 與一個無關的變數
//	  When 以 resolver 解析 agent，ACP 開 session、codex 送一則訊息
//	  Then 子行程收到 Provider 的參數與環境變數（蓋過父行程的同名值），父行程其他變數仍在
//
// spectra-scenario: settings-sqlite-store / Provider environment reaches the agent process
func Test_Resolver_ProviderEnvironment_ReachesTheAgentProcess(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "from-parent")
	t.Setenv("TELEBRAIN_TEST_INHERITED", "yes")
	for _, kind := range []settingsdomain.ProfileName{settingsdomain.ProfileClaudeCode, settingsdomain.ProfileCodex} {
		t.Run(string(kind), func(t *testing.T) {
			report := filepath.Join(t.TempDir(), "report.json")
			settings := loaded([]settingsdomain.ProviderConfig{reportingProvider(kind, report)}, map[string]settingsdomain.AgentConfig{"worker": {ProviderID: 1, Enabled: true}})
			resolved, err := agent.NewResolver(settings, nil).Resolve(t.Context(), "worker")
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()

			session, openErr := resolved.Backend.Open(ctx, domain.OpenOptions{Cwd: t.TempDir(), Mode: domain.ModeAuto,
				MCPServers: []domain.MCPServer{{Name: "telebrain", URL: "http://127.0.0.1:1/mcp", Token: "run-token"}}})
			if openErr == nil {
				_, _ = session.Prompt(ctx, "hi")
				_ = session.Close(ctx)
			}

			got := readReport(t, report)
			if got.ConfigDir != `D:\claude-work` || got.Inherited != "yes" || len(got.Args) == 0 || got.Args[0] != "--from-provider" {
				t.Fatalf("report = %+v", got)
			}
			// codex takes the MCP token from the environment; the token of the run must win over a provider variable
			if kind == settingsdomain.ProfileCodex && got.TokenValue != "run-token" {
				t.Fatalf("token = %q", got.TokenValue)
			}
		})
	}
}

// providerList is a provider source with fixed providers.
type providerList struct {
	providers []settingsdomain.ProviderConfig
	err       error
}

func (list providerList) Providers(context.Context) ([]settingsdomain.ProviderConfig, error) {
	return list.providers, list.err
}

// Feature: 啟動 agent
//
//	Scenario: 設定精靈的握手使用該 kind 的預設 Provider
//	  Given 同一個 kind 有兩個 Provider，id 小的指向回報用假 agent
//	  When 對 claude-code 與 codex 握手
//	  Then 啟動的是 id 小的那個，帶它的參數與環境變數
//
// spectra-scenario: settings-sqlite-store / Provider environment reaches the agent process
func Test_Prober_Handshake_UsesTheDefaultProvider(t *testing.T) {
	for _, kind := range []settingsdomain.ProfileName{settingsdomain.ProfileClaudeCode, settingsdomain.ProfileCodex} {
		t.Run(string(kind), func(t *testing.T) {
			report := filepath.Join(t.TempDir(), "report.json")
			other := settingsdomain.ProviderConfig{ID: 9, Kind: kind, Name: "other", Command: "telebrain-no-such-command"}
			prober := agent.NewProber(agent.ProberOptions{Providers: providerList{providers: []settingsdomain.ProviderConfig{other, reportingProvider(kind, report)}}})

			_ = prober.Handshake(t.Context(), kind)

			got := readReport(t, report)
			if got.ConfigDir != `D:\claude-work` || len(got.Args) == 0 || got.Args[0] != "--from-provider" {
				t.Fatalf("report = %+v", got)
			}
		})
	}
}

// Feature: 大腦偵測
//
//	Scenario: 是否安裝看預設 Provider 的指令
//	  Given claude-code 的預設 Provider 改用另一個指令，PATH 上只有那個指令
//	  When 偵測
//	  Then claude-code 已安裝且回報該指令；沒有 Provider 的 kind 用 kind 預設指令
func Test_Prober_Detect_UsesTheDefaultProviderCommand(t *testing.T) {
	providers := providerList{providers: []settingsdomain.ProviderConfig{{ID: 1, Kind: settingsdomain.ProfileClaudeCode, Name: "Claude Code", Command: "my-claude"}}}
	prober := agent.NewProber(agent.ProberOptions{LookPath: onPath("my-claude", "agent"), Providers: providers})

	got := prober.Detect(t.Context())

	want := []settingsdomain.BrainProfile{
		{Profile: settingsdomain.ProfileClaudeCode, Command: "my-claude", Installed: true, SupportsInbox: true},
		{Profile: settingsdomain.ProfileCursor, Command: "agent", Installed: true, SupportsInbox: false},
	}
	if len(got) != 4 || !reflect.DeepEqual(got[:2], want) {
		t.Fatalf("profiles = %+v", got)
	}
}

// Feature: 大腦偵測
//
//	Scenario: 讀不到 Provider 時偵測用預設值，握手回報讀不到
//	  Given 讀取 Provider 失敗
//	  When 偵測與握手
//	  Then 偵測照 kind 預設指令回四項；握手失敗並說明讀不到 AI Provider 設定
func Test_Prober_UnreadableProviders(t *testing.T) {
	prober := agent.NewProber(agent.ProberOptions{LookPath: onPath("claude-agent-acp"), Providers: providerList{err: errors.New("disk")}})

	got := prober.Detect(t.Context())
	err := prober.Handshake(t.Context(), settingsdomain.ProfileClaudeCode)

	if len(got) != 4 || got[0].Command != "claude-agent-acp" || !got[0].Installed {
		t.Fatalf("profiles = %+v", got)
	}
	if err == nil || err.Error() != "讀不到 AI Provider 設定" {
		t.Fatalf("handshake = %v", err)
	}
}
