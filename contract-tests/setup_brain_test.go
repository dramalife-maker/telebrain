package contracttests

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// brainCLI is a PATH that holds only a fake claude-agent-acp, with the script and log that fake follows.
type brainCLI struct {
	agent *harness.FakeAgent
	path  string
}

func newBrainCLI(t *testing.T) brainCLI {
	t.Helper()
	path := t.TempDir()
	harness.InstallFakeCommand(t, path, "claude-agent-acp")
	return brainCLI{agent: harness.NewFakeAgent(t, t.TempDir()), path: path}
}

func (cli brainCLI) options(base harness.Options) harness.Options {
	base.PathDirs = []string{cli.path}
	base.ExtraEnv = []string{"FAKEAGENT_SCRIPT=" + cli.agent.ScriptPath, "FAKEAGENT_LOG=" + cli.agent.LogPath}
	return base
}

// kinds are the kinds of the entries the fake CLI logged.
func (cli brainCLI) kinds() string {
	var kinds []string
	for _, entry := range cli.agent.ReadLog() {
		kinds = append(kinds, entry.Kind)
	}
	return strings.Join(kinds, ",")
}

func checkBrain(ctx context.Context, t *testing.T, inst *harness.Instance, profile string, wantStatus int) map[string]any {
	t.Helper()
	return inst.Console.Expect(ctx, t, wantStatus, http.MethodPost, "/settings/api/setup/agents/check", map[string]any{"profile": profile}).DecodeObject(t)
}

func assertBrainList(ctx context.Context, t *testing.T, inst *harness.Instance) {
	t.Helper()
	body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/setup/agents", nil).DecodeObject(t)
	agents := readList(t, body, "agents")
	want := []struct {
		profile, command string
		installed, inbox bool
	}{
		{"claude-code", "claude-agent-acp", true, true},
		{"cursor", "agent", false, false},
		{"agy", "agy", false, false},
		{"kiro", "kiro-cli", false, false},
		{"codex", "codex", false, false},
	}
	if len(agents) != len(want) {
		t.Fatalf("agents = %v", agents)
	}
	for index, expected := range want {
		agent, _ := agents[index].(map[string]any)
		if agent["profile"] != expected.profile || agent["command"] != expected.command || agent["installed"] != expected.installed || agent["inbox_supported"] != expected.inbox {
			t.Fatalf("agent %d = %v, want %+v", index, agent, expected)
		}
	}
}

// Feature: 首次設定的大腦偵測與握手
//
//	Scenario: 設定模式列出五個 profile；對 PATH 上的假 claude-agent-acp 握手成功，只收到 initialize（setup-wizard-brain-step: Brain profile detection API、Brain handshake API）
//	  Given 設定模式的實例，PATH 上只有假 claude-agent-acp
//	  When GET /settings/api/setup/agents，再對 claude-code 做握手
//	  Then 回五個 profile 與安裝狀態、收件匣支援；握手 passed；假 CLI 只記到一次 initialize，沒有 session 也沒有 prompt
func Test_SetupBrain_SetupMode_ListsAndShakesHands(t *testing.T) {
	verifies(t, "setup-wizard", "Brain profile detection API")
	verifies(t, "setup-wizard", "Brain handshake API")
	cli := newBrainCLI(t)
	ctx, inst := startWith(t, cli.options(harness.Options{SetupOnly: true}))

	assertBrainList(ctx, t, inst)
	result := checkBrain(ctx, t, inst, "claude-code", http.StatusOK)

	if result["ok"] != true || result["passed"] != true || result["reason"] != nil {
		t.Fatalf("handshake = %v", result)
	}
	if got := cli.kinds(); got != "initialize" {
		t.Fatalf("the fake CLI logged %q, want one initialize and no session or prompt", got)
	}
}

// Feature: 首次設定的大腦偵測與握手
//
//	Scenario: 指令不存在與初始化失敗回原因，未知 profile 回 400（setup-wizard-brain-step: Command missing）
//	  Given 設定模式的實例，PATH 上只有會讓 initialize 失敗的假 claude-agent-acp
//	  When 對 cursor、claude-code、gemini 做握手
//	  Then cursor 的原因點名指令 agent；claude-code 的原因含 agent 的錯誤且沒有 prompt；gemini 回 400
func Test_SetupBrain_Handshake_ReportsFailures(t *testing.T) {
	verifies(t, "setup-wizard", "Brain handshake API")
	cli := newBrainCLI(t)
	cli.agent.SetScript(t, harness.Script{Initialize: "error"})
	ctx, inst := startWith(t, cli.options(harness.Options{SetupOnly: true}))

	missing := checkBrain(ctx, t, inst, "cursor", http.StatusOK)
	failed := checkBrain(ctx, t, inst, "claude-code", http.StatusOK)
	checkBrain(ctx, t, inst, "gemini", http.StatusBadRequest)

	if reason, _ := missing["reason"].(string); missing["passed"] != false || !strings.Contains(reason, "找不到指令 agent") {
		t.Fatalf("missing command = %v", missing)
	}
	if reason, _ := failed["reason"].(string); failed["passed"] != false || !strings.Contains(reason, "not authenticated") {
		t.Fatalf("failed initialization = %v", failed)
	}
	if got := cli.kinds(); got != "initialize" {
		t.Fatalf("the fake CLI logged %q", got)
	}
}

// Feature: 首次設定的大腦偵測與握手
//
//	Scenario: 假 CLI 不回應時 20 秒逾時並結束行程，不送 prompt（setup-wizard-brain-step: Handshake times out）
//	  Given 設定模式的實例，假 claude-agent-acp 收到 initialize 後只在 loopback 開著一個監聽、不回應
//	  When 對 claude-code 做握手
//	  Then 約 20 秒後回逾時原因；假 CLI 的監聽已連不上（行程已結束）；沒有 session 與 prompt
func Test_SetupBrain_Handshake_TimesOutAndEndsTheProcess(t *testing.T) {
	verifies(t, "setup-wizard", "Brain handshake API")
	cli := newBrainCLI(t)
	cli.agent.SetScript(t, harness.Script{Initialize: "silent"})
	ctx, inst := startWith(t, cli.options(harness.Options{SetupOnly: true}))

	started := time.Now()
	result := checkBrain(ctx, t, inst, "claude-code", http.StatusOK)
	elapsed := time.Since(started)

	if reason, _ := result["reason"].(string); result["passed"] != false || !strings.Contains(reason, "握手逾時") {
		t.Fatalf("handshake = %v", result)
	}
	if elapsed < 20*time.Second {
		t.Fatalf("the handshake gave up after %s, want the 20 second limit", elapsed)
	}
	if got := cli.kinds(); got != "initialize" {
		t.Fatalf("the fake CLI logged %q", got)
	}
	address := cli.agent.ReadLog()[0].Text
	harness.Eventually(t, eventTimeout, "the fake CLI process to end", func() bool {
		connection, err := net.DialTimeout("tcp", address, time.Second)
		if err != nil {
			return true
		}
		_ = connection.Close()
		return false
	})
}

// Feature: 首次設定的大腦偵測與握手
//
//	Scenario: 執行模式也提供偵測與握手（setup-wizard-brain-step: Brain profile detection API）
//	  Given 運作中的實例，大腦用第二個 Provider，Claude Code 的預設 Provider 沒有改過；PATH 上只有假 claude-agent-acp
//	  When GET /settings/api/setup/agents，再對 claude-code 做握手
//	  Then 回五個 profile；握手 passed
func Test_SetupBrain_RunningMode_ServesTheSameAPI(t *testing.T) {
	verifies(t, "setup-wizard", "Brain profile detection API")
	cli := newBrainCLI(t)
	brain := harness.NewFakeAgent(t, t.TempDir())
	ctx, inst := startWith(t, cli.options(harness.Options{Agent: brain, MutateConfig: func(config map[string]any) {
		id := harness.AddProvider(config, "claude-code", "Claude Code (2)", brain)
		providers := readList(t, config, "providers")
		untouched, _ := providers[0].(map[string]any)
		untouched["command"], untouched["args"] = "", nil
		readObject(t, readObject(t, config, "agents"), "fake")["provider_id"] = id
	}}))

	assertBrainList(ctx, t, inst)
	if result := checkBrain(ctx, t, inst, "claude-code", http.StatusOK); result["passed"] != true {
		t.Fatalf("handshake = %v", result)
	}
}
