package query_test

import (
	"context"
	"errors"
	"testing"
	"time"

	calendarquery "telebrain/application/calendar/query"
	schedulefake "telebrain/application/schedule/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/schedule"
	"telebrain/domain/todo"
)

func when(text string) *todo.When {
	parsed, err := todo.ParseWhen(text)
	if err != nil {
		panic(err)
	}
	return &parsed
}

func utc(text string) time.Time {
	parsed, err := time.Parse("2006-01-02 15:04", text)
	if err != nil {
		panic(err)
	}
	return parsed
}

type fixture struct {
	todos     *todofake.Todos
	schedules *schedulefake.Schedules
	now       time.Time
}

func newFixture() *fixture {
	return &fixture{todos: todofake.NewTodos(), schedules: schedulefake.NewSchedules(), now: utc("2026-11-20 01:30")}
}

func (f *fixture) query() *calendarquery.GetCalendar {
	return calendarquery.NewGetCalendar(f.todos, f.schedules, func() time.Time { return f.now })
}

func (f *fixture) seed() {
	f.todos.Seed(todo.Todo{Title: "open", Status: todo.StatusOpen, DueAt: when("2026-11-20 09:00")})
	f.todos.Seed(todo.Todo{Title: "done", Status: todo.StatusDone, DueAt: when("2026-11-21 10:00")})
	f.todos.Seed(todo.Todo{Title: "doing", Status: todo.StatusDoing, DueAt: when("2026-11-22")})
	f.todos.Seed(todo.Todo{Title: " ", Content: "內容", Status: todo.StatusOpen, DueAt: when("2026-11-23 18:00")})
	f.todos.Seed(todo.Todo{Title: "cancelled", Status: todo.StatusCancelled, DueAt: when("2026-11-21 08:00")})
	f.todos.Seed(todo.Todo{Title: "no due", Status: todo.StatusOpen})
	f.todos.Seed(todo.Todo{Title: "later", Status: todo.StatusOpen, DueAt: when("2026-12-31")})
	f.todos.Seed(todo.Todo{Title: "done later", Status: todo.StatusDone, DueAt: when("2026-12-31")})
	paused := utc("2026-11-19 00:00")
	f.schedules.Put(schedule.Schedule{ID: 1, Title: "平日七點", Kind: "static", Cron: "0 7 * * 1-5", IsRecurring: true, Status: "active"})
	f.schedules.Put(schedule.Schedule{ID: 2, Title: "暫停", Kind: "static", Cron: "0 7 * * 1-5", IsRecurring: true, Status: "active", PausedAt: &paused})
	f.schedules.Put(schedule.Schedule{ID: 3, Title: "已結束", Kind: "static", Cron: "0 7 * * 1-5", IsRecurring: true, Status: "done"})
	f.schedules.Put(schedule.Schedule{ID: 4, Title: "壞的", Kind: "static", Cron: "not-a-cron", IsRecurring: true, Status: "active"})
	f.schedules.Put(schedule.Schedule{ID: 5, Title: "一次性", Kind: "static", Cron: "2026-11-25 09:05", Status: "active"})
}

// failingTodos cannot list the active todos.
type failingTodos struct{ todo.Repository }

func (failingTodos) ListActive(context.Context, int) ([]todo.Todo, error) {
	return nil, errors.New("disk")
}

type line struct {
	kind, title, date, clock string
}

func lines(calendar calendarquery.Calendar) []line {
	var out []line
	for _, item := range calendar.Items {
		clock := "-"
		if item.Time != nil {
			clock = *item.Time
		}
		out = append(out, line{item.Kind, item.Title, item.Date, clock})
	}
	return out
}

func equalLines(left, right []line) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// Feature: 月曆
//
//	Scenario: 列出範圍內的待辦與排程：未完成與範圍內已完成的待辦依期限日、已取消與沒有期限的不列；title 空白用 content；有效排程每天一筆且略過週末與已過的時間；暫停與已結束的排程不列；壞規則的排程不列並計入略過數；結果依日期、時間、編號排序（go-console-apis: Console API parity）
//	  Given 現在 2026-11-20 09:30（Asia/Taipei，星期五）；各種待辦與排程
//	  When 查 2026-11-20 到 2026-11-24
//	  Then today 為 2026-11-20、略過 1 筆；項目依序為 11-20 09:00 open、11-21 10:00 done、11-22 doing（無時間）、11-23 07:00 平日七點、11-23 18:00 內容、11-24 07:00 平日七點
func Test_GetCalendar_ListsTodosAndSchedules(t *testing.T) {
	f := newFixture()
	f.seed()

	calendar, err := f.query().Handle(t.Context(), "2026-11-20", "2026-11-24")

	want := []line{
		{"todo", "open", "2026-11-20", "09:00"},
		{"todo", "done", "2026-11-21", "10:00"},
		{"todo", "doing", "2026-11-22", "-"},
		{"schedule", "平日七點", "2026-11-23", "07:00"},
		{"todo", "內容", "2026-11-23", "18:00"},
		{"schedule", "平日七點", "2026-11-24", "07:00"},
	}
	if err != nil || calendar.Today != "2026-11-20" || calendar.SkippedSchedules != 1 || !equalLines(lines(calendar), want) {
		t.Fatalf("calendar %+v, err %v\nlines %v", calendar, err, lines(calendar))
	}
	if first := calendar.Items[0]; first.Todo == nil || first.Todo.ID != 1 {
		t.Fatalf("a todo item carries its todo: %+v", first)
	}
}

// Feature: 月曆
//
//	Scenario: 「今天」與排程的日期一律是台灣時間，由可注入的時鐘決定（remove-scheduler-timezone: Time zone is fixed to Taiwan time）
//	  Given 現在 UTC 2026-11-20 15:59、16:00、20:00（台灣時間 23:59、隔天 00:00、隔天 04:00）
//	  When 查當天
//	  Then today 依序是 2026-11-20、2026-11-21、2026-11-21
func Test_GetCalendar_TodayIsTaiwanTime(t *testing.T) {
	tests := []struct{ now, want string }{
		{"2026-11-20 15:59", "2026-11-20"},
		{"2026-11-20 16:00", "2026-11-21"},
		{"2026-11-20 20:00", "2026-11-21"},
	}
	for _, testCase := range tests {
		t.Run(testCase.now, func(t *testing.T) {
			f := newFixture()
			f.now = utc(testCase.now)

			calendar, err := f.query().Handle(t.Context(), "2026-11-20", "2026-11-21")

			if err != nil || calendar.Today != testCase.want {
				t.Fatalf("today %q, err %v, want %q", calendar.Today, err, testCase.want)
			}
		})
	}
}

// Feature: 月曆
//
//	Scenario: 日期與範圍不合法回固定訊息：from／to 格式、from 晚於 to、超過 42 天（剛好 42 天可以）；讀取失敗是 ReadError（go-console-apis: Console API parity）
//	  Given 各種輸入與設定
//	  When 查詢
//	  Then 範圍錯誤的訊息為「from 須為 YYYY-MM-DD」「to 須為 YYYY-MM-DD」「from 不可晚於 to」「日期範圍不可超過 42 天」；42 天成功；列待辦失敗是 ReadError「列出待辦失敗」
func Test_GetCalendar_RejectsInvalidInput(t *testing.T) {
	ranges := []struct{ name, from, to, message string }{
		{"from format", "2026/11/01", "2026-11-05", "from 須為 YYYY-MM-DD"},
		{"to format", "2026-11-01", "", "to 須為 YYYY-MM-DD"},
		{"reversed", "2026-12-01", "2026-11-01", "from 不可晚於 to"},
		{"43 days", "2026-11-01", "2026-12-13", "日期範圍不可超過 42 天"},
	}
	for _, testCase := range ranges {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := newFixture().query().Handle(t.Context(), testCase.from, testCase.to)

			var rejected *calendarquery.RangeError
			if !errors.As(err, &rejected) || rejected.Message != testCase.message {
				t.Fatalf("err = %v, want %q", err, testCase.message)
			}
		})
	}

	if _, err := newFixture().query().Handle(t.Context(), "2026-11-01", "2026-12-12"); err != nil {
		t.Fatalf("42 days: %v", err)
	}

	f := newFixture()
	_, readErr := calendarquery.NewGetCalendar(failingTodos{f.todos}, f.schedules, func() time.Time { return f.now }).Handle(t.Context(), "2026-11-01", "2026-11-02")
	var failed *calendarquery.ReadError
	if !errors.As(readErr, &failed) {
		t.Fatalf("read failure: %v", readErr)
	}
}

// Feature: 月曆
//
//	Scenario: 未完成待辦依期間與範圍有交集列出，帶期間的起訖、逾期起日與階段（daily-planning: Calendar API）
//	  Given 現在台灣時間 2026-12-16 10:00；提前開始、跨過範圍起日、逾期、沒有截止日、預定開始、範圍之後才開始、只有期限、沒有日期的待辦
//	  When 查 2026-12-13 到 2026-12-19
//	  Then 各項只列一次，Date 是期限日（沒有期限給期間起日），Span 依規則算；期間與範圍沒有交集或沒有日期的不列
func Test_GetCalendar_ListsTodosBySpan(t *testing.T) {
	f := newFixture()
	f.now = utc("2026-12-16 02:00")
	f.todos.Seed(todo.Todo{Title: "early", Status: todo.StatusDoing, StartAt: when("2026-12-15 17:39"), DueAt: when("2026-12-18")})
	f.todos.Seed(todo.Todo{Title: "crosses", Status: todo.StatusDoing, StartAt: when("2026-12-10"), DueAt: when("2026-12-14")})
	f.todos.Seed(todo.Todo{Title: "overdue", Status: todo.StatusDoing, StartAt: when("2026-12-01"), DueAt: when("2026-12-05")})
	f.todos.Seed(todo.Todo{Title: "no due", Status: todo.StatusDoing, StartAt: when("2026-12-14")})
	f.todos.Seed(todo.Todo{Title: "planned", Status: todo.StatusOpen, StartAt: when("2026-12-17"), DueAt: when("2026-12-25")})
	f.todos.Seed(todo.Todo{Title: "after range", Status: todo.StatusOpen, StartAt: when("2026-12-21"), DueAt: when("2026-12-24")})
	f.todos.Seed(todo.Todo{Title: "overdue open", Status: todo.StatusOpen, StartAt: when("2026-12-01"), DueAt: when("2026-12-12")})
	f.todos.Seed(todo.Todo{Title: "due only", Status: todo.StatusOpen, DueAt: when("2026-12-19 09:00")})
	f.todos.Seed(todo.Todo{Title: "undated", Status: todo.StatusOpen})

	calendar, err := f.query().Handle(t.Context(), "2026-12-13", "2026-12-19")
	if err != nil {
		t.Fatal(err)
	}

	type row struct {
		title, date, start, end, overdue, phase string
		openEnd                                 bool
	}
	var got []row
	for _, item := range calendar.Items {
		if item.Span == nil {
			t.Fatalf("todo item without span: %+v", item)
		}
		got = append(got, row{item.Title, item.Date, item.Span.Start, item.Span.End, item.Span.OverdueFrom, item.Span.Phase, item.Span.OpenEnd})
	}
	want := []row{
		{"overdue", "2026-12-05", "2026-12-01", "2026-12-16", "2026-12-06", todo.PhaseInProgress, false},
		{"overdue open", "2026-12-12", "2026-12-01", "2026-12-16", "2026-12-13", todo.PhaseShouldStart, false},
		{"crosses", "2026-12-14", "2026-12-10", "2026-12-16", "2026-12-15", todo.PhaseInProgress, false},
		{"no due", "2026-12-14", "2026-12-14", "2026-12-16", "", todo.PhaseInProgress, true},
		{"early", "2026-12-18", "2026-12-15", "2026-12-18", "", todo.PhaseInProgress, false},
		{"due only", "2026-12-19", "2026-12-19", "2026-12-19", "", todo.PhaseDueOnly, false},
		{"planned", "2026-12-25", "2026-12-17", "2026-12-25", "", todo.PhasePlanned, false},
	}
	if len(got) != len(want) {
		t.Fatalf("items %+v", got)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("item %d = %+v, want %+v", index, got[index], want[index])
		}
	}
}
