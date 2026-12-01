package codex_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/codex"
)

// isolationFlags are the flags every isolated analysis turn carries between --skip-git-repo-check and -C.
const isolationFlags = `--sandbox read-only -c approval_policy=never -c web_search=disabled --ignore-user-config --ignore-rules --ephemeral` +
	" --disable shell_tool --disable unified_exec --disable multi_agent --disable apps --disable plugins --disable hooks --disable goals --disable image_generation --disable view_image"

func isolatedOptions(cwd string) domain.OpenOptions {
	model := "gpt-5"
	return domain.OpenOptions{
		Cwd: cwd, Model: &model, IsolatedAnalysis: true, AskBeforeEveryTool: true,
		MCPServers: []domain.MCPServer{{Name: "telebrain", URL: "http://127.0.0.1:1/mcp", Token: "resident-token"}},
	}
}

// Feature: codex 的隔離分析回合
//
//	Scenario: 隔離分析回合用唯讀沙盒、不徵詢、停用內建工具、不讀使用者設定，不帶 bypass，也不掛 MCP（go-inbox-advice: Codex runs isolated inbox analysis turns without shell or write access）
//	  Given 帶了自訂基本參數的 codex 後端，與帶著 telebrain MCP 伺服器的隔離分析回合
//	  When 送出 prompt
//	  Then 指令列正是 exec 加上隔離旗標、-m 與 -；沒有基本參數、沒有 bypass、沒有工作目錄；行程在該目錄執行、沒有 MCP token 環境變數
//
// spectra-scenario: go-inbox-advice / Advice analysis on codex
// spectra-scenario: go-inbox-advice / No file is changed
func Test_Backend_IsolatedAnalysis_CommandLine(t *testing.T) {
	t.Setenv("TELEBRAIN_MCP_TOKEN", "")
	h := newHarness(t, nil)
	backend := codex.NewBackend(h.backend.CommandLine()[0], []string{"--dangerously-bypass-approvals-and-sandbox", "--enable", "shell_tool"})
	workDir := t.TempDir()
	session, err := backend.Open(t.Context(), isolatedOptions(workDir))
	if err != nil {
		t.Fatal(err)
	}

	finished, err := session.Prompt(t.Context(), "analyze")

	want := "exec --json --skip-git-repo-check " + isolationFlags + " -m gpt-5 -"
	calls := h.calls()
	if err != nil || finished.StopReason != "end_turn" || len(calls) != 1 || strings.Join(calls[0].Args, " ") != want || calls[0].Stdin != "analyze" {
		t.Fatalf("finished %+v err %v calls %+v\nwant %q", finished, err, calls, want)
	}
	if !sameDirectory(calls[0].Cwd, workDir) {
		t.Fatalf("working directory = %q, want %q", calls[0].Cwd, workDir)
	}
	if calls[0].Token != "" || len(calls[0].TokenEnv) > 1 || slices.Contains(calls[0].Args, "--dangerously-bypass-approvals-and-sandbox") {
		t.Fatalf("token %q env %v", calls[0].Token, calls[0].TokenEnv)
	}
}

// Feature: codex 的隔離分析回合
//
//	Scenario: 隔離分析回合永遠開新的 thread，也不能被接續（go-inbox-advice: Codex runs isolated inbox analysis turns without shell or write access）
//	  Given 隔離分析的 session
//	  When 送兩個 prompt；另外以 thread id 恢復成隔離分析回合
//	  Then 兩個行程都是新的 exec；session id 一直是空的；恢復回 ErrUngatedAgent
func Test_Backend_IsolatedAnalysis_NeverResumes(t *testing.T) {
	h := newHarness(t, nil)
	session, err := h.backend.Open(t.Context(), isolatedOptions(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}

	_, firstErr := session.Prompt(t.Context(), "one")
	_, secondErr := session.Prompt(t.Context(), "two")
	_, resumeErr := h.backend.Resume(t.Context(), "T1", isolatedOptions(t.TempDir()))

	calls := h.calls()
	if firstErr != nil || secondErr != nil || session.ID() != "" || len(calls) != 2 || slices.Contains(calls[1].Args, "resume") {
		t.Fatalf("errors %v %v id %q calls %+v", firstErr, secondErr, session.ID(), calls)
	}
	if !errors.Is(resumeErr, domain.ErrUngatedAgent) {
		t.Fatalf("resume error = %v", resumeErr)
	}
}

// Feature: codex 的隔離分析回合
//
//	Scenario: 要求每個工具都徵詢的其他回合，codex 在啟動前拒絕（go-inbox-advice: Codex runs isolated inbox analysis turns without shell or write access）
//	  Given 要求每個工具都徵詢、不是隔離分析的回合
//	  When 開新與恢復
//	  Then 都回 ErrUngatedAgent，沒有啟動行程
func Test_Backend_AskBeforeEveryTool_Refused(t *testing.T) {
	h := newHarness(t, nil)
	options := domain.OpenOptions{Cwd: t.TempDir(), AskBeforeEveryTool: true}

	_, openErr := h.backend.Open(t.Context(), options)
	_, resumeErr := h.backend.Resume(t.Context(), "T1", options)

	if !errors.Is(openErr, domain.ErrUngatedAgent) || !errors.Is(resumeErr, domain.ErrUngatedAgent) || len(h.calls()) != 0 {
		t.Fatalf("open %v resume %v calls %d", openErr, resumeErr, len(h.calls()))
	}
}

// Feature: codex 的閘門宣告
//
//	Scenario: codex 只能做隔離分析回合：不尊重權限閘門，其他不可信回合照舊拒絕（go-inbox-advice: Codex runs isolated inbox analysis turns without shell or write access）
//	  Given codex 後端
//	  When 檢查分析回合與其他不可信回合
//	  Then 分析回合通過，其他回 ErrUngatedAgent
//
// spectra-scenario: go-inbox-advice / Discussion still refused
func Test_Backend_AcceptsOnlyAnalysisAmongUntrustedTurns(t *testing.T) {
	resolved := domain.Resolved{Backend: codex.NewBackend("codex", nil)}

	analysis, gated := domain.RequireAnalysis("codex", resolved), domain.RequireGated("codex", resolved)

	if analysis != nil || !errors.Is(gated, domain.ErrUngatedAgent) || domain.AsksBeforeEveryTool(resolved) {
		t.Fatalf("analysis %v gated %v", analysis, gated)
	}
}
