package richtext_test

import (
	"encoding/json"
	"slices"
	"testing"

	"telebrain/services/richtext"
)

// Feature: 新版排版格式
//
//	Scenario: Bot API 的 rich_message 抽出段落、標題、清單、引用、表格、摺疊與巢狀文字，並記下提及（go-telegram-brain: Telegram message dispatch parity）
//	  Given 一則含巢狀格式、mention、text_mention、自訂表情與表格的 rich_message JSON
//	  When 讀取
//	  Then 文字一區塊一行、表格以 tab 分欄；提及的 id 與用戶名都記下
func Test_FromBotAPI_ReadsBlocksAndMentions(t *testing.T) {
	raw := json.RawMessage(`{"blocks":[
		{"type":"section_heading","text":"週報","size":2},
		{"type":"paragraph","text":["請 ",{"type":"bold","text":{"type":"italic","text":{"type":"mention","username":"brainbot","text":"@brainbot"}}}," 看 ",{"type":"custom_emoji","alternative_text":"🙂"}]},
		{"type":"list","items":[{"label":"•","blocks":[{"type":"paragraph","text":"第一項"}]}]},
		{"type":"block_quotation","blocks":[{"type":"paragraph","text":{"type":"text_mention","text":"老闆","user":{"id":42,"username":"alice"}}}],"credit":"出處"},
		{"type":"details","summary":"詳情","blocks":[{"type":"paragraph","text":"內容"}]},
		{"type":"table","caption":"表題","cells":[[{"text":"甲"},{"text":"乙"}]]},
		{"type":"photo","caption":{"text":"圖說","credit":"來源"}},
		{"type":"mathematical_expression","expression":"a+b"},
		{"type":"divider"},
		{"type":"somethingNew"}
	]}`)

	got := richtext.FromBotAPI(raw)

	want := "週報\n請 @brainbot 看 🙂\n第一項\n老闆\n出處\n詳情\n內容\n表題\n甲\t乙\n圖說\n來源\na+b"
	if got.Text != want || !got.MentionsID(42) || !slices.Equal(got.Usernames, []string{"brainbot", "alice"}) {
		t.Fatalf("content = %+v", got)
	}
}

// Feature: 新版排版格式
//
//	Scenario: 不是 rich message 的內容讀不出任何東西（go-telegram-brain: Telegram message dispatch parity）
//	  Given 空值、非物件與沒有 blocks 的物件
//	  When 讀取
//	  Then 文字是空的
func Test_FromBotAPI_ReadsNothingFromAnythingElse(t *testing.T) {
	for _, raw := range []string{"", "null", `"x"`, "[]", `{"blocks":"x"}`, `{}`} {
		if got := richtext.FromBotAPI(json.RawMessage(raw)); got.Text != "" || got.MentionedIDs != nil || got.Usernames != nil {
			t.Errorf("FromBotAPI(%q) = %+v", raw, got)
		}
	}
}
