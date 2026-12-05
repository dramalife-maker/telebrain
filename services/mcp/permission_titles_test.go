package mcp_test

import (
	"slices"
	"testing"

	"telebrain/services/mcp"
)

// Feature: 權限標題
//
//	Scenario: 認得各版本 agent CLI 的 title，含 claude-agent-acp 0.112 的「<server>: <tool>」（acp-permission-title-server-colon: Permission titles of current claude-agent-acp are recognized）
//	  Given 工具 send_message
//	  When 取它的權限 title 清單
//	  Then 含舊格式與 "telebrain: send_message"；不含別的 server 的同格式、也不含別的工具名
func Test_PermissionTitles_RecognizeEveryAgentCLIForm(t *testing.T) {
	titles := mcp.PermissionTitles("send_message")

	for _, want := range []string{
		"mcp__telebrain__send_message", "telebrain-send_message: send_message", "telebrain-send_message",
		"send_message", "telebrain: send_message",
	} {
		if !slices.Contains(titles, want) {
			t.Errorf("titles lack %q: %v", want, titles)
		}
	}
	for _, unwanted := range []string{"other: send_message", "telebrain: send_file", "telebrain:send_message", "Running: @telebrain/send_message", "@telebrain/send_message"} {
		if slices.Contains(titles, unwanted) {
			t.Errorf("titles contain %q: %v", unwanted, titles)
		}
	}
}

// Feature: 權限標題
//
//	Scenario: 大腦允許清單含記憶工具
//	  Given server 提供的工具名稱
//	  When 找記憶的寫入與讀取工具
//	  Then 都在清單裡（允許的權限 title 由這份清單產生）
//
// spectra-scenario: explicit-long-term-memory / Allowlisted permission titles include memory tools
func Test_ToolNames_HoldTheMemoryTools(t *testing.T) {
	for _, want := range []string{"memory_add", "memory_get", "memory_search"} {
		if !slices.Contains(mcp.ToolNames(), want) {
			t.Errorf("tool names lack %q", want)
		}
	}
}
