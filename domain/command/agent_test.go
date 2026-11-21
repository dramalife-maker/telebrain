package command_test

import (
	"testing"

	"telebrain/domain/command"
)

// Feature: /agent 指令解析
//
//	Scenario: /agent 只接受一個名稱（go-agent-switch-notify: Agent switch parity）
//	  Given 各種 /agent 文字
//	  When 解析
//	  Then 一個名稱解析成 /agent 與名稱（含 @bot 與大小寫）；沒有名稱或多於一個名稱是用法錯誤
func Test_Parse_Agent_Table(t *testing.T) {
	tests := []struct {
		name string
		text string
		want command.Command
	}{
		{name: "one name", text: "/agent cursor", want: command.Command{Kind: command.KindAgent, Agent: "cursor"}},
		{name: "with bot suffix and case", text: "/Agent@telebrain_bot cursor", want: command.Command{Kind: command.KindAgent, Agent: "cursor"}},
		{name: "no name", text: "/agent", want: command.Command{Kind: command.KindAgent, IsUsage: true}},
		{name: "two names", text: "/agent a b", want: command.Command{Kind: command.KindAgent, IsUsage: true}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := command.Parse(testCase.text); got != testCase.want {
				t.Fatalf("Parse(%q) = %+v, want %+v", testCase.text, got, testCase.want)
			}
		})
	}
}

// Feature: /agent 指令用法
//
//	Scenario: 用法文字列出可用的 agent（go-agent-switch-notify: Agent switch parity）
//	  Given 啟用的 agent 名稱 a2、a1，與沒有任何 agent
//	  When 取得用法文字
//	  Then 名稱排序後列在「用法：/agent <名稱>」之後；沒有 agent 時列「（沒有）」
func Test_AgentUsage(t *testing.T) {
	if got := command.AgentUsage([]string{"a2", "a1"}); got != "用法：/agent <名稱>\n可用 agent：a1, a2" {
		t.Fatalf("usage = %q", got)
	}
	if got := command.AgentUsage(nil); got != "用法：/agent <名稱>\n可用 agent：（沒有）" {
		t.Fatalf("usage without agents = %q", got)
	}
}
