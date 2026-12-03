package contracttests

import (
	"bufio"
	"encoding/json"
	"fmt"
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
	Stdin    string   `json:"stdin"`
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
//	  Then 建議送到主場，內容是 codex 回的分析；分析回合的指令列符合隔離分析回合；含引號、&、| 與多行的訊息完整出現在 stdin 的 prompt，命令列沒有它
//	       再從控制台在這則建議的討論窗送訊息，討論回合照常回答（討論串與主場都有大腦的回覆）；它的 codex 指令列與主對話的回合相同（帶 bypass、不是唯讀沙盒、掛 MCP），不帶分析回合的隔離旗標
//
// spectra-scenario: go-inbox-advice / Advice analysis on codex
// spectra-scenario: advice-discussion-session / Analysis stays isolated
// spectra-scenario: go-inbox-advice / Codex discussion runs like the home session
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
		harness.ObservedText(500, inboxGroupID, true, "@alice 請確認活動名單範圍 \"A&B\" & echo x | more\n第二行 100% %PATH%", true),
	)
	waitAdviceNotice(t, inst)

	advice := listAdvice(ctx, t, inst)
	if len(advice) != 1 || readString(t, advice[0], "summary") != "codex 分析" {
		t.Fatalf("advice list = %v", advice)
	}
	adviceID := int64(readNumber(t, advice[0], "id"))
	inst.Console.Expect(ctx, t, http.StatusAccepted, http.MethodPost, fmt.Sprintf("/api/inbox/advice/%d/messages", adviceID), map[string]any{"text": "幫我改短一點"})
	harness.Eventually(t, eventTimeout, "the brain answers in the discussion of the advice", func() bool {
		thread := getAdviceThread(ctx, t, inst, adviceID, http.StatusOK)
		messages, _ := thread["messages"].([]any)
		for _, item := range messages {
			if message, _ := item.(map[string]any); message["role"] == "brain" && message["text"] == "ok" {
				return true
			}
		}
		return false
	})
	inst.Bot.WaitDelivered(t, inst.ChatID, "ok", eventTimeout)

	var analysis []codexRun
	for _, run := range readCodexRuns(t, log) {
		if strings.Contains(run.Stdin, "inbox discussion advisor") {
			analysis = append(analysis, run)
		}
	}
	if len(analysis) == 0 {
		t.Fatal("no analysis run reached codex")
	}
	for _, run := range analysis {
		for _, fragment := range []string{`"A&B" & echo x | more`, "第二行 100% %PATH%"} {
			if !strings.Contains(run.Stdin, fragment) {
				t.Errorf("the prompt on stdin lacks %q: %q", fragment, run.Stdin)
			}
		}
		if joined := strings.Join(run.Args, " "); run.Args[len(run.Args)-1] != "-" || strings.Contains(joined, "活動名單") || strings.Contains(joined, "inbox discussion advisor") || !strings.Contains(run.Stdin, "\n") {
			t.Errorf("the prompt is not only on stdin: args %q", run.Args)
		}
		flags := strings.Join(run.Args[:len(run.Args)-1], " ")
		for _, want := range []string{"exec --json --skip-git-repo-check --sandbox read-only", "-c approval_policy=never", "-c web_search=disabled", "--ignore-user-config", "--ephemeral",
			"--disable shell_tool", "--disable unified_exec", "--disable multi_agent", "--disable apps", "--disable plugins", "--disable hooks", "--disable goals", "--disable image_generation", "--disable view_image"} {
			if !strings.Contains(flags, want) {
				t.Errorf("flags lack %q: %s", want, flags)
			}
		}
		if slices.Contains(run.Args, "--dangerously-bypass-approvals-and-sandbox") || slices.Contains(run.Args, "resume") || strings.Contains(flags, "mcp_servers") || run.MCPToken != "" {
			t.Errorf("an analysis turn carries bypass, resume or MCP: %s (token set %v)", flags, run.MCPToken != "")
		}
	}
	var discussion []codexRun
	for _, run := range readCodexRuns(t, log) {
		if strings.Contains(run.Stdin, "幫我改短一點") {
			discussion = append(discussion, run)
		}
	}
	if len(discussion) != 1 {
		t.Fatalf("discussion runs = %d, want 1", len(discussion))
	}
	flags := strings.Join(discussion[0].Args, " ")
	if !slices.Contains(discussion[0].Args, "--dangerously-bypass-approvals-and-sandbox") || strings.Contains(flags, "--sandbox read-only") || strings.Contains(flags, "--ephemeral") || discussion[0].MCPToken == "" {
		t.Errorf("the discussion turn does not run like a home session: %s (token set %v)", flags, discussion[0].MCPToken != "")
	}
}
