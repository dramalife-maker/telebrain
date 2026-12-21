package inbox_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"telebrain/domain/inbox"
	"telebrain/domain/userclient"
)

func text(value string) *string { return &value }

func number(value int64) *int64 { return &value }

func thread(value int32) *int32 { return &value }

// Feature: 收件匣紀錄映射
//
//	Scenario: 觀測訊息轉成 JSONL 紀錄，欄位規則與 Rust map_observed_to_record 一致（go-inbox-capture: Inbox capture parity）
//	  Given 各種觀測訊息
//	  When 呼叫 FromObserved
//	  Then 方向、thread_id 正規化（省略與 1 為 null）、文字去空白、媒體 metadata、reply_to 依規則填入；沒有有效 id、或沒有文字也沒有媒體的訊息不形成紀錄
func Test_FromObserved_Table(t *testing.T) {
	tests := []struct {
		name  string
		input userclient.Observed
		want  inbox.Record
		ok    bool
	}{
		{
			name:  "incoming direct text",
			input: userclient.Observed{MessageID: 10, ChatID: 111, From: text("小美"), Date: "2026-11-22T03:00:00+08:00", Text: text("  你好 ")},
			want:  inbox.Record{MessageID: 10, ChatID: 111, Direction: inbox.In, From: text("小美"), Date: "2026-11-22T03:00:00+08:00", Text: text("你好")},
			ok:    true,
		},
		{
			name: "outgoing forum topic reply with titles",
			input: userclient.Observed{MessageID: 11, ChatID: -100777, IsGroup: true, Outgoing: true, ChatTitle: text("工作群"), ThreadID: thread(42),
				ThreadTitle: text("議題"), Text: text("好"), ReplyTo: number(9), Date: "d"},
			want: inbox.Record{MessageID: 11, ChatID: -100777, ThreadID: text("42"), Direction: inbox.Out, Date: "d", ChatTitle: text("工作群"),
				ThreadTitle: text("議題"), Text: text("好"), ReplyTo: number(9), Group: true},
			ok: true,
		},
		{
			name:  "forum General thread is not a thread",
			input: userclient.Observed{MessageID: 12, ChatID: -100777, IsGroup: true, ThreadID: thread(1), Text: text("x"), Date: "d"},
			want:  inbox.Record{MessageID: 12, ChatID: -100777, Direction: inbox.In, Date: "d", Text: text("x"), Group: true},
			ok:    true,
		},
		{
			name:  "document without text",
			input: userclient.Observed{MessageID: 13, ChatID: 111, MediaKind: text("document"), MediaFileName: text("spec.pdf"), Date: "d"},
			want:  inbox.Record{MessageID: 13, ChatID: 111, Direction: inbox.In, Date: "d", Media: &inbox.Media{Kind: "document", FileName: text("spec.pdf")}},
			ok:    true,
		},
		{
			name:  "photo with a caption",
			input: userclient.Observed{MessageID: 14, ChatID: 111, MediaKind: text("photo"), Text: text("看這張"), Date: "d"},
			want:  inbox.Record{MessageID: 14, ChatID: 111, Direction: inbox.In, Date: "d", Text: text("看這張"), Media: &inbox.Media{Kind: "photo"}},
			ok:    true,
		},
		{name: "blank text and no media", input: userclient.Observed{MessageID: 15, ChatID: 111, Text: text("   "), Date: "d"}},
		{name: "file name without a kind is not media", input: userclient.Observed{MessageID: 16, ChatID: 111, MediaFileName: text("a.pdf"), Date: "d"}},
		{name: "message id zero", input: userclient.Observed{MessageID: 0, ChatID: 111, Text: text("x"), Date: "d"}},
		{name: "negative message id", input: userclient.Observed{MessageID: -1, ChatID: 111, Text: text("x"), Date: "d"}},
		{name: "chat id zero", input: userclient.Observed{MessageID: 17, ChatID: 0, Text: text("x"), Date: "d"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, ok := inbox.FromObserved(testCase.input)

			if ok != testCase.ok || (ok && !reflect.DeepEqual(got, testCase.want)) {
				t.Fatalf("record = %+v (%v)\nwant     %+v (%v)", got, ok, testCase.want, testCase.ok)
			}
		})
	}
}

// Feature: 收件匣紀錄映射
//
//	Scenario: JSONL 一列的欄位名與省略規則與 Rust 一致，且不寫 status（go-inbox-capture: JSONL writes do not lose records）
//	  Given 一則私訊紀錄與一則含全部欄位的紀錄
//	  When 編成 JSON
//	  Then 私訊紀錄只有必要欄位且 thread_id 為 null；完整紀錄含 media 與 reply_to；兩者都沒有 status
func Test_Record_JSONShape(t *testing.T) {
	direct := inbox.Record{MessageID: 1, ChatID: 111, Direction: inbox.In, Date: "d", Text: text("hi")}
	full := inbox.Record{MessageID: 2, ChatID: -100, ThreadID: text("42"), Direction: inbox.Out, From: text("me"), Date: "d", ChatTitle: text("群"), ThreadTitle: text("題"),
		Text: text("t"), Media: &inbox.Media{Kind: "document", FileName: text("a.pdf")}, ReplyTo: number(1)}

	directJSON, directErr := json.Marshal(direct)
	fullJSON, fullErr := json.Marshal(full)

	wantDirect := `{"message_id":1,"chat_id":111,"thread_id":null,"direction":"in","date":"d","text":"hi"}`
	wantFull := `{"message_id":2,"chat_id":-100,"thread_id":"42","direction":"out","from":"me","date":"d","chat_title":"群","thread_title":"題","text":"t","media":{"kind":"document","file_name":"a.pdf"},"reply_to":1}`
	if directErr != nil || fullErr != nil || string(directJSON) != wantDirect || string(fullJSON) != wantFull {
		t.Fatalf("direct %s\nfull   %s", directJSON, fullJSON)
	}
}
