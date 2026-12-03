package relay_test

import (
	"fmt"
	"testing"

	"telebrain/domain/relay"
)

func stringPointer(value string) *string { return &value }

// Feature: 回覆 relay
//
//	Scenario: 話題識別正規化（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 各種 thread_id 寫法
//	  When 呼叫 NormalizeThreadID
//	  Then 空白、none、null（不分大小寫）與 1 視為一般對話（nil），其他值去空白後保留
func Test_NormalizeThreadID_Table(t *testing.T) {
	tests := []struct {
		name  string
		input *string
		want  *string
	}{
		{name: "absent", input: nil, want: nil},
		{name: "blank", input: stringPointer("  "), want: nil},
		{name: "none", input: stringPointer("None"), want: nil},
		{name: "null", input: stringPointer("NULL"), want: nil},
		{name: "general", input: stringPointer("1"), want: nil},
		{name: "topic", input: stringPointer(" 42 "), want: stringPointer("42")},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := relay.NormalizeThreadID(testCase.input)

			if (got == nil) != (testCase.want == nil) || (got != nil && *got != *testCase.want) {
				t.Fatalf("NormalizeThreadID = %v, want %v", got, testCase.want)
			}
		})
	}
}

// Feature: 回覆 relay
//
//	Scenario: 寫入、取出與覆蓋（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 空的 relay
//	  When 對同一個 chat 寫入兩次、附加檔案後再寫入、再取出兩次
//	  Then 取出的是最後一次文字，附加的檔案保留；取出後再取為空
func Test_Relay_PutAppendPop(t *testing.T) {
	store := relay.New()

	store.Put("c1", nil, "第一", "plain")
	store.Put("c1", nil, "第二", "html")
	store.AppendFile("c1", nil, "/a.pdf", "附檔")
	store.Put("c1", nil, "第三", "plain")
	reply, isFound := store.Pop("c1", nil)
	_, isFoundAgain := store.Pop("c1", nil)

	if !isFound || reply.Text != "第三" || reply.Format != "plain" || len(reply.Files) != 1 || reply.Files[0].Path != "/a.pdf" || reply.Files[0].Caption != "附檔" {
		t.Fatalf("reply = %+v found = %v", reply, isFound)
	}
	if isFoundAgain {
		t.Fatal("a reply must be popped once")
	}
}

// Feature: 回覆 relay
//
//	Scenario: 只有檔案時有預設格式，話題找不到時退回同 chat 最新一筆（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 只附加檔案的 chat c1，與只在話題 "7" 有回覆的 chat c2
//	  When 取出 c1 一般對話、取出 c2 一般對話
//	  Then c1 為空文字、plain 與一個檔案；c2 退回話題 "7" 的回覆
func Test_Relay_Pop_FallsBackWithinChat(t *testing.T) {
	store := relay.New()
	store.AppendFile("c1", nil, "/a.pdf", "")
	store.Put("c2", stringPointer("7"), "話題回覆", "plain")

	filesOnly, _ := store.Pop("c1", nil)
	fallback, isFound := store.Pop("c2", nil)

	if filesOnly.Text != "" || filesOnly.Format != "plain" || len(filesOnly.Files) != 1 {
		t.Fatalf("filesOnly = %+v", filesOnly)
	}
	if !isFound || fallback.Text != "話題回覆" {
		t.Fatalf("fallback = %+v found = %v", fallback, isFound)
	}
}

// Feature: 回覆 relay
//
//	Scenario: 容量上限淘汰最舊的（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 容量 3 的 relay
//	  When 依序寫入 4 個不同 chat
//	  Then 最舊的 chat 被淘汰，其餘可取出
func Test_Relay_EvictsOldestAtCapacity(t *testing.T) {
	store := relay.NewWithCapacity(3)
	for index := range 4 {
		store.Put(fmt.Sprintf("c%d", index), nil, "x", "plain")
	}

	_, oldestFound := store.Pop("c0", nil)
	_, newestFound := store.Pop("c3", nil)

	if oldestFound || !newestFound {
		t.Fatalf("oldest found = %v, newest found = %v", oldestFound, newestFound)
	}
}

// Feature: 回覆 relay
//
//	Scenario: 傳送格式的別名（go-telegram-brain: Agent session and brain round trip parity）
//	  Given send_message 的各種 format 值
//	  When 呼叫 NormalizeFormat
//	  Then plain、html、richMessage 原樣，markdown 視為 richMessage，其餘不接受
func Test_NormalizeFormat_Table(t *testing.T) {
	tests := []struct {
		input  string
		want   string
		wantOK bool
	}{
		{input: "plain", want: "plain", wantOK: true},
		{input: "html", want: "html", wantOK: true},
		{input: "richMessage", want: "richMessage", wantOK: true},
		{input: "markdown", want: "richMessage", wantOK: true},
		{input: "pdf", wantOK: false},
		{input: "", wantOK: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.input, func(t *testing.T) {
			got, isValid := relay.NormalizeFormat(testCase.input)

			if got != testCase.want || isValid != testCase.wantOK {
				t.Fatalf("NormalizeFormat(%q) = %q, %v", testCase.input, got, isValid)
			}
		})
	}
}

// Feature: 回覆 relay
//
//	Scenario: 建議討論的回覆只在自己的鍵下取得，也不被一般對話的退回取走（advice-discussion-session: Advice sessions answer concurrently）
//	  Given 同一個 chat 裡，先排入主對話話題 42 的回覆、再排入建議 12 的回覆（建議 12 是最新一筆）
//	  When 建議 15 取回覆、主對話一般對話（無話題）取回覆、建議 12 取回覆、話題 42 取回覆
//	  Then 建議 15 沒有回覆；一般對話不退回建議 12 的回覆，而是退回話題 42 的；建議 12 與話題 42 各自取得自己的
//
// spectra-scenario: advice-discussion-session / Replies do not cross
func Test_Relay_AdviceRepliesDoNotCross(t *testing.T) {
	store := relay.New()
	twelve, fifteen, home := stringPointer(relay.AdviceThread(12)), stringPointer(relay.AdviceThread(15)), stringPointer("42")
	store.Put("c", home, "主對話", "plain")
	store.Put("c", twelve, "建議十二", "plain")

	other, otherFound := store.Pop("c", fifteen)
	fallback, fallbackFound := store.Pop("c", nil)
	own, ownFound := store.Pop("c", twelve)
	homeReply, homeFound := store.Pop("c", home)

	if otherFound || other.Text != "" {
		t.Fatalf("advice 15 took %+v", other)
	}
	if !fallbackFound || fallback.Text != "主對話" {
		t.Fatalf("the general conversation took %+v (found %v)", fallback, fallbackFound)
	}
	if !ownFound || own.Text != "建議十二" || homeFound {
		t.Fatalf("advice 12 got %+v (found %v), topic 42 found again %v (%+v)", own, ownFound, homeFound, homeReply)
	}
}

// Feature: 回覆 relay
//
//	Scenario: 聊天裡只有建議討論的回覆時，一般對話與其他建議都取不到（advice-discussion-session: Replies do not cross）
//	  Given 同一個 chat 裡只有建議 12 的回覆
//	  When 一般對話（無話題）、話題 42、建議 15 取回覆，再由建議 12 取回覆
//	  Then 前三者都取不到；建議 12 取得自己的回覆，之後 relay 是空的
//
// spectra-scenario: advice-discussion-session / Replies do not cross
func Test_Relay_AdviceOnlyRepliesAreNotTakenByOthers(t *testing.T) {
	store := relay.New()
	twelve := stringPointer(relay.AdviceThread(12))
	store.Put("c", twelve, "建議十二", "plain")

	general, generalFound := store.Pop("c", nil)
	topic, topicFound := store.Pop("c", stringPointer("42"))
	another, anotherFound := store.Pop("c", stringPointer(relay.AdviceThread(15)))
	own, ownFound := store.Pop("c", twelve)
	_, leftFound := store.Pop("c", twelve)

	if generalFound || topicFound || anotherFound || general.Text != "" || topic.Text != "" || another.Text != "" {
		t.Fatalf("others took %+v (%v) / %+v (%v) / %+v (%v)", general, generalFound, topic, topicFound, another, anotherFound)
	}
	if !ownFound || own.Text != "建議十二" || leftFound {
		t.Fatalf("advice 12 got %+v (found %v), found again %v", own, ownFound, leftFound)
	}
}
