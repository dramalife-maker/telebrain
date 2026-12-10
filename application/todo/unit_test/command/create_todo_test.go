package command_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"telebrain/application/todo/command"
	"telebrain/application/todo/dto"
	"telebrain/application/todo/unit_test/fake"
	"telebrain/domain/event"
	"telebrain/domain/todo"
)

func pointerTo[T any](value T) *T { return &value }

func newCreate() (*command.CreateTodo, *fake.Todos, *fake.Publisher) {
	repository := fake.NewTodos()
	publisher := &fake.Publisher{}
	return command.NewCreateTodo(repository, publisher, func() time.Time { return fixedNow }), repository, publisher
}

// Feature: 新增待辦
//
//	Scenario: 欄位去空白後寫入，來源依種類記錄（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 帶標題、內文、期限與不同來源的輸入
//	  When 呼叫 CreateTodo
//	  Then 寫入去空白的標題與內文；manual 來源為 {}、chat 來源帶 chat_id 與 thread_id、advice 來源帶 advice_id
func Test_CreateTodo_Handle_StoresTrimmedFieldsAndSource_Table(t *testing.T) {
	tests := []struct {
		name           string
		source         dto.Source
		advices        map[int64]bool
		wantSourceType *string
		wantSource     *string
	}{
		{name: "no source"},
		{name: "manual", source: dto.Source{Manual: true}, wantSourceType: pointerTo("manual"), wantSource: pointerTo("{}")},
		{name: "chat with numeric id and thread", source: dto.Source{ChatID: " 1001 ", ThreadID: "42"}, wantSourceType: pointerTo("chat"), wantSource: pointerTo(`{"chat_id":1001,"thread_id":"42"}`)},
		{name: "chat without thread", source: dto.Source{ChatID: "1001"}, wantSourceType: pointerTo("chat"), wantSource: pointerTo(`{"chat_id":1001,"thread_id":null}`)},
		{name: "chat with a non numeric id", source: dto.Source{ChatID: "abc"}, wantSourceType: pointerTo("chat"), wantSource: pointerTo(`{"chat_id":"abc","thread_id":null}`)},
		{name: "inbox candidate in a topic", source: dto.Source{InboxCandidate: &dto.InboxCandidateSource{ChatID: -100777, ThreadID: pointerTo("42"), MessageID: 9001}}, wantSourceType: pointerTo("inbox_candidate"), wantSource: pointerTo(`{"chat_id":-100777,"thread_id":"42","message_id":9001}`)},
		{name: "inbox candidate in a direct chat wins over chat", source: dto.Source{InboxCandidate: &dto.InboxCandidateSource{ChatID: 111, MessageID: 5}, ChatID: "1001"}, wantSourceType: pointerTo("inbox_candidate"), wantSource: pointerTo(`{"chat_id":111,"thread_id":null,"message_id":5}`)},
		{name: "advice wins over chat", source: dto.Source{AdviceID: pointerTo(int64(7)), ChatID: "1001"}, advices: map[int64]bool{7: true}, wantSourceType: pointerTo("inbox_advice"), wantSource: pointerTo(`{"advice_id":7}`)},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			handler, repository, publisher := newCreate()
			repository.Advices = testCase.advices

			id, err := handler.Handle(context.Background(), dto.CreateTodoInput{
				Title: "  買牛奶  ", Content: "  2L  ", DueAt: pointerTo(" 2026-12-01 "), Source: testCase.source,
			})

			if err != nil {
				t.Fatalf("Handle: %v", err)
			}
			stored, _ := repository.Get(context.Background(), id)
			if stored.Title != "買牛奶" || stored.Content != "2L" || stored.DueAt == nil || stored.DueAt.String() != "2026-12-01" {
				t.Fatalf("stored = %+v", stored)
			}
			if !equalPointers(stored.SourceType, testCase.wantSourceType) || !equalPointers(stored.Source, testCase.wantSource) {
				t.Fatalf("source = %v %v, want %v %v", deref(stored.SourceType), deref(stored.Source), deref(testCase.wantSourceType), deref(testCase.wantSource))
			}
			if topics := publisher.Topics(); len(topics) != 1 || topics[0] != event.TopicTodos {
				t.Fatalf("published %v", topics)
			}
		})
	}
}

func equalPointers(left, right *string) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func deref(value *string) string {
	if value == nil {
		return "<nil>"
	}
	return *value
}

// Feature: 新增待辦
//
//	Scenario: 驗證失敗時不寫入也不發布事件（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 各種不合法的輸入
//	  When 呼叫 CreateTodo
//	  Then 回傳對應的錯誤，資料庫沒有新增，也沒有發布 todos
func Test_CreateTodo_Handle_RejectsInvalidInput_Table(t *testing.T) {
	tooManyParams := map[string]string{}
	for index := range 21 {
		tooManyParams[string(rune('a'+index))] = "v"
	}
	tests := []struct {
		name    string
		input   dto.CreateTodoInput
		wantErr error
	}{
		{name: "blank title", input: dto.CreateTodoInput{Title: "  "}, wantErr: todo.ErrBlankTitle},
		{name: "title too long", input: dto.CreateTodoInput{Title: strings.Repeat("字", 201)}, wantErr: todo.ErrTitleTooLong},
		{name: "bad due date", input: dto.CreateTodoInput{Title: "a", DueAt: pointerTo("2026-13-40")}, wantErr: todo.ErrBadDate},
		{name: "bad start date", input: dto.CreateTodoInput{Title: "a", StartAt: pointerTo("soon")}, wantErr: todo.ErrBadDate},
		{name: "start after due", input: dto.CreateTodoInput{Title: "a", StartAt: pointerTo("2026-12-02"), DueAt: pointerTo("2026-12-01")}, wantErr: todo.ErrStartAfterDue},
		{name: "unknown type", input: dto.CreateTodoInput{Title: "a", TypeID: pointerTo(int64(99))}, wantErr: todo.ErrUnknownType},
		{name: "unknown advice", input: dto.CreateTodoInput{Title: "a", Source: dto.Source{AdviceID: pointerTo(int64(99))}}, wantErr: todo.ErrUnknownAdvice},
		{name: "param value too long", input: dto.CreateTodoInput{Title: "a", Params: map[string]string{"k": strings.Repeat("x", 501)}}, wantErr: todo.ErrParamValueTooLong},
		{name: "too many params", input: dto.CreateTodoInput{Title: "a", Params: tooManyParams}, wantErr: todo.ErrTooManyParams},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			handler, repository, publisher := newCreate()

			_, err := handler.Handle(context.Background(), testCase.input)

			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("error = %v, want %v", err, testCase.wantErr)
			}
			if stored, _ := repository.ListByStatus(context.Background(), "", 10); len(stored) != 0 || len(publisher.Topics()) != 0 {
				t.Fatalf("stored %d todos, published %v", len(stored), publisher.Topics())
			}
		})
	}
}

// Feature: 新增待辦
//
//	Scenario: 參數寫入、儲存失敗不發布
//	  Given 帶參數的輸入；另一個儲存會失敗的情境
//	  When 呼叫 CreateTodo
//	  Then 成功時參數存成 JSON；失敗時回傳錯誤且沒有發布事件
func Test_CreateTodo_Handle_StoresParams_AndSkipsPublishOnFailure(t *testing.T) {
	handler, repository, publisher := newCreate()

	id, err := handler.Handle(context.Background(), dto.CreateTodoInput{Title: "a", Params: map[string]string{"assignee": "小明", "blank": ""}})
	stored, _ := repository.Get(context.Background(), id)

	if err != nil || stored.Params == nil || *stored.Params != `{"assignee":"小明"}` {
		t.Fatalf("err=%v params=%v", err, deref(stored.Params))
	}
	if len(publisher.Topics()) != 1 {
		t.Fatalf("published %v", publisher.Topics())
	}

	failing, failingRepository, failingPublisher := newCreate()
	failingRepository.FailWith = errors.New("disk full")
	if _, err := failing.Handle(context.Background(), dto.CreateTodoInput{Title: "a"}); err == nil || len(failingPublisher.Topics()) != 0 {
		t.Fatalf("err=%v published=%v", err, failingPublisher.Topics())
	}
}

// Feature: 新增待辦
//
//	Scenario: 可直接建立進行中的待辦；沒給開始時間就用現在（daily-planning: Quick add todo）
//	  Given 省略狀態、open、doing、doing 且帶開始時間的輸入
//	  When 呼叫 CreateTodo
//	  Then 前兩者是未開始且沒有開始時間；第三者進行中、開始時間是現在；第四者保留給的開始時間
//
// spectra-scenario: daily-planning / Form submits all fields
func Test_CreateTodo_Handle_Status_Table(t *testing.T) {
	tests := []struct {
		name       string
		status     *string
		startAt    *string
		wantStatus string
		wantStart  string
	}{
		{name: "omitted", wantStatus: todo.StatusOpen},
		{name: "open", status: pointerTo("open"), wantStatus: todo.StatusOpen},
		{name: "doing", status: pointerTo("doing"), wantStatus: todo.StatusDoing, wantStart: todo.StartWhenBecomingDoing(todo.StatusOpen, todo.StatusDoing, nil, fixedNow).String()},
		{name: "doing with a start", status: pointerTo("doing"), startAt: pointerTo("2026-11-01"), wantStatus: todo.StatusDoing, wantStart: "2026-11-01"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			handler, repository, _ := newCreate()

			id, err := handler.Handle(context.Background(), dto.CreateTodoInput{Title: "報價單", Status: testCase.status, StartAt: testCase.startAt})

			if err != nil {
				t.Fatalf("Handle: %v", err)
			}
			stored, _ := repository.Get(context.Background(), id)
			start := ""
			if stored.StartAt != nil {
				start = stored.StartAt.String()
			}
			if stored.Status != testCase.wantStatus || start != testCase.wantStart {
				t.Fatalf("status %q start %q, want %q %q", stored.Status, start, testCase.wantStatus, testCase.wantStart)
			}
		})
	}
}

// Feature: 新增待辦
//
//	Scenario: 只能建立未開始或進行中（daily-planning: Quick add todo）
//	  Given 狀態是 done、cancelled、空字串或其他字
//	  When 呼叫 CreateTodo
//	  Then 回 ErrInvalidStatus，沒有寫入
func Test_CreateTodo_Handle_RefusesOtherStatuses(t *testing.T) {
	for _, status := range []string{"done", "cancelled", "", "later"} {
		handler, repository, publisher := newCreate()

		_, err := handler.Handle(context.Background(), dto.CreateTodoInput{Title: "a", Status: &status})

		if !errors.Is(err, todo.ErrInvalidStatus) {
			t.Errorf("status %q: error = %v", status, err)
		}
		if stored, _ := repository.ListByStatus(context.Background(), "", 10); len(stored) != 0 || len(publisher.Topics()) != 0 {
			t.Errorf("status %q: stored %d, published %v", status, len(stored), publisher.Topics())
		}
	}
}
