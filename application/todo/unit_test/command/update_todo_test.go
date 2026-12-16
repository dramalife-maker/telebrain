package command_test

import (
	"context"
	"errors"
	"reflect"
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
//	Scenario: done 改回 doing 保留開始時間（daily-planning: Todo status controls）
//	  Given done 的待辦，有開始時間與完成時間
//	  When 改成 doing
//	  Then 開始時間不變，完成時間清除
func Test_UpdateTodo_Handle_DoneToDoingKeepsTheStart(t *testing.T) {
	for _, start := range []string{"2026-11-01 08:00", "2026-11-01"} {
		t.Run(start, func(t *testing.T) {
			handler, repository, _ := newUpdate()
			completed := fixedNow.Add(-time.Hour)
			id := repository.Seed(todo.Todo{Title: "t", Status: todo.StatusDone, StartAt: mustWhen(start), CompletedAt: &completed})

			if err := handler.Handle(context.Background(), dto.UpdateTodoInput{ID: id, Status: pointerTo(todo.StatusDoing)}); err != nil {
				t.Fatal(err)
			}

			got, _ := repository.Get(context.Background(), id)
			if got.Status != todo.StatusDoing || got.StartAt == nil || got.StartAt.String() != start || got.CompletedAt != nil {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

// Feature: 更新待辦
//
//	Scenario: 提前開始改成實際開始（todo-record: Todo planned start）
//	  Given open 的待辦，預定開始晚於現在，有截止日
//	  When 改成 doing
//	  Then 開始時間改成現在的台灣分鐘，截止日不變
func Test_UpdateTodo_Handle_StartingEarlyReplacesThePlannedStart(t *testing.T) {
	for _, start := range []string{"2026-11-08", "2026-11-06 14:00"} {
		t.Run(start, func(t *testing.T) {
			handler, repository, _ := newUpdate()
			id := repository.Seed(todo.Todo{Title: "t", Status: todo.StatusOpen, StartAt: mustWhen(start), DueAt: mustWhen("2026-11-09")})

			if err := handler.Handle(context.Background(), dto.UpdateTodoInput{ID: id, Status: pointerTo(todo.StatusDoing)}); err != nil {
				t.Fatal(err)
			}

			got, _ := repository.Get(context.Background(), id)
			if got.Status != todo.StatusDoing || got.StartAt == nil || got.StartAt.String() != "2026-11-06 01:00" || got.DueAt.String() != "2026-11-09" {
				t.Fatalf("got %+v", got)
			}
		})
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

// Feature: 更新待辦
//
//	Scenario: 只把有變的欄位寫進 Patch（daily-planning: Todo updates write only the fields they change）
//	  Given 標題「原標題」、內文「原內文」、有期限的 open 待辦
//	  When 只改標題、再帶和現況相同的標題與內文、再把狀態改成 done
//	  Then 第一個 Patch 只有標題；第二個沒有標題也沒有內文；第三個只有狀態與完成時間；都帶更新時間
//
// spectra-scenario: daily-planning / Concurrent title edit and status change
func Test_UpdateTodo_Handle_PatchesOnlyWhatChanges(t *testing.T) {
	handler, repository, _ := newUpdate()
	id := seedOpen(repository)
	update := func(input dto.UpdateTodoInput) todo.Patch {
		t.Helper()
		input.ID = id
		before := len(repository.Patches)
		if err := handler.Handle(context.Background(), input); err != nil {
			t.Fatal(err)
		}
		if len(repository.Patches) != before+1 {
			t.Fatalf("patches: %d before, %d after", before, len(repository.Patches))
		}
		return repository.Patches[before]
	}

	renamed := update(dto.UpdateTodoInput{Title: pointerTo("新標題")})
	same := update(dto.UpdateTodoInput{Title: pointerTo("新標題"), Content: todo.OptionalString{Set: true, Value: pointerTo("原內文")}})
	done := update(dto.UpdateTodoInput{Status: pointerTo(todo.StatusDone)})

	only := func(patch todo.Patch) todo.Patch { patch.At = time.Time{}; return patch }
	title, status := "新標題", todo.StatusDone
	if !reflect.DeepEqual(only(renamed), todo.Patch{Title: &title}) {
		t.Fatalf("renamed = %+v", renamed)
	}
	if !reflect.DeepEqual(only(same), todo.Patch{}) {
		t.Fatalf("same values still wrote a field: %+v", same)
	}
	if !reflect.DeepEqual(only(done), todo.Patch{Status: &status, Completed: todo.CompletedNow}) {
		t.Fatalf("done = %+v", done)
	}
	if !renamed.At.Equal(fixedNow) || !same.At.Equal(fixedNow) || !done.At.Equal(fixedNow) {
		t.Fatalf("updated_at times: %v %v %v", renamed.At, same.At, done.At)
	}
}

// Feature: 更新待辦
//
//	Scenario: 完成時間只在狀態離開或進入 done 時動（daily-planning: Todo updates write only the fields they change）
//	  Given done 且有完成時間的待辦，與 open 但殘留完成時間的待辦
//	  When 前者再存 done、改回 open；後者改標題
//	  Then 再存 done 不動完成時間；改回 open 清除；殘留的完成時間在後者任何更新時清除
func Test_UpdateTodo_Handle_ChangesCompletionOnlyAcrossDone(t *testing.T) {
	handler, repository, _ := newUpdate()
	completedAt := fixedNow.Add(-time.Hour)
	done := repository.Seed(todo.Todo{Title: "a", Status: todo.StatusDone, CompletedAt: &completedAt})
	stale := repository.Seed(todo.Todo{Title: "b", Status: todo.StatusOpen, CompletedAt: &completedAt})
	last := func() todo.Patch { return repository.Patches[len(repository.Patches)-1] }

	_ = handler.Handle(context.Background(), dto.UpdateTodoInput{ID: done, Status: pointerTo(todo.StatusDone)})
	again := last()
	_ = handler.Handle(context.Background(), dto.UpdateTodoInput{ID: done, Status: pointerTo(todo.StatusOpen)})
	reopened := last()
	_ = handler.Handle(context.Background(), dto.UpdateTodoInput{ID: stale, Title: pointerTo("c")})
	cleaned := last()

	if again.Completed != todo.CompletedKeep || again.Status != nil || reopened.Completed != todo.CompletedClear || cleaned.Completed != todo.CompletedClear {
		t.Fatalf("again %+v, reopened %+v, cleaned %+v", again, reopened, cleaned)
	}
}

// Feature: 只改狀態
//
//	Scenario: 只寫狀態、開始時間與完成時間，狀態沒變就不寫（daily-planning: Todo updates write only the fields they change）
//	  Given open 的待辦
//	  When 設為 doing、再設為 doing、設為 done、設不存在的待辦
//	  Then 第一次 Patch 有狀態與補的開始時間、沒有其他欄位；第二次沒有寫入；第三次有狀態與完成時間；不存在的待辦沒有寫入
func Test_SetTodoStatus_Handle_WritesOnlyStatusStartAndCompletion(t *testing.T) {
	repository := fake.NewTodos()
	handler := command.NewSetTodoStatus(repository, &fake.Publisher{}, func() time.Time { return fixedNow })
	id := seedOpen(repository)

	_, _ = handler.Handle(context.Background(), id, todo.StatusDoing)
	_, _ = handler.Handle(context.Background(), id, todo.StatusDoing)
	_, _ = handler.Handle(context.Background(), id, todo.StatusDone)
	_, _ = handler.Handle(context.Background(), 404, todo.StatusDone)

	if len(repository.Patches) != 2 {
		t.Fatalf("patches = %+v", repository.Patches)
	}
	doing, done := repository.Patches[0], repository.Patches[1]
	if doing.Status == nil || *doing.Status != todo.StatusDoing || !doing.StartAt.Set || doing.StartAt.Value == nil || doing.StartAt.Value.String() != "2026-11-06 01:00" ||
		doing.Title != nil || doing.Content != nil || doing.DueAt.Set || doing.TypeID.Set || doing.Params.Set || doing.Completed != todo.CompletedKeep {
		t.Fatalf("doing = %+v", doing)
	}
	if done.Status == nil || *done.Status != todo.StatusDone || done.Completed != todo.CompletedNow || done.StartAt.Set {
		t.Fatalf("done = %+v", done)
	}
}
