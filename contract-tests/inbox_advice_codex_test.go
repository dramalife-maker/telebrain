package contracttests

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// codexRun is one line of the run log of the fake codex.
type codexRun struct {
	Args     []string `json:"args"`
	MCPToken string   `json:"mcp_token"`
}

func readCodexRuns(t *testing.T, path string) []codexRun {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("the fake codex never ran: %v", err)
	}
	defer file.Close()
	var runs []codexRun
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1<<22)
	for scanner.Scan() {
		var run codexRun
		if err := json.Unmarshal(scanner.Bytes(), &run); err != nil {
			t.Fatalf("run log line %q: %v", scanner.Text(), err)
		}
		runs = append(runs, run)
	}
	return runs
}

// Feature: codex 做主動建議分析
//
//	Scenario: 大腦是 codex 時主動建議照常產生，分析回合帶唯讀沙盒與停用工具的旗標，不帶 bypass、不掛 MCP、不 resume（go-inbox-advice: Codex runs isolated inbox analysis turns without shell or write access）
//	  Given 開了主動建議、大腦換成假 codex 的實例
//	  When 白名單群組來了一則點名訊息並跑一次建議
//	  Then 建議送到主場，內容是 codex 回的分析；分析回合的指令列符合隔離分析回合
//
// spectra-scenario: go-inbox-advice / Advice analysis on codex
func Test_Inbox_Advice_AnalyzedByCodex(t *testing.T) {
	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	log := filepath.Join(t.TempDir(), "codex-runs.jsonl")
	config := loadConfigObject(ctx, t, inst)
	providers, _ := config["providers"].([]any)
	const providerID = 99
	config["providers"] = append(providers, map[string]any{
		"id": providerID, "kind": "codex", "name": "Codex fake", "command": harness.BuildFakeCodex(t), "args": []string{},
		"env": map[string]any{"FAKECODEX_LOG": log},
	})
	agents, _ := config["agents"].(map[string]any)
	agents["codex-analysis"] = map[string]any{"provider_id": providerID, "enabled": true}
	brain, _ := config["brain"].(map[string]any)
	brain["agent"] = "codex-analysis"
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPut, "/settings/api/config", config)

	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(500, inboxGroupID, true, "@alice 請確認活動名單範圍", true),
	)
	waitAdviceNotice(t, inst)

	advice := listAdvice(ctx, t, inst)
	if len(advice) != 1 || readString(t, advice[0], "summary") != "codex 分析" {
		t.Fatalf("advice list = %v", advice)
	}
	var analysis []codexRun
	for _, run := range readCodexRuns(t, log) {
		if strings.Contains(run.Args[len(run.Args)-1], "inbox discussion advisor") {
			analysis = append(analysis, run)
		}
	}
	if len(analysis) == 0 {
		t.Fatal("no analysis run reached codex")
	}
	for _, run := range analysis {
		flags := strings.Join(run.Args[:len(run.Args)-1], " ")
		for _, want := range []string{"exec --json --skip-git-repo-check --sandbox read-only", `-c approval_policy="never"`, `-c web_search="disabled"`, "--ignore-user-config", "--ephemeral",
			"--disable shell_tool", "--disable unified_exec", "--disable multi_agent", "--disable apps", "--disable plugins", "--disable hooks", "--disable goals", "--disable image_generation", "--disable view_image"} {
			if !strings.Contains(flags, want) {
				t.Errorf("flags lack %q: %s", want, flags)
			}
		}
		if slices.Contains(run.Args, "--dangerously-bypass-approvals-and-sandbox") || slices.Contains(run.Args, "resume") || strings.Contains(flags, "mcp_servers") || run.MCPToken != "" {
			t.Errorf("an analysis turn carries bypass, resume or MCP: %s (token set %v)", flags, run.MCPToken != "")
		}
	}
}
