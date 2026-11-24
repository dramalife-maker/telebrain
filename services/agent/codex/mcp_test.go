package codex_test

import (
	"strings"
	"testing"

	domain "telebrain/domain/agent"
)

// Feature: codex 的 MCP 注入
//
//	Scenario: 伺服器參數與環境變數、token 不在命令列（go-codex-headless: The telebrain MCP server is injected per run）
//	  Given MCP 伺服器 telebrain，網址 http://127.0.0.1:8765/mcp，token secret
//	  When 啟動一個回合
//	  Then 命令列有 -c mcp_servers.telebrain.url 與 bearer_token_env_var 兩個覆寫，子行程環境有 TELEBRAIN_MCP_TOKEN=secret，任何參數都不含 secret
func Test_Prompt_InjectsMCPServer_TokenOnlyInEnvironment(t *testing.T) {
	h := newHarness(t, nil)
	session, _ := h.backend.Open(t.Context(), domain.OpenOptions{
		Cwd:        t.TempDir(),
		MCPServers: []domain.MCPServer{{Name: "telebrain", URL: "http://127.0.0.1:8765/mcp", Token: "secret"}},
	})

	_, err := session.Prompt(t.Context(), "hi")

	calls := h.calls()
	if err != nil || len(calls) != 1 {
		t.Fatalf("err = %v calls = %+v", err, calls)
	}
	joined := strings.Join(calls[0].Args, "\n")
	for _, want := range []string{
		"-c\nmcp_servers.telebrain.url=\"http://127.0.0.1:8765/mcp\"",
		"-c\nmcp_servers.telebrain.bearer_token_env_var=\"TELEBRAIN_MCP_TOKEN\"",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args %q lack %q", calls[0].Args, want)
		}
	}
	if strings.Contains(joined, "secret") || calls[0].Token != "secret" {
		t.Fatalf("token in args or missing from environment: args %q, env token %q", calls[0].Args, calls[0].Token)
	}
}

// Feature: codex 的 MCP 注入
//
//	Scenario: 多個伺服器各用自己的環境變數（go-codex-headless: The telebrain MCP server is injected per run）
//	  Given 兩個 MCP 伺服器 telebrain 與 todo-tools
//	  When 啟動一個回合
//	  Then 各有 url 與 bearer_token_env_var 覆寫；各自使用以大寫名稱為後綴的環境變數 TELEBRAIN_MCP_TOKEN_TELEBRAIN 與 TELEBRAIN_MCP_TOKEN_TODO_TOOLS，兩個 token 各在自己的變數
func Test_Prompt_InjectsSeveralMCPServers(t *testing.T) {
	h := newHarness(t, nil)
	session, _ := h.backend.Open(t.Context(), domain.OpenOptions{
		Cwd: t.TempDir(),
		MCPServers: []domain.MCPServer{
			{Name: "telebrain", URL: "http://127.0.0.1:1/mcp", Token: "one"},
			{Name: "todo-tools", URL: "http://127.0.0.1:2/mcp", Token: "two"},
		},
	})

	_, err := session.Prompt(t.Context(), "hi")

	calls := h.calls()
	if err != nil || len(calls) != 1 {
		t.Fatalf("err = %v calls = %+v", err, calls)
	}
	joined := strings.Join(calls[0].Args, "\n")
	if !strings.Contains(joined, "mcp_servers.todo-tools.bearer_token_env_var=\"TELEBRAIN_MCP_TOKEN_TODO_TOOLS\"") ||
		calls[0].TokenEnv["TELEBRAIN_MCP_TOKEN_TELEBRAIN"] != "one" || calls[0].TokenEnv["TELEBRAIN_MCP_TOKEN_TODO_TOOLS"] != "two" {
		t.Fatalf("args %q env %+v", calls[0].Args, calls[0].TokenEnv)
	}
}

// Feature: codex 的 MCP 注入
//
//	Scenario: 沒有伺服器時不傳 mcp_servers 參數（go-codex-headless: The telebrain MCP server is injected per run）
//	  Given 沒有 MCP 伺服器的 session
//	  When 啟動一個回合
//	  Then 命令列沒有任何 mcp_servers 參數，環境也沒有 token 變數
func Test_Prompt_NoMCPServers_NoOverrides(t *testing.T) {
	h := newHarness(t, nil)
	session, _ := h.backend.Open(t.Context(), domain.OpenOptions{Cwd: t.TempDir()})

	_, err := session.Prompt(t.Context(), "hi")

	calls := h.calls()
	if err != nil || len(calls) != 1 || strings.Contains(strings.Join(calls[0].Args, " "), "mcp_servers") || len(calls[0].TokenEnv) != 0 {
		t.Fatalf("err = %v calls = %+v", err, calls)
	}
}
