package calendar_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	calendarquery "telebrain/application/calendar/query"
	schedulefake "telebrain/application/schedule/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	userclientfake "telebrain/application/userclient/unit_test/fake"
	calendarctrl "telebrain/controllers/calendar"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	"telebrain/domain/schedule"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/todo"

	"github.com/gofiber/fiber/v3"
)

func get(t *testing.T, path string) (int, map[string]any) {
	t.Helper()
	config := settingsdomain.NewFirstRunConfig()
	config.Scheduler.Timezone = "Asia/Taipei"
	settings := &userclientfake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
	todos, schedules := todofake.NewTodos(), schedulefake.NewSchedules()
	due, err := todo.ParseWhen("2026-11-23 18:00")
	if err != nil {
		t.Fatal(err)
	}
	todos.Seed(todo.Todo{Title: "寫報告", Content: "細節", Status: todo.StatusOpen, DueAt: &due})
	schedules.Put(schedule.Schedule{ID: 7, Title: "晨會", Kind: "static", Cron: "0 7 * * 1-5", IsRecurring: true, Status: "active"})
	now := time.Date(2026, 11, 20, 1, 30, 0, 0, time.UTC)
	controller := calendarctrl.NewController(calendarquery.NewGetCalendar(settings, todos, schedules, func() time.Time { return now }))
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/calendar", handler.QueryHandler(controller.Get))
	response, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil), fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	decoded := map[string]any{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("body %q: %v", raw, err)
	}
	return response.StatusCode, decoded
}

// Feature: 月曆 API
//
//	Scenario: GET /api/calendar 的待辦項目帶完整待辦欄位加上 kind、title、date、time，排程項目只帶 kind、id、title、date、time；回應有 ok、today、skipped_schedules（go-console-apis: Console API parity）
//	  Given 現在 2026-11-20 09:30（Asia/Taipei）；一筆 11-23 18:00 到期、title「寫報告」的待辦與一筆週間 07:00 的排程
//	  When 查 2026-11-23 到 2026-11-23
//	  Then 200、ok、today 2026-11-20、skipped_schedules 0；項目依序為排程（07:00，有 id 7）與待辦（18:00，title「寫報告」，status open，due_date 與 due_time 俱全）
func Test_Controller_Get_ShapesTodosAndSchedules(t *testing.T) {
	status, body := get(t, "/api/calendar?from=2026-11-23&to=2026-11-23")

	items, _ := body["items"].([]any)
	if status != http.StatusOK || body["ok"] != true || body["today"] != "2026-11-20" || body["skipped_schedules"] != float64(0) || len(items) != 2 {
		t.Fatalf("status %d, body %v", status, body)
	}
	schedule, todoItem := items[0].(map[string]any), items[1].(map[string]any)
	if schedule["kind"] != "schedule" || schedule["id"] != float64(7) || schedule["title"] != "晨會" || schedule["date"] != "2026-11-23" || schedule["time"] != "07:00" || len(schedule) != 5 {
		t.Fatalf("schedule item = %v", schedule)
	}
	if todoItem["kind"] != "todo" || todoItem["title"] != "寫報告" || todoItem["date"] != "2026-11-23" || todoItem["time"] != "18:00" ||
		todoItem["status"] != "open" || todoItem["due_date"] != "2026-11-23" || todoItem["due_time"] != "18:00" || todoItem["content"] != "細節" {
		t.Fatalf("todo item = %v", todoItem)
	}
}

// Feature: 月曆 API
//
//	Scenario: 範圍不合法回 400 與固定訊息，ok 為 false；缺少參數視為格式錯誤（go-console-apis: Console API parity）
//	  Given 反向範圍、43 天、缺 from、缺 to
//	  When 查詢
//	  Then 都是 400，error 為「from 不可晚於 to」「日期範圍不可超過 42 天」「from 須為 YYYY-MM-DD」「to 須為 YYYY-MM-DD」
func Test_Controller_Get_RejectsInvalidRanges(t *testing.T) {
	cases := []struct{ path, message string }{
		{"/api/calendar?from=2026-12-01&to=2026-11-01", "from 不可晚於 to"},
		{"/api/calendar?from=2026-11-01&to=2026-12-13", "日期範圍不可超過 42 天"},
		{"/api/calendar?to=2026-11-01", "from 須為 YYYY-MM-DD"},
		{"/api/calendar?from=2026-11-01", "to 須為 YYYY-MM-DD"},
	}
	for _, testCase := range cases {
		status, body := get(t, testCase.path)
		if status != http.StatusBadRequest || body["ok"] == true || body["error"] != testCase.message {
			t.Errorf("%s: %d %v", testCase.path, status, body)
		}
	}
}
