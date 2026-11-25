package followup_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	followupquery "telebrain/application/followup/query"
	followupfake "telebrain/application/followup/unit_test/fake"
	followupctrl "telebrain/controllers/followup"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	domain "telebrain/domain/followup"

	"github.com/gofiber/fiber/v3"
)

func get(t *testing.T, repository *followupfake.Followups) (int, map[string]any) {
	t.Helper()
	controller := followupctrl.NewController(followupquery.NewListFollowups(repository))
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/followups", handler.ResponseHandler(controller.List))
	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/followups", nil), fiber.TestConfig{Timeout: 5 * time.Second})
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

// Feature: 主控台進行中工作
//
//	Scenario: GET /api/followups 只列 active 的追蹤，next_run 以台灣時間顯示到分鐘，附嘗試次數（go-heartbeat-followups: Followup parity）
//	  Given 一筆 active（UTC 01:00、已嘗試 2 次）、一筆 done、一筆 abandoned
//	  When 讀取清單
//	  Then 200、ok 為 true、只有 active 那筆：id、title、next_run「2026-08-01 09:00」、attempt_count 2
func Test_Controller_List(t *testing.T) {
	repository := followupfake.NewFollowups()
	next := time.Date(2026, 8, 1, 1, 0, 0, 0, time.UTC)
	repository.Put(domain.Followup{Title: "查 CI", NextRun: next, AttemptCount: 2})
	repository.Put(domain.Followup{Title: "完成的", NextRun: next, Status: domain.StatusDone})
	repository.Put(domain.Followup{Title: "放棄的", NextRun: next, Status: domain.StatusAbandoned})

	status, body := get(t, repository)

	items, _ := body["followups"].([]any)
	if status != http.StatusOK || body["ok"] != true || len(items) != 1 {
		t.Fatalf("status %d, body %v", status, body)
	}
	item := items[0].(map[string]any)
	if item["id"] != float64(1) || item["title"] != "查 CI" || item["next_run"] != "2026-08-01 09:00" || item["attempt_count"] != float64(2) {
		t.Fatalf("item = %v", item)
	}
}
