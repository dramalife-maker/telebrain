package mcp

import (
	"testing"

	"telebrain/domain/relay"
)

// Feature: MCP send_message 工具
//
//	Scenario: 未指定格式時自動偵測，明確指定時以指定為準（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 空的 relay
//	  When 以各種文字呼叫 send_message，不帶或帶 format
//	  Then 不帶 format 時 Markdown 結構選 richMessage、其餘 plain；帶 format 時照用，markdown 視為 richMessage
func Test_MessageTools_Send_ChoosesFormat_Table(t *testing.T) {
	tests := []struct {
		name   string
		text   string
		format *string
		want   string
	}{
		{name: "bold detected", text: "**主要翻譯：**", want: "richMessage"},
		{name: "heading detected", text: "# 晨報", want: "richMessage"},
		{name: "list detected", text: "- 第一項\n- 第二項", want: "richMessage"},
		{name: "plain text", text: "hello", want: "plain"},
		{name: "literal symbols", text: "wallet_url and 2 * 3", want: "plain"},
		{name: "explicit plain", text: "**主要翻譯：**", format: pointerTo("plain"), want: "plain"},
		{name: "explicit html", text: "**主要翻譯：**", format: pointerTo("html"), want: "html"},
		{name: "markdown alias", text: "hello", format: pointerTo("markdown"), want: "richMessage"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			queue := relay.New()

			answer := NewMessageTools(queue).Send(t.Context(), SendMessageArguments{ChatID: "c1", Text: testCase.text, Format: testCase.format})

			reply, isFound := queue.Pop("c1", nil)
			if answer != "已排入回覆。" || !isFound || reply.Format != testCase.want || reply.Text != testCase.text {
				t.Fatalf("answer=%q reply=%+v found=%v", answer, reply, isFound)
			}
		})
	}
}

// Feature: MCP send_message 工具
//
//	Scenario: 錯誤文字與話題（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 空的 relay
//	  When chat_id 空白、format 不合法、帶話題 "7" 與一般對話寫法
//	  Then 空白 chat_id 與不合法 format 回固定錯誤文字且不排入；話題回覆只在該話題取得；"1" 視為一般對話
func Test_MessageTools_Send_ReportsErrorsAndRoutesThreads(t *testing.T) {
	queue := relay.New()
	tools := NewMessageTools(queue)

	blank := tools.Send(t.Context(), SendMessageArguments{ChatID: "  ", Text: "x"})
	badFormat := tools.Send(t.Context(), SendMessageArguments{ChatID: "c1", Text: "x", Format: pointerTo("pdf")})
	tools.Send(t.Context(), SendMessageArguments{ChatID: "c1", Text: "話題", ThreadID: "7"})
	tools.Send(t.Context(), SendMessageArguments{ChatID: "c2", Text: "一般", ThreadID: "1"})

	if blank != "錯誤：chat_id 不能是空的。" {
		t.Fatalf("blank = %q", blank)
	}
	if badFormat != `錯誤：format 只能是 ["plain", "html", "richMessage"]（markdown 會當成 richMessage），收到 "pdf"。` {
		t.Fatalf("badFormat = %q", badFormat)
	}
	topic := "7"
	if reply, isFound := queue.Pop("c1", &topic); !isFound || reply.Text != "話題" {
		t.Fatalf("topic reply = %+v found = %v", reply, isFound)
	}
	if reply, isFound := queue.Pop("c2", nil); !isFound || reply.Text != "一般" {
		t.Fatalf("general reply = %+v found = %v", reply, isFound)
	}
}
