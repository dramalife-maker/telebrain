package query_test

import (
	"context"
	"errors"
	"testing"
	"time"

	calendarquery "telebrain/application/calendar/query"
	scheduling "telebrain/application/schedule"
	schedulefake "telebrain/application/schedule/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	userclientfake "telebrain/application/userclient/unit_test/fake"
	"telebrain/domain/schedule"
	settingsdomain "telebrain/domain/settings"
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

func settingsOf(timezone string) *userclientfake.Settings {
	config := settingsdomain.NewFirstRunConfig()
	config.Scheduler.Timezone = timezone
	return &userclientfake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
}

type fixture struct {
	settings  *userclientfake.Settings
	todos     *todofake.Todos
	schedules *schedulefake.Schedules
	now       time.Time
}

func newFixture() *fixture {
	return &fixture{settings: settingsOf("Asia/Taipei"), todos: todofake.NewTodos(), schedules: schedulefake.NewSchedules(), now: utc("2026-11-20 01:30")}
}

func (f *fixture) query() *calendarquery.GetCalendar {
	return calendarquery.NewGetCalendar(f.settings, f.todos, f.schedules, func() time.Time { return f.now })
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
//	Scenario: 「今天」與排程的日期由設定時區和可注入的時鐘決定（go-console-apis: Console API parity）
//	  Given 現在 2026-11-20 20:00 UTC；時區分別為 Asia/Taipei、UTC，以及從未存過設定
//	  When 查當天
//	  Then Asia/Taipei 的 today 是 2026-11-21；UTC 與沒有設定都是 2026-11-20
func Test_GetCalendar_TodayFollowsTheTimezone(t *testing.T) {
	f := newFixture()
	f.now = utc("2026-11-20 20:00")

	taipei, taipeiErr := f.query().Handle(t.Context(), "2026-11-20", "2026-11-20")
	f.settings.Result.Config.Scheduler.Timezone = "UTC"
	zero, zeroErr := f.query().Handle(t.Context(), "2026-11-20", "2026-11-20")
	f.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}
	empty, emptyErr := f.query().Handle(t.Context(), "2026-11-20", "2026-11-20")

	if taipeiErr != nil || zeroErr != nil || emptyErr != nil || taipei.Today != "2026-11-21" || zero.Today != "2026-11-20" || empty.Today != "2026-11-20" {
		t.Fatalf("today %q %q %q, errors %v %v %v", taipei.Today, zero.Today, empty.Today, taipeiErr, zeroErr, emptyErr)
	}
}

// Feature: 月曆
//
//	Scenario: 日期與範圍不合法回固定訊息：from／to 格式、from 晚於 to、超過 42 天（剛好 42 天可以）；設定壞掉、時區認不得與讀取失敗各有對應的錯誤（go-console-apis: Console API parity）
//	  Given 各種輸入與設定
//	  When 查詢
//	  Then 範圍錯誤的訊息為「from 須為 YYYY-MM-DD」「to 須為 YYYY-MM-DD」「from 不可晚於 to」「日期範圍不可超過 42 天」；42 天成功；壞設定是 InvalidSettingsError；認不得的時區是 BadSchedule 且帶「認不得的時區」；列待辦失敗是 ReadError「列出待辦失敗」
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
	f.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateInvalid, Reason: "壞掉"}
	_, invalidErr := f.query().Handle(t.Context(), "2026-11-01", "2026-11-02")
	var invalid *scheduling.InvalidSettingsError
	if !errors.As(invalidErr, &invalid) || invalid.Reason != "壞掉" {
		t.Fatalf("invalid settings: %v", invalidErr)
	}

	f = newFixture()
	f.settings = settingsOf("Mars/Base")
	_, zoneErr := f.query().Handle(t.Context(), "2026-11-01", "2026-11-02")
	var bad schedule.BadSchedule
	if !errors.As(zoneErr, &bad) {
		t.Fatalf("unknown zone: %v", zoneErr)
	}

	f = newFixture()
	_, readErr := calendarquery.NewGetCalendar(f.settings, failingTodos{f.todos}, f.schedules, func() time.Time { return f.now }).Handle(t.Context(), "2026-11-01", "2026-11-02")
	var failed *calendarquery.ReadError
	if !errors.As(readErr, &failed) {
		t.Fatalf("read failure: %v", readErr)
	}
}
