package chat_test

import (
	"testing"

	"telebrain/domain/chat"
)

// Feature: 回覆格式偵測
//
//	Scenario: 含 Markdown 結構的文字選 richMessage，其餘為 plain（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 各種文字
//	  When 呼叫 DetectFormat
//	  Then 粗斜體、標題、清單、引用、程式碼、表格、刪除線、連結與圖片為 richMessage；一般段落與字面符號為 plain
func Test_DetectFormat_Table(t *testing.T) {
	tests := []struct {
		text string
		want chat.Format
	}{
		{text: "**主要翻譯：**", want: chat.FormatRichMessage},
		{text: "*斜體*", want: chat.FormatRichMessage},
		{text: "# 晨報", want: chat.FormatRichMessage},
		{text: "[連結](https://example.com)", want: chat.FormatRichMessage},
		{text: "![圖片](https://example.com/a.png)", want: chat.FormatRichMessage},
		{text: "- 第一項\n- 第二項", want: chat.FormatRichMessage},
		{text: "1. 項目", want: chat.FormatRichMessage},
		{text: "> 引用", want: chat.FormatRichMessage},
		{text: "`code`", want: chat.FormatRichMessage},
		{text: "```rust\nlet x = 1;\n```", want: chat.FormatRichMessage},
		{text: "    code", want: chat.FormatRichMessage},
		{text: "| a | b |\n| --- | --- |\n| 1 | 2 |", want: chat.FormatRichMessage},
		{text: "~~刪除~~", want: chat.FormatRichMessage},
		{text: "", want: chat.FormatPlain},
		{text: "hello", want: chat.FormatPlain},
		{text: "一般段落\n\n下一段", want: chat.FormatPlain},
		{text: "wallet_url and 2 * 3", want: chat.FormatPlain},
		{text: "*", want: chat.FormatPlain},
		{text: "_", want: chat.FormatPlain},
		{text: "#", want: chat.FormatPlain},
		{text: ">", want: chat.FormatPlain},
		{text: "1.", want: chat.FormatPlain},
		{text: "hello\n\n*", want: chat.FormatPlain},
		{text: "**未閉合", want: chat.FormatPlain},
		{text: `\*\*原始文字\*\*`, want: chat.FormatPlain},
		{text: "<b>HTML</b>", want: chat.FormatPlain},
		{text: "---", want: chat.FormatPlain},
		{text: "https://example.com", want: chat.FormatPlain},
		{text: "name_with_underscores", want: chat.FormatPlain},
	}
	for _, testCase := range tests {
		t.Run(testCase.text, func(t *testing.T) {
			if got := chat.DetectFormat(testCase.text); got != testCase.want {
				t.Fatalf("DetectFormat(%q) = %q, want %q", testCase.text, got, testCase.want)
			}
		})
	}
}

// Feature: 回覆格式標籤
//
//	Scenario: relay 的格式標籤轉成格式（go-telegram-brain: Agent session and brain round trip parity）
//	  Given html、richMessage、markdown 與未知的標籤
//	  When 呼叫 FormatFromLabel
//	  Then html 與 richMessage 對應，markdown 視為 richMessage，其餘為 plain
func Test_FormatFromLabel_Table(t *testing.T) {
	tests := map[string]chat.Format{
		"html": chat.FormatHTML, "richMessage": chat.FormatRichMessage, "markdown": chat.FormatRichMessage, "plain": chat.FormatPlain, "x": chat.FormatPlain,
	}
	for label, want := range tests {
		if got := chat.FormatFromLabel(label); got != want {
			t.Fatalf("FormatFromLabel(%q) = %q, want %q", label, got, want)
		}
	}
}
