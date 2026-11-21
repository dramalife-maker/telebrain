package command_test

import (
	"testing"

	"telebrain/domain/command"
)

// Feature: /close 與 /task 指令解析
//
//	Scenario: /close 不接受參數；/task 的 --agent 必須緊接在 /task 之後（go-task-close-topics: Task command parity、Close command parity）
//	  Given 各種 /close 與 /task 文字
//	  When 解析
//	  Then /close 無參數解析成 /close、有參數是用法錯誤；/task 解析出 agent 名稱與說明（含全形破折號的 --agent、-agent、引號），--agent 缺名稱是用法錯誤，說明中間的 --agent 當成說明文字
func Test_Parse_TaskAndClose_Table(t *testing.T) {
	tests := []struct {
		name string
		text string
		want command.Command
	}{
		{name: "close", text: "/close", want: command.Command{Kind: command.KindClose}},
		{name: "close with bot name", text: "/Close@my_bot", want: command.Command{Kind: command.KindClose}},
		{name: "close with arguments", text: "/close now", want: command.Command{Kind: command.KindClose, IsUsage: true}},
		{name: "task with text", text: "/task 幫 alpha 修登入頁", want: command.Command{Kind: command.KindTask, Text: "幫 alpha 修登入頁"}},
		{name: "task without text", text: "/task", want: command.Command{Kind: command.KindTask}},
		{name: "task with agent", text: "/task --agent a2 幫 alpha 修登入", want: command.Command{Kind: command.KindTask, Agent: "a2", Text: "幫 alpha 修登入"}},
		{name: "task with a single dash flag", text: "/task -agent a2 做事", want: command.Command{Kind: command.KindTask, Agent: "a2", Text: "做事"}},
		{name: "task with an em dash flag", text: "/task —agent a2 做事", want: command.Command{Kind: command.KindTask, Agent: "a2", Text: "做事"}},
		{name: "task with an en dash flag", text: "/task –agent a2 做事", want: command.Command{Kind: command.KindTask, Agent: "a2", Text: "做事"}},
		{name: "task with only an agent", text: "/task --agent a2", want: command.Command{Kind: command.KindTask, Agent: "a2"}},
		{name: "task agent flag without a name", text: "/task --agent", want: command.Command{Kind: command.KindTask, IsUsage: true}},
		{name: "agent flag after the text is text", text: "/task 做事 --agent a2", want: command.Command{Kind: command.KindTask, Text: "做事 --agent a2"}},
		{name: "task quoted text", text: `/task "a  b" c`, want: command.Command{Kind: command.KindTask, Text: "a  b c"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := command.Parse(testCase.text); got != testCase.want {
				t.Fatalf("Parse(%q) = %+v, want %+v", testCase.text, got, testCase.want)
			}
		})
	}
}

// Feature: /task 與 /close 用法文字
//
//	Scenario: 用法文字與 Rust 版一致（go-task-close-topics: Task command parity、Close command parity）
//	  Given 內建的用法常數與 agent 名稱清單
//	  When 取得 /task 用法
//	  Then /close 的用法與拒絕文字固定；/task 用法接「可用 agent：」並排序，沒有 agent 時寫（沒有）
func Test_TaskAndCloseTexts(t *testing.T) {
	withNames := command.TaskUsage([]string{"b", "a"})
	withoutNames := command.TaskUsage(nil)

	if command.CloseUsage != "用法：/close（必須在非 home 的 topic 內下，無參數）" || command.CloseHomeRejected != "不可關閉主場（General／home thread）。" {
		t.Fatalf("close texts = %q %q", command.CloseUsage, command.CloseHomeRejected)
	}
	if withNames != "用法：/task [--agent <名稱>] [說明]（開在目前這個聊天）\n可用 agent：a, b" ||
		withoutNames != "用法：/task [--agent <名稱>] [說明]（開在目前這個聊天）\n可用 agent：（沒有）" {
		t.Fatalf("task usage = %q / %q", withNames, withoutNames)
	}
}
