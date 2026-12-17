package usage_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	usagequery "telebrain/application/usage/query"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	usagectrl "telebrain/controllers/usage"
	"telebrain/domain/usage"

	"pkg/taipei"

	"github.com/gofiber/fiber/v3"
)

// storeFake answers every range with runs and the oldest run with first; err fails every read.
type storeFake struct {
	usage.Repository
	runs  []usage.Run
	first *time.Time
	err   error
	since time.Time
}

func (fake *storeFake) Since(_ context.Context, since time.Time) ([]usage.Run, error) {
	fake.since = since
	return fake.runs, fake.err
}

func (fake *storeFake) FirstEndedAt(context.Context) (*time.Time, error) { return fake.first, fake.err }

func count(value int64) *int64 { return &value }

func get(t *testing.T, store *storeFake, path string) (int, map[string]any) {
	t.Helper()
	now := time.Date(2026, 12, 17, 17, 40, 0, 0, taipei.Location)
	controller := usagectrl.NewController(usagequery.NewGetUsage(store).WithClock(func() time.Time { return now }))
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/usage", handler.QueryHandler(controller.Get))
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

// Feature: AI 用量 API
//
//	Scenario: 近 7 天的用量：總數、依用途、依後端與每天一格；沒回報的後端 token 是 null；回最早一筆的時間
//	  Given 17 日 17:40；排程 12 一筆已回報 1000 token，agy 主對話一筆沒回報；最早一筆是 12 月 1 日
//	  When 查 range=7d
//	  Then 200；since 是 11 日 00:00+08:00；兩筆、token 1000、未回報 1；依用途有排程 S-12；agy 的 tokens_total 是 null；series 7 格
//
// spectra-scenario: ai-usage / Schedules are split
// spectra-scenario: ai-usage / Backend that never reports tokens
func Test_Controller_Get_ShapesTheUsage(t *testing.T) {
	first := time.Date(2026, 12, 1, 9, 2, 11, 0, taipei.Location)
	id, title := int64(12), "每日早報"
	store := &storeFake{first: &first, runs: []usage.Run{
		{EndedAt: time.Date(2026, 12, 16, 8, 0, 0, 0, taipei.Location), Kind: "schedule", ScheduleID: &id, ScheduleTitle: &title, Agent: "claude-code", Model: "default", DurationMS: 52000, OK: true, InputTokens: count(400), OutputTokens: count(600), ToolCalls: 4},
		{EndedAt: time.Date(2026, 12, 17, 9, 0, 0, 0, taipei.Location), Kind: "chat", Agent: "agy", Model: "default", DurationMS: 3000, OK: true},
	}}

	status, body := get(t, store, "/api/usage?range=7d")

	totals, _ := body["totals"].(map[string]any)
	tokens, _ := totals["tokens"].(map[string]any)
	if status != http.StatusOK || body["range"] != "7d" || body["since"] != "2026-12-11T00:00:00+08:00" || body["first_recorded_at"] != "2026-12-01T09:02:11+08:00" {
		t.Fatalf("status %d, body %v", status, body)
	}
	if totals["runs"] != float64(2) || totals["failed"] != float64(0) || totals["tool_calls"] != float64(4) || totals["unreported_runs"] != float64(1) || tokens["total"] != float64(1000) || tokens["input"] != float64(400) {
		t.Fatalf("totals %v", totals)
	}
	sources, _ := body["by_source"].([]any)
	backends, _ := body["by_backend"].([]any)
	series, _ := body["series"].([]any)
	if len(sources) != 2 || len(backends) != 2 || len(series) != 7 {
		t.Fatalf("sources %v, backends %v, series %v", sources, backends, series)
	}
	labels := map[string]map[string]any{}
	for _, source := range sources {
		entry := source.(map[string]any)
		labels[entry["key"].(string)] = entry
	}
	if schedule := labels["schedule:12"]; schedule == nil || schedule["label"] != "排程 S-12（每日早報）" || schedule["kind"] != "schedule" || schedule["tokens_total"] != float64(1000) {
		t.Errorf("schedule source %v", labels)
	}
	for _, backend := range backends {
		entry := backend.(map[string]any)
		if value, present := entry["tokens_total"]; entry["agent"] == "agy" && (!present || value != nil || entry["unreported_runs"] != float64(1)) {
			t.Errorf("agy backend %v", entry)
		}
	}
}

// Feature: AI 用量 API
//
//	Scenario: 不認得的期間當近 7 天；今天每小時一格到現在；沒有紀錄時 first_recorded_at 是 null；讀取失敗回 500
//	  Given 空的資料表，與一個讀取會失敗的資料表
//	  When 查 range=year、range=today、再查失敗的
//	  Then year 回 7d；today 有 18 格；first_recorded_at 是 null；失敗的是 500
//
// spectra-scenario: ai-usage / Unknown range falls back to 7 days
// spectra-scenario: ai-usage / Today stops at the current hour
func Test_Controller_Get_RangesAndFailure(t *testing.T) {
	_, year := get(t, &storeFake{}, "/api/usage?range=year")
	_, today := get(t, &storeFake{}, "/api/usage?range=today")
	status, _ := get(t, &storeFake{err: errors.New("locked")}, "/api/usage")

	if year["range"] != "7d" || year["first_recorded_at"] != nil {
		t.Errorf("year %v", year)
	}
	if series, _ := today["series"].([]any); today["range"] != "today" || len(series) != 18 {
		t.Errorf("today %v", today)
	}
	if status != http.StatusInternalServerError {
		t.Errorf("failure status %d", status)
	}
}
