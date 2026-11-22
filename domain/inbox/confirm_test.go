package inbox_test

import (
	"strings"
	"testing"

	"telebrain/domain/inbox"
)

// Feature: 收件匣確認清單文字
//
//	Scenario: 候選短標與話題名的規則（go-inbox-candidates: Digest and inbox API parity）
//	  Given 有文字、無文字帶媒體、長文字、沒有寄件人的紀錄
//	  When 組候選短標與話題標籤
//	  Then 短標為「[聊天] 寄件人: 摘錄」，摘錄 100 字、整串 150 字內以 … 截斷，無寄件人用「未知」，媒體用 [photo]／[document:檔名] 標記；話題標籤為 —、標題或 id
func Test_Labels_Table(t *testing.T) {
	long := strings.Repeat("字", 120)
	photo := &inbox.Media{Kind: "photo"}
	document := &inbox.Media{Kind: "document", FileName: text("a.pdf")}
	tests := []struct {
		name   string
		record inbox.Record
		chat   string
		want   string
	}{
		{name: "plain", record: inbox.Record{From: text("小美"), Text: text(" 請安排 ")}, chat: "工作群", want: "[工作群] 小美: 請安排"},
		{name: "no sender", record: inbox.Record{Text: text("x")}, chat: "群", want: "[群] 未知: x"},
		{name: "photo only", record: inbox.Record{From: text("a"), Media: photo}, chat: "群", want: "[群] a: [photo]"},
		{name: "document only", record: inbox.Record{From: text("a"), Media: document}, chat: "群", want: "[群] a: [document:a.pdf]"},
		{name: "long text is cut to 100", record: inbox.Record{From: text("a"), Text: &long}, chat: "群", want: "[群] a: " + strings.Repeat("字", 100) + "…"},
		{name: "long label is cut to 150", record: inbox.Record{From: text("a"), Text: text("x")}, chat: strings.Repeat("名", 200), want: "[" + strings.Repeat("名", 148) + "…"},
	}
	for _, testCase := range tests {
		if got := inbox.CandidateLabel(testCase.record, testCase.chat); got != testCase.want {
			t.Errorf("%s: label = %q, want %q", testCase.name, got, testCase.want)
		}
	}
	if inbox.ThreadLabel(nil, nil) != "—" || inbox.ThreadLabel(text("42"), nil) != "42" || inbox.ThreadLabel(text("42"), text(" 議題 ")) != "議題" || inbox.ThreadLabel(text("42"), text("  ")) != "42" {
		t.Fatal("thread labels")
	}
}

// Feature: 收件匣確認清單文字
//
//	Scenario: 確認清單標頭、編號項目與待辦內容樣板（go-inbox-candidates: Digest and inbox API parity）
//	  Given 一則 topic 內的紀錄與一則私訊紀錄
//	  When 組標頭、項目與待辦內容
//	  Then 與 Rust 樣板逐字相同，含 id 標記 chat:thread:message
func Test_ConfirmTexts(t *testing.T) {
	topic := inbox.Record{MessageID: 9001, ChatID: -100123, ThreadID: text("42"), From: text("小美"), Text: text("請改權限")}
	direct := inbox.Record{MessageID: 5, ChatID: 111, Media: &inbox.Media{Kind: "video"}}

	if got := inbox.ConfirmHeader("2026-11-22", "1230", "2000", "Asia/Taipei"); got != "Inbox 待確認（2026-11-22 1230–2000 Asia/Taipei）" {
		t.Errorf("header %q", got)
	}
	if got := inbox.ConfirmEntryText(2, "[群] 小美: 請改權限", "權限"); got != "2. [群] 小美: 請改權限\n   話題: 權限" {
		t.Errorf("entry %q", got)
	}
	wantTopic := "[inbox] 客戶群 (-100123)\nthread: 權限 (42)\nfrom: 小美\nmsg: 9001\nid: -100123:42:9001\n---\n請改權限"
	wantDirect := "[inbox] 小美 (111)\nthread: — (null)\nfrom: 未知\nmsg: 5\nid: 111:_:5\n---\n[video]"
	if got := inbox.TodoContent(topic, "客戶群", "權限"); got != wantTopic {
		t.Errorf("topic content %q", got)
	}
	if got := inbox.TodoContent(direct, "小美", "—"); got != wantDirect {
		t.Errorf("direct content %q", got)
	}
	if inbox.TodoTitle("\n  \n[inbox] 客戶群\nx") != "[inbox] 客戶群" || inbox.TodoTitle("  \n ") != "待辦" || len([]rune(inbox.TodoTitle(strings.Repeat("a", 300)))) != 200 {
		t.Error("todo title")
	}
}

// Feature: 收件匣候選
//
//	Scenario: 新候選寫入前文字截成 500 字、空白標題視為沒有（go-inbox-candidates: Candidate tables are migrated from Rust data）
//	  Given 600 字的文字與空白的聊天標題
//	  When 正規化
//	  Then 文字 500 字、聊天標題為 nil、非空白標題保留
func Test_NewCandidate_Normalized(t *testing.T) {
	candidate := inbox.NewCandidate{Text: strings.Repeat("字", 600), ChatTitle: text("   "), ThreadTitle: text("議題")}.Normalized()

	if len([]rune(candidate.Text)) != 500 || candidate.ChatTitle != nil || candidate.ThreadTitle == nil || *candidate.ThreadTitle != "議題" {
		t.Fatalf("normalized %+v", candidate)
	}
}
