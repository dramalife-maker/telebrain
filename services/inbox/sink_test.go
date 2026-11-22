package inbox_test

import (
	"testing"
	"time"

	todocommand "telebrain/application/todo/command"
	"telebrain/application/todo/unit_test/fake"
	domain "telebrain/domain/inbox"
	"telebrain/services/inbox"
)

// Feature: 內建 mytodo 目的地
//
//	Scenario: 候選加入待辦：標題是內容第一個非空行，內文為內容，來源記下聊天、topic 與訊息；回傳的 ref 是待辦編號（go-inbox-candidates: Candidate actions are claimed）
//	  Given 一則 topic 內的紀錄與樣板內容
//	  When 加入 mytodo 目的地
//	  Then 建立一筆待辦，source_type 為 inbox_candidate，source 為 {"chat_id":-100777,"thread_id":"42","message_id":9001}；回傳 ref 為該待辦編號字串
func Test_MytodoSink_CreatesATodoFromTheMessage(t *testing.T) {
	repository := fake.NewTodos()
	create := todocommand.NewCreateTodo(repository, &fake.Publisher{}, func() time.Time { return time.Date(2026, 11, 22, 14, 0, 0, 0, time.UTC) })
	sink := inbox.NewMytodoSink(create)
	thread := "42"
	record := domain.Record{MessageID: 9001, ChatID: -100777, ThreadID: &thread}
	content := domain.TodoContent(domain.Record{MessageID: 9001, ChatID: -100777, ThreadID: &thread, Text: str("請安排簡報")}, "工作群", "議題")

	reference, err := sink.Add(t.Context(), record, content)

	stored, _ := repository.Get(t.Context(), 1)
	if err != nil || reference != "1" || stored.Title != "[inbox] 工作群 (-100777)" || stored.Content != content ||
		stored.SourceType == nil || *stored.SourceType != "inbox_candidate" || stored.Source == nil || *stored.Source != `{"chat_id":-100777,"thread_id":"42","message_id":9001}` {
		t.Fatalf("reference %q, err %v, todo %+v", reference, err, stored)
	}
}
