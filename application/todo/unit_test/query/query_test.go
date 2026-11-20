package query_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"telebrain/application/todo/dto"
	"telebrain/application/todo/query"
	"telebrain/application/todo/unit_test/fake"
	"telebrain/domain/todo"
)

var fixedNow = time.Date(2026, 11, 5, 17, 0, 0, 0, time.UTC)

type destination struct{ name *string }

func (provider destination) Handle(context.Context) (*string, error) { return provider.name, nil }

func pointerTo[T any](value T) *T { return &value }

// Feature: 待辦清單查詢
//
//	Scenario: 控制台清單帶本地今天、時區與外部目的地（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 時鐘 2026-11-05 17:00 UTC、Asia/Taipei、外部目的地「外部待辦」與 open、doing、done 各一筆
//	  When 呼叫 ListActiveTodos
//	  Then today 為 2026-11-06、timezone 與目的地帶出，只含 open 與 doing，沒有被截斷
func Test_ListActiveTodos_Handle_ReportsLocalToday(t *testing.T) {
	repository := fake.NewTodos()
	repository.Seed(todo.Todo{Title: "a", Status: todo.StatusOpen})
	repository.Seed(todo.Todo{Title: "b", Status: todo.StatusDoing})
	repository.Seed(todo.Todo{Title: "c", Status: todo.StatusDone})
	handler := query.NewListActiveTodos(repository, fake.Timezone("Asia/Taipei"), destination{name: pointerTo("外部待辦")}, func() time.Time { return fixedNow })

	result, err := handler.Handle(context.Background())

	if err != nil || result.Today != "2026-11-06" || result.Timezone != "Asia/Taipei" || result.ExternalDestination == nil ||
		*result.ExternalDestination != "外部待辦" || len(result.Todos) != 2 || result.IsTruncated {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
}

// Feature: 待辦清單查詢
//
//	Scenario: 超過 500 筆時只回前 500 筆並標示截斷
//	  Given 501 筆 open 待辦
//	  When 呼叫 ListActiveTodos
//	  Then 回 500 筆且 IsTruncated 為真
func Test_ListActiveTodos_Handle_TruncatesAtLimit(t *testing.T) {
	repository := fake.NewTodos()
	for range 501 {
		repository.Seed(todo.Todo{Title: "x", Status: todo.StatusOpen})
	}
	handler := query.NewListActiveTodos(repository, fake.Timezone("UTC"), destination{}, func() time.Time { return fixedNow })

	result, err := handler.Handle(context.Background())

	if err != nil || len(result.Todos) != query.ActiveListLimit || !result.IsTruncated {
		t.Fatalf("len=%d truncated=%v err=%v", len(result.Todos), result.IsTruncated, err)
	}
}

// Feature: 已完成待辦查詢
//
//	Scenario: 依本地日期範圍篩選並附上完成日期與時間（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 完成於 2026-11-05 17:30 UTC（台北 11-06 01:30）與 2026-11-01 00:00 UTC 的兩筆
//	  When 查 2026-11-06 到 2026-11-06
//	  Then 只回第一筆，完成日期 2026-11-06、時間 01:30
func Test_ListCompletedTodos_Handle_FiltersByLocalDate(t *testing.T) {
	repository := fake.NewTodos()
	repository.Seed(todo.Todo{Title: "in range", Status: todo.StatusDone, CompletedAt: pointerTo("2026-11-05 17:30:00")})
	repository.Seed(todo.Todo{Title: "out of range", Status: todo.StatusDone, CompletedAt: pointerTo("2026-11-01 00:00:00")})
	repository.Seed(todo.Todo{Title: "garbled time", Status: todo.StatusDone, CompletedAt: pointerTo("not a time")})
	handler := query.NewListCompletedTodos(repository, fake.Timezone("Asia/Taipei"))

	result, err := handler.Handle(context.Background(), dto.ListCompletedInput{From: "2026-11-06", To: "2026-11-06"})

	if err != nil || len(result) != 1 || result[0].Todo.Title != "in range" || result[0].CompletedDate != "2026-11-06" || result[0].CompletedTime != "01:30" {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
}

// Feature: 已完成待辦查詢
//
//	Scenario: 範圍不合法時回傳說明訊息（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 各種不合法的 from、to
//	  When 呼叫 ListCompletedTodos
//	  Then 回傳 InvalidRangeError，訊息與 Rust 版相同
func Test_ListCompletedTodos_Handle_RejectsBadRange_Table(t *testing.T) {
	tests := []struct {
		name        string
		input       dto.ListCompletedInput
		timezone    string
		wantMessage string
	}{
		{name: "bad from", input: dto.ListCompletedInput{From: "x", To: "2026-11-06"}, timezone: "UTC", wantMessage: "from 須為 YYYY-MM-DD"},
		{name: "bad to", input: dto.ListCompletedInput{From: "2026-11-06", To: "y"}, timezone: "UTC", wantMessage: "to 須為 YYYY-MM-DD"},
		{name: "from after to", input: dto.ListCompletedInput{From: "2026-11-07", To: "2026-11-06"}, timezone: "UTC", wantMessage: "from 不可晚於 to"},
		{name: "43 days", input: dto.ListCompletedInput{From: "2026-10-01", To: "2026-11-12"}, timezone: "UTC", wantMessage: "日期範圍不可超過 42 天"},
		{name: "unknown timezone", input: dto.ListCompletedInput{From: "2026-11-06", To: "2026-11-06"}, timezone: "Nowhere/City", wantMessage: `認不得的時區 "Nowhere/City"`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			handler := query.NewListCompletedTodos(fake.NewTodos(), fake.Timezone(testCase.timezone))

			_, err := handler.Handle(context.Background(), testCase.input)

			var rangeError *dto.InvalidRangeError
			if !errors.As(err, &rangeError) || rangeError.Message != testCase.wantMessage {
				t.Fatalf("error = %v, want message %q", err, testCase.wantMessage)
			}
		})
	}
	handler := query.NewListCompletedTodos(fake.NewTodos(), fake.Timezone("UTC"))
	if _, err := handler.Handle(context.Background(), dto.ListCompletedInput{From: "2026-11-01", To: "2026-12-12"}); err != nil {
		t.Fatalf("42 days must be accepted: %v", err)
	}
}
