package heartbeat_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"telebrain/controllers/handler"
	heartbeatctrl "telebrain/controllers/heartbeat"
	"telebrain/controllers/middleware"
	domain "telebrain/domain/heartbeat"

	"github.com/gofiber/fiber/v3"
)

type storeFake struct{ delivered []time.Time }

func (store storeFake) Notices(context.Context) ([]domain.Notice, error) { return nil, nil }
func (store storeFake) CountDelivered(_ context.Context, day time.Time) (int, error) {
	count := 0
	for _, at := range store.delivered {
		if at.In(day.Location()).Format("2006-01-02") == day.Format("2006-01-02") {
			count++
		}
	}
	return count, nil
}
func (store storeFake) RecordDelivery(context.Context, []domain.Finding, time.Time) error { return nil }
func (store storeFake) RecordNotices(context.Context, []domain.Finding, time.Time) error  { return nil }
func (store storeFake) Prune(context.Context, time.Time) error                            { return nil }

func serve(t *testing.T, store storeFake, directory string) *fiber.App {
	t.Helper()
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.FixedZone("+08", 8*3600))
	controller := heartbeatctrl.NewController(store, directory, func() time.Time { return now })
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/heartbeat/today", handler.ResponseHandler(controller.Today))
	app.Get("/api/heartbeat/checklist", handler.ResponseHandler(controller.GetChecklist))
	app.Put("/api/heartbeat/checklist", handler.BodyHandler(controller.PutChecklist))
	return app
}

func call(t *testing.T, app *fiber.App, method, path, body string) (int, map[string]any) {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second})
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

// Feature: 心跳設定區塊的 API
//
//	Scenario: GET /api/heartbeat/today 回今天（台灣時間）已送出的筆數與上限 20
//	  Given 現在 2026-12-07 15:00，今天送出 3 則、昨天 1 則
//	  When GET /api/heartbeat/today
//	  Then 200，ok 為真、delivered 為 3、cap 為 20
//
// spectra-scenario: heartbeat / Heartbeat defaults and settings section
func Test_Controller_Today_CountsTheTaiwanDay(t *testing.T) {
	zone := time.FixedZone("+08", 8*3600)
	store := storeFake{delivered: []time.Time{
		time.Date(2026, 12, 7, 8, 0, 0, 0, zone), time.Date(2026, 12, 7, 9, 0, 0, 0, zone), time.Date(2026, 12, 7, 14, 0, 0, 0, zone), time.Date(2026, 12, 6, 23, 0, 0, 0, zone),
	}}

	status, body := call(t, serve(t, store, t.TempDir()), http.MethodGet, "/api/heartbeat/today", "")

	if status != http.StatusOK || body["ok"] != true || body["delivered"] != float64(3) || body["cap"] != float64(domain.DailyCap) {
		t.Fatalf("status %d, body %v", status, body)
	}
}

// Feature: 心跳設定區塊的 API
//
//	Scenario: 清單檔不存在時讀到空字串；存檔後讀回同樣的文字（換行統一為 \n），超過上限的文字被拒
//	  Given 空的工作目錄
//	  When GET、PUT 兩行清單、再 GET、PUT 超過 64 KB 的文字
//	  Then 先是空字串；存檔 200，檔案內容是兩行；讀回相同；超大的回 400 且檔案不變
//
// spectra-scenario: heartbeat / Heartbeat defaults and settings section
func Test_Controller_Checklist_ReadsAndWritesTheFile(t *testing.T) {
	directory := t.TempDir()
	app := serve(t, storeFake{}, directory)

	_, empty := call(t, app, http.MethodGet, "/api/heartbeat/checklist", "")
	saveStatus, _ := call(t, app, http.MethodPut, "/api/heartbeat/checklist", `{"content":"- [ ] 每週五寫週報\r\n- check mail\r\n"}`)
	stored, readErr := os.ReadFile(filepath.Join(directory, domain.File))
	_, read := call(t, app, http.MethodGet, "/api/heartbeat/checklist", "")
	hugeStatus, _ := call(t, app, http.MethodPut, "/api/heartbeat/checklist", `{"content":"`+strings.Repeat("a", heartbeatctrl.ChecklistMaxBytes+1)+`"}`)
	after, _ := os.ReadFile(filepath.Join(directory, domain.File))

	if empty["content"] != "" || saveStatus != http.StatusOK || readErr != nil || string(stored) != "- [ ] 每週五寫週報\n- check mail\n" || read["content"] != string(stored) || hugeStatus != http.StatusBadRequest || string(after) != string(stored) {
		t.Fatalf("empty %v, save %d, stored %q (%v), read %v, huge %d, after %q", empty, saveStatus, stored, readErr, read, hugeStatus, after)
	}
}
