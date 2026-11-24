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

var fixedNow = time.Date(2026, 11, 5, 17, 0, 0, 0, time.UTC)

func newUpdate() (*command.UpdateTodo, *fake.Todos, *fake.Publisher) {
	repository := fake.NewTodos()
	publisher := &fake.Publisher{}
	return command.NewUpdateTodo(repository, publisher, func() time.Time { return fixedNow }), repository, publisher
}

func mustWhen(text string) *todo.When {
	when, err := todo.ParseWhen(text)
	if err != nil {
		panic(err)
	}
	return &when
}

func seedOpen(repository *fake.Todos) int64 {
	return repository.Seed(todo.Todo{Title: "原標題", Content: "原內文", Status: todo.StatusOpen, DueAt: mustWhen("2026-12-10")})
}

// Feature: 更新待辦
//
//	Scenario: 部分更新只改有給的欄位（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 一筆待辦與各種 patch
//	  When 呼叫 UpdateTodo
//	  Then 省略的欄位不變，空白或 null 的內文與期限被清除，標題去空白，並發布 todos
func Test_UpdateTodo_Handle_AppliesPartialPatch_Table(t *testing.T) {
	tests := []struct {
		name  string
		input dto.UpdateTodoInput
		check func(t *testing.T, got todo.Todo)
	}{
		{
			name:  "title only",
			input: dto.UpdateTodoInput{Title: pointerTo("  新標題  ")},
			check: func(t *testing.T, got todo.Todo) {
				if got.Title != "新標題" || got.Content != "原內文" || got.DueAt == nil || got.DueAt.String() != "2026-12-10" {
					t.Fatalf("todo = %+v", got)
				}
			},
		},
		{
			name:  "content cleared by null",
			input: dto.UpdateTodoInput{Content: todo.OptionalString{Set: true}},
			check: func(t *testing.T, got todo.Todo) {
				if got.Content != "" || got.Title != "原標題" {
					t.Fatalf("todo = %+v", got)
				}
			},
		},
		{
			name:  "due cleared and start set",
			input: dto.UpdateTodoInput{DueAt: todo.OptionalString{Set: true}, StartAt: todo.OptionalString{Set: true, Value: pointerTo("2026-12-01")}},
			check: func(t *testing.T, got todo.Todo) {
				if got.DueAt != nil || got.StartAt == nil || got.StartAt.String() != "2026-12-01" {
					t.Fatalf("todo = %+v", got)
				}
			},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			handler, repository, publisher := newUpdate()
			testCase.input.ID = seedOpen(repository)

			err := handler.Handle(context.Background(), testCase.input)

			if err != nil {
				t.Fatalf("Handle: %v", err)
			}
			got, _ := repository.Get(context.Background(), testCase.input.ID)
			testCase.check(t, got)
			if topics := publisher.Topics(); len(topics) != 1 || topics[0] != event.TopicTodos {
				t.Fatalf("published %v", topics)
			}
		})
	}
}

// Feature: 更新待辦
//
//	Scenario: 狀態變更處理開始時間與完成時間（go-todos-mcp-events: Todo and todo type API parity）
//	  Given open 的待辦
//	  When 改成 doing、改成 done、再存 done、改回 open
//	  Then doing 且沒有開始時間時填入本地時間；done 設完成時間、再存 done 不變、離開 done 清除
func Test_UpdateTodo_Handle_ManagesStartAndCompletion(t *testing.T) {
	handler, repository, _ := newUpdate()
	id := seedOpen(repository)
	update := func(status string) todo.Todo {
		t.Helper()
		if err := handler.Handle(context.Background(), dto.UpdateTodoInput{ID: id, Status: pointerTo(status)}); err != nil {
			t.Fatalf("status %s: %v", status, err)
		}
		got, _ := repository.Get(context.Background(), id)
		return got
	}

	doing := update(todo.StatusDoing)
	done := update(todo.StatusDone)
	doneAgain := update(todo.StatusDone)
	reopened := update(todo.StatusOpen)

	if doing.StartAt == nil || doing.StartAt.String() != "2026-11-06 01:00" || doing.CompletedAt != nil {
		t.Fatalf("doing = %+v", doing)
	}
	if done.CompletedAt == nil || doneAgain.CompletedAt == nil || reopened.CompletedAt != nil {
		t.Fatalf("done=%v again=%v reopened=%v", done.CompletedAt, doneAgain.CompletedAt, reopened.CompletedAt)
	}
	if reopened.StartAt == nil || reopened.StartAt.String() != "2026-11-06 01:00" {
		t.Fatalf("leaving doing must keep the start time: %+v", reopened)
	}
}

// Feature: 更新待辦
//
//	Scenario: 不合法的更新被拒絕，不寫入也不發布（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 一筆待辦與不合法的 patch
//	  When 呼叫 UpdateTodo
//	  Then 回傳對應的錯誤，待辦不變，沒有發布事件
func Test_UpdateTodo_Handle_RejectsInvalidPatch_Table(t *testing.T) {
	tests := []struct {
		name    string
		input   dto.UpdateTodoInput
		wantErr error
	}{
		{name: "blank title", input: dto.UpdateTodoInput{Title: pointerTo(" ")}, wantErr: todo.ErrBlankTitle},
		{name: "title too long", input: dto.UpdateTodoInput{Title: pointerTo(strings.Repeat("字", 201))}, wantErr: todo.ErrTitleTooLong},
		{name: "invalid status", input: dto.UpdateTodoInput{Status: pointerTo("bogus")}, wantErr: todo.ErrInvalidStatus},
		{name: "bad due", input: dto.UpdateTodoInput{DueAt: todo.OptionalString{Set: true, Value: pointerTo("tomorrow")}}, wantErr: todo.ErrBadDate},
		{name: "start after due", input: dto.UpdateTodoInput{StartAt: todo.OptionalString{Set: true, Value: pointerTo("2026-12-11")}}, wantErr: todo.ErrStartAfterDue},
		{name: "unknown type", input: dto.UpdateTodoInput{TypeID: todo.OptionalInt64{Set: true, Value: pointerTo(int64(9))}}, wantErr: todo.ErrUnknownType},
		{name: "too many params", input: dto.UpdateTodoInput{Params: map[string]string{"a": strings.Repeat("x", 501)}}, wantErr: todo.ErrParamValueTooLong},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			handler, repository, publisher := newUpdate()
			testCase.input.ID = seedOpen(repository)

			err := handler.Handle(context.Background(), testCase.input)

			got, _ := repository.Get(context.Background(), testCase.input.ID)
			if !errors.Is(err, testCase.wantErr) || got.Title != "原標題" || len(publisher.Topics()) != 0 {
				t.Fatalf("err=%v todo=%+v published=%v", err, got, publisher.Topics())
			}
		})
	}
	handler, _, _ := newUpdate()
	if err := handler.Handle(context.Background(), dto.UpdateTodoInput{ID: 404, Title: pointerTo("x")}); !errors.Is(err, todo.ErrNotFound) {
		t.Fatalf("missing todo error = %v", err)
	}
}

// Feature: 更新待辦
//
//	Scenario: 參數 patch 合併進既有參數
//	  Given 帶參數的待辦
//	  When 以 patch 覆寫一個鍵並刪除另一個
//	  Then 儲存合併後的參數
func Test_UpdateTodo_Handle_MergesParams(t *testing.T) {
	handler, repository, _ := newUpdate()
	id := repository.Seed(todo.Todo{Title: "a", Status: todo.StatusOpen, Params: pointerTo(`{"a":"1","b":"2"}`)})

	err := handler.Handle(context.Background(), dto.UpdateTodoInput{ID: id, Params: map[string]string{"a": "9", "b": ""}})

	got, _ := repository.Get(context.Background(), id)
	if err != nil || got.Params == nil || *got.Params != `{"a":"9"}` {
		t.Fatalf("err=%v params=%v", err, deref(got.Params))
	}
}

// Feature: 只改狀態
//
//	Scenario: 狀態改變才發布事件（go-todos-mcp-events: MCP todo tools parity）
//	  Given open 的待辦
//	  When 設為 doing、再設為 doing、設不存在的待辦
//	  Then 第一次 Changed 並填開始時間且發布；第二次不變、不發布；第三次 Exists 為 false
func Test_SetTodoStatus_Handle_ReportsChange(t *testing.T) {
	repository := fake.NewTodos()
	publisher := &fake.Publisher{}
	handler := command.NewSetTodoStatus(repository, publisher, func() time.Time { return fixedNow })
	id := seedOpen(repository)

	first, firstErr := handler.Handle(context.Background(), id, todo.StatusDoing)
	second, secondErr := handler.Handle(context.Background(), id, todo.StatusDoing)
	missing, missingErr := handler.Handle(context.Background(), 404, todo.StatusDone)

	got, _ := repository.Get(context.Background(), id)
	if firstErr != nil || secondErr != nil || missingErr != nil {
		t.Fatalf("errors: %v %v %v", firstErr, secondErr, missingErr)
	}
	if !first.Exists || !first.Changed || second.Changed || !second.Exists || missing.Exists || missing.Changed {
		t.Fatalf("first=%+v second=%+v missing=%+v", first, second, missing)
	}
	if got.StartAt == nil || got.StartAt.String() != "2026-11-06 01:00" || len(publisher.Topics()) != 1 {
		t.Fatalf("todo=%+v published=%v", got, publisher.Topics())
	}
	if _, err := handler.Handle(context.Background(), id, "bogus"); !errors.Is(err, todo.ErrInvalidStatus) {
		t.Fatalf("invalid status error = %v", err)
	}
}

// Feature: 待辦事件發布
//
//	Scenario: 寫入失敗時不發布 todos（go-todos-mcp-events: Server-sent events parity）
//	  Given 寫入會失敗的儲存庫與一筆待辦
//	  When 呼叫 UpdateTodo 與 SetTodoStatus
//	  Then 兩者都回傳錯誤且沒有發布任何主題
func Test_TodoWrites_Fail_WithoutPublishing(t *testing.T) {
	update, updateRepository, updatePublisher := newUpdate()
	id := seedOpen(updateRepository)
	updateRepository.FailWith = errors.New("disk full")
	updateErr := update.Handle(context.Background(), dto.UpdateTodoInput{ID: id, Title: pointerTo("新")})

	repository, publisher := fake.NewTodos(), &fake.Publisher{}
	statusID := seedOpen(repository)
	repository.FailWith = errors.New("disk full")
	setStatus := command.NewSetTodoStatus(repository, publisher, func() time.Time { return fixedNow })
	_, statusErr := setStatus.Handle(context.Background(), statusID, todo.StatusDone)

	if updateErr == nil || statusErr == nil || len(updatePublisher.Topics()) != 0 || len(publisher.Topics()) != 0 {
		t.Fatalf("update=%v status=%v published=%v %v", updateErr, statusErr, updatePublisher.Topics(), publisher.Topics())
	}
}
