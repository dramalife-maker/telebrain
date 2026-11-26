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
		"Running: @telebrain/send_message", "@telebrain/send_message", "send_message",
		"telebrain: send_message",
	} {
		if !slices.Contains(titles, want) {
			t.Errorf("titles lack %q: %v", want, titles)
		}
	}
	for _, unwanted := range []string{"other: send_message", "telebrain: send_file", "telebrain:send_message"} {
		if slices.Contains(titles, unwanted) {
			t.Errorf("titles contain %q: %v", unwanted, titles)
		}
	}
}
