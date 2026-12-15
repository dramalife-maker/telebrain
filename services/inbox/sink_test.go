package inbox_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	todocommand "telebrain/application/todo/command"
	"telebrain/application/todo/unit_test/fake"
	domain "telebrain/domain/inbox"
	"telebrain/services/inbox"
)

// finderFake is a TodoFinder over fixed todos.
type finderFake struct {
	found map[int64]int64
	err   error
	asked []int64
}

func (finder *finderFake) FindInboxTodo(_ context.Context, _ int64, _ *string, messageID int64) (int64, bool, error) {
	finder.asked = append(finder.asked, messageID)
	id, found := finder.found[messageID]
	return id, found, finder.err
}

func newMytodo(finder domain.TodoFinder) (*inbox.MytodoSink, *fake.Todos) {
	repository := fake.NewTodos()
	create := todocommand.NewCreateTodo(repository, &fake.Publisher{}, func() time.Time { return time.Date(2026, 11, 22, 14, 0, 0, 0, time.UTC) })
	return inbox.NewMytodoSink(create, finder), repository
}

// Feature: 內建 mytodo 目的地
//
//	Scenario: 加入待辦：標題與內文照傳入的值，來源記下聊天、topic 與訊息；回傳的 ref 是待辦編號（go-inbox-candidates: Candidate actions are claimed）
//	  Given 一則 topic 內的紀錄與樣板內容，沒有既有待辦
//	  When 加入 mytodo 目的地
//	  Then 建立一筆待辦，source_type 為 inbox_candidate，source 為 {"chat_id":-100777,"thread_id":"42","message_id":9001}；回傳 ref 為該待辦編號字串
func Test_MytodoSink_CreatesATodoFromTheMessage(t *testing.T) {
	sink, repository := newMytodo(&finderFake{})
	thread := "42"
	record := domain.Record{MessageID: 9001, ChatID: -100777, ThreadID: &thread}
	content := domain.TodoContent(domain.Record{MessageID: 9001, ChatID: -100777, ThreadID: &thread, Text: str("請安排簡報")}, "工作群", "議題")

	reference, err := sink.Add(t.Context(), record, "查標籤並回覆", content)

	stored, _ := repository.Get(t.Context(), 1)
	if err != nil || reference != "1" || stored.Title != "查標籤並回覆" || stored.Content != content ||
		stored.SourceType == nil || *stored.SourceType != "inbox_candidate" || stored.Source == nil || !strings.HasPrefix(*stored.Source, `{"chat_id":-100777,"thread_id":"42","message_id":9001,"origin":"[inbox] -100777 (-100777)`) ||
		!strings.Contains(stored.Content, "id: -100777:42:9001") {
		t.Fatalf("reference %q, err %v, todo %+v", reference, err, stored)
	}
}

// Feature: 內建 mytodo 目的地
//
//	Scenario: 同一則訊息已有待辦時回傳既有編號、不建第二筆；查詢失敗就失敗、不建（remove-inbox-todo-destination: mytodo sink is idempotent）
//	  Given 訊息 9001 已有待辦 7，訊息 9002 沒有；一個查詢會失敗的 finder
//	  When 加入 9001、9002、以及在查詢失敗時加入
//	  Then 9001 回傳 7 且沒有新待辦；9002 建立新待辦；查詢失敗回錯誤且沒有建立
func Test_MytodoSink_ReturnsTheExistingTodo(t *testing.T) {
	sink, repository := newMytodo(&finderFake{found: map[int64]int64{9001: 7}})
	existing, existingErr := sink.Add(t.Context(), domain.Record{MessageID: 9001, ChatID: 1}, "t", "id: 1:_:9001")
	_, created := repository.Get(t.Context(), 1)
	fresh, freshErr := sink.Add(t.Context(), domain.Record{MessageID: 9002, ChatID: 1}, "t", "id: 1:_:9002")

	failing, failingRepository := newMytodo(&finderFake{err: errors.New("database is locked")})
	_, failingErr := failing.Add(t.Context(), domain.Record{MessageID: 9003, ChatID: 1}, "t", "id: 1:_:9003")
	_, createdAfterFailure := failingRepository.Get(t.Context(), 1)

	if existingErr != nil || existing != "7" || freshErr != nil || fresh != "1" || created == nil {
		t.Fatalf("existing %q (%v), fresh %q (%v)", existing, existingErr, fresh, freshErr)
	}
	if failingErr == nil || createdAfterFailure == nil {
		t.Fatalf("failing finder: err %v, created %v", failingErr, createdAfterFailure)
	}
}
