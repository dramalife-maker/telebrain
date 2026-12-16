package schedule_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	scheduling "telebrain/application/schedule"
	"telebrain/application/schedule/command"
	"telebrain/application/schedule/query"
	"telebrain/application/schedule/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	schedulectrl "telebrain/controllers/schedule"
	"telebrain/domain/schedule"

	"github.com/gofiber/fiber/v3"
)

var now = time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)

type harness struct {
	app        *fiber.App
	repository *fake.Schedules
	publisher  *todofake.Publisher
	settings   *fake.Settings
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	repository, publisher := fake.NewSchedules(), &todofake.Publisher{}
	settings := &fake.Settings{Value: schedule.Settings{Agents: []string{"fake"}, ConfiguredAgents: []string{"fake"}, AllowedChats: []int64{1001}}}
	clock := func() time.Time { return now }
	var source scheduling.SettingsSource = settings
	controller := schedulectrl.NewController(
		query.NewListSchedules(repository), query.NewGetSchedule(repository), query.NewPreviewRule(clock),
		command.NewCreateSchedule(repository, source, publisher, clock), command.NewReplaceSchedule(repository, source, publisher, clock),
		command.NewDeleteSchedule(repository, publisher), command.NewPauseSchedule(repository, publisher, clock), command.NewResumeSchedule(repository, publisher, clock),
	)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/schedules", handler.QueryHandler(controller.List))
	app.Post("/api/schedules", handler.BodyHandler(controller.Create, handler.WithUnmarshalMessage("排程資料格式錯誤")))
	app.Post("/api/schedules/preview", handler.BodyHandler(controller.Preview, handler.WithUnmarshalMessage("請提供 cron 與 is_recurring")))
	app.Get("/api/schedules/:id", handler.ResponseHandler(controller.Get))
	app.Put("/api/schedules/:id", handler.BodyHandler(controller.Update, handler.WithUnmarshalMessage("請求無法解析")))
	app.Delete("/api/schedules/:id", handler.ResponseHandler(controller.Delete))
	app.Post("/api/schedules/:id/pause", handler.ResponseHandler(controller.Pause))
	app.Post("/api/schedules/:id/resume", handler.ResponseHandler(controller.Resume))
	return &harness{app: app, repository: repository, publisher: publisher, settings: settings}
}

func (h *harness) send(t *testing.T, method, path, body string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := h.app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content)
}

const staticBody = `{"title":"喝水","kind":"static","prompt":"記得喝水","cron":"0 9 * * *","is_recurring":true,"sphere":"personal","chat_id":"1001"}`

func decode(t *testing.T, body string) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	return decoded
}

// Feature: 控制台排程 API
//
//	Scenario: 建立回 201 與完整排程（next_run 為 UTC 文字），取得單筆，列表含 template_id 為 null、不含 prompt（go-schedules: Schedule data and tool parity）
//	  Given 允許的聊天 1001
//	  When 建立 static 排程與帶多餘 project 欄位的 agent 排程，取得與列出
//	  Then 建立回 201、ok、schedule 含 id、prompt、chat_id 字串、next_run「2026-08-01 01:00:00」；取得回同一筆；列表每筆有 template_id:null 而沒有 prompt；單筆與列表都沒有任何專案欄位
//
// spectra-scenario: schedule-management / Schedules carry no project
func Test_Controller_CreateGetList(t *testing.T) {
	h := newHarness(t)

	createStatus, createBody := h.send(t, http.MethodPost, "/api/schedules", staticBody)
	agentStatus, _ := h.send(t, http.MethodPost, "/api/schedules", `{"title":"晨會","kind":"agent","prompt":"整理","cron":"30 9 * * *","is_recurring":true,"sphere":"work","chat_id":"1001","agent_type":"fake","project":"alpha"}`)
	getStatus, getBody := h.send(t, http.MethodGet, "/api/schedules/1", "")
	listStatus, listBody := h.send(t, http.MethodGet, "/api/schedules", "")

	created := decode(t, createBody)["schedule"].(map[string]any)
	if createStatus != http.StatusCreated || agentStatus != http.StatusCreated || created["id"] != float64(1) || created["prompt"] != "記得喝水" || created["chat_id"] != "1001" ||
		created["next_run"] != "2026-08-01 01:00:00" || created["status"] != "active" || created["message_thread_id"] != nil || created["paused_at"] != nil {
		t.Fatalf("create: %d %s", createStatus, createBody)
	}
	if getStatus != http.StatusOK || decode(t, getBody)["schedule"].(map[string]any)["title"] != "喝水" {
		t.Fatalf("get: %d %s", getStatus, getBody)
	}
	rows := decode(t, listBody)["schedules"].([]any)
	second := rows[1].(map[string]any)
	if listStatus != http.StatusOK || len(rows) != 2 || rows[0].(map[string]any)["template_id"] != nil || second["prompt"] != nil {
		t.Fatalf("list: %d %s", listStatus, listBody)
	}
	if strings.Contains(listBody, "project") || strings.Contains(getBody, "project") {
		t.Fatalf("a schedule carries a project: %s %s", listBody, getBody)
	}
	if _, has := rows[0].(map[string]any)["template_id"]; !has || len(h.publisher.Topics()) != 2 {
		t.Fatalf("template_id missing or published %v", h.publisher.Topics())
	}
}

// Feature: 控制台排程 API
//
//	Scenario: 建立被拒時回 400 與 Rust 版的文字（go-schedules: Shared schedule creation validation）
//	  Given 允許的聊天 1001、agent fake
//	  When 送 static 帶 agent、未知 agent、不在允許清單的 chat、過期的一次性、壞 JSON，與設定未完成、設定無效
//	  Then 回 400 與「錯誤：kind=static 時不能設定…」「錯誤：沒有 "nope" 這個 agent…」「chat_id 不在允許清單內」「錯誤：…已經過去了…」「排程資料格式錯誤：…」「尚未完成設定」「設定無效：…」；都沒有寫入
func Test_Controller_Create_Rejections_Table(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		settings error
		want     string
	}{
		{name: "static with an agent", body: strings.Replace(staticBody, `"chat_id":"1001"`, `"chat_id":"1001","agent_type":"fake"`, 1), want: "錯誤：kind=static 時不能設定 agent_type 或 agent_model。"},
		{name: "unknown agent", body: `{"title":"x","kind":"agent","prompt":"p","cron":"0 9 * * *","is_recurring":true,"sphere":"personal","chat_id":"1001","agent_type":"nope"}`, want: `錯誤：沒有 "nope" 這個 agent。可用的是：["fake"]`},
		{name: "outside the allowlist", body: strings.Replace(staticBody, `"1001"`, `"999999"`, 1), want: "chat_id 不在允許清單內"},
		{name: "expired one-time rule", body: `{"title":"x","kind":"static","prompt":"p","cron":"2026-07-01 09:00","is_recurring":false,"sphere":"personal","chat_id":"1001"}`, want: `錯誤："2026-07-01 09:00" 已經過去了，排這個時間永遠不會觸發。`},
		{name: "broken JSON", body: `{`, want: "排程資料格式錯誤："},
		{name: "setup incomplete", body: staticBody, settings: scheduling.ErrSetupIncomplete, want: "尚未完成設定"},
		{name: "invalid settings", body: staticBody, settings: &scheduling.InvalidSettingsError{Reason: "壞掉"}, want: "設定無效：壞掉"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			h := newHarness(t)
			h.settings.Err = testCase.settings

			status, body := h.send(t, http.MethodPost, "/api/schedules", testCase.body)

			stored, _ := h.repository.List(t.Context())
			message, _ := decode(t, body)["error"].(string)
			if status != http.StatusBadRequest || !strings.Contains(message, testCase.want) || decode(t, body)["ok"] != false || len(stored) != 0 {
				t.Fatalf("status %d body %s, stored %d", status, body, len(stored))
			}
		})
	}
}

// Feature: 控制台排程 API
//
//	Scenario: 規則預覽回下一次的 UTC 時刻；壞規則、過去的一次性與缺欄位回 400（go-schedules: Schedule rule preview）
//	  Given 時區 Asia/Taipei、現在 2026-08-01 00:00 UTC
//	  When 預覽每週一 09:00、壞 cron、過去的一次性與沒有 is_recurring 的請求
//	  Then 回 {ok:true,next_run:"2026-08-03 01:00:00"}；其餘 400 與對應文字
func Test_Controller_Preview(t *testing.T) {
	h := newHarness(t)

	okStatus, okBody := h.send(t, http.MethodPost, "/api/schedules/preview", `{"cron":"0 9 * * 1","is_recurring":true}`)
	badStatus, badBody := h.send(t, http.MethodPost, "/api/schedules/preview", `{"cron":"61 9 * * *","is_recurring":true}`)
	pastStatus, pastBody := h.send(t, http.MethodPost, "/api/schedules/preview", `{"cron":"2026-07-01 09:00","is_recurring":false}`)
	missingStatus, missingBody := h.send(t, http.MethodPost, "/api/schedules/preview", `{"cron":"0 9 * * *"}`)

	if okStatus != http.StatusOK || okBody != `{"ok":true,"next_run":"2026-08-03 01:00:00"}` {
		t.Fatalf("ok: %d %s", okStatus, okBody)
	}
	if badStatus != http.StatusBadRequest || !strings.Contains(badBody, `"error":"cron 規格看不懂：`) || strings.Contains(badBody, "錯誤：") {
		t.Fatalf("bad: %d %s", badStatus, badBody)
	}
	if pastStatus != http.StatusBadRequest || pastBody != `{"ok":false,"error":"\"2026-07-01 09:00\" 已經過去了，排這個時間永遠不會觸發。"}` {
		t.Fatalf("past: %d %s", pastStatus, pastBody)
	}
	if missingStatus != http.StatusBadRequest || !strings.Contains(missingBody, "請提供 cron 與 is_recurring") {
		t.Fatalf("missing: %d %s", missingStatus, missingBody)
	}
}

// Feature: 控制台排程 API
//
//	Scenario: 篩選、暫停、恢復、編輯與刪除的狀態碼與文字（go-schedules: Schedule pause and resume）
//	  Given 兩筆排程，其一失敗過
//	  When 暫停、再暫停、恢復、編輯、依 failed／paused 篩選、刪除與刪除不存在的、取不存在的、id 不是整數
//	  Then 暫停與恢復回 ok（恢復帶 next_run）；failed 篩選排除暫停的；編輯回 ok 並改到資料；刪除後取得是 404「排程不存在」；已結束的暫停回 400「排程已結束，無法暫停」；id 非整數回 400
func Test_Controller_Lifecycle(t *testing.T) {
	h := newHarness(t)
	h.send(t, http.MethodPost, "/api/schedules", staticBody)
	h.send(t, http.MethodPost, "/api/schedules", strings.Replace(staticBody, "喝水", "第二", 1))
	failed := "failed"
	row, _ := h.repository.Get(t.Context(), 1)
	row.LastResult = &failed
	h.repository.Put(*row)

	pauseStatus, pauseBody := h.send(t, http.MethodPost, "/api/schedules/1/pause", "")
	againStatus, _ := h.send(t, http.MethodPost, "/api/schedules/1/pause", "")
	_, pausedList := h.send(t, http.MethodGet, "/api/schedules?status=paused", "")
	_, failedList := h.send(t, http.MethodGet, "/api/schedules?status=failed", "")
	resumeStatus, resumeBody := h.send(t, http.MethodPost, "/api/schedules/1/resume", "")
	editStatus, editBody := h.send(t, http.MethodPut, "/api/schedules/2", `{"title":"改名","prompt":"新內容","sphere":"work","chat_id":"1001"}`)
	edited, _ := h.repository.Get(t.Context(), 2)
	deleteStatus, deleteBody := h.send(t, http.MethodDelete, "/api/schedules/2", "")
	goneStatus, goneBody := h.send(t, http.MethodGet, "/api/schedules/2", "")
	_, _ = h.send(t, http.MethodPost, "/api/schedules", staticBody)
	cancelled, _ := h.repository.Cancel(t.Context(), 3)
	doneStatus, doneBody := h.send(t, http.MethodPost, "/api/schedules/3/pause", "")
	doneResume, doneResumeBody := h.send(t, http.MethodPost, "/api/schedules/3/resume", "")
	badStatus, _ := h.send(t, http.MethodGet, "/api/schedules/abc", "")

	if pauseStatus != http.StatusOK || pauseBody != `{"ok":true}` || againStatus != http.StatusOK {
		t.Fatalf("pause: %d %s / %d", pauseStatus, pauseBody, againStatus)
	}
	if !strings.Contains(pausedList, `"title":"喝水"`) || strings.Contains(failedList, `"title":"喝水"`) {
		t.Fatalf("paused list %s, failed list %s", pausedList, failedList)
	}
	if resumeStatus != http.StatusOK || resumeBody != `{"ok":true,"next_run":"2026-08-01 01:00:00"}` {
		t.Fatalf("resume: %d %s", resumeStatus, resumeBody)
	}
	if editStatus != http.StatusOK || editBody != `{"ok":true}` || edited.Title != "改名" || edited.Prompt != "新內容" || edited.Sphere != "work" {
		t.Fatalf("edit: %d %s %+v", editStatus, editBody, edited)
	}
	if deleteStatus != http.StatusOK || deleteBody != `{"ok":true}` || goneStatus != http.StatusNotFound || goneBody != `{"ok":false,"error":"排程不存在"}` {
		t.Fatalf("delete: %d %s, get %d %s", deleteStatus, deleteBody, goneStatus, goneBody)
	}
	if !cancelled || doneStatus != http.StatusBadRequest || doneBody != `{"ok":false,"error":"排程已結束，無法暫停"}` || doneResume != http.StatusBadRequest || doneResumeBody != `{"ok":false,"error":"排程已結束，無法恢復"}` || badStatus != http.StatusBadRequest {
		t.Fatalf("done: %d %s / %d %s / bad id %d", doneStatus, doneBody, doneResume, doneResumeBody, badStatus)
	}
}

// Feature: 控制台排程 API
//
//	Scenario: 恢復過期的一次性排程回 400 與固定文字且保持暫停；暫停與編輯不存在的排程回 404（go-schedules: Schedule pause and resume）
//	  Given 一筆已暫停、時間已過的一次性排程
//	  When 恢復、暫停與編輯不存在的 id
//	  Then 恢復回 400「這個一次性排程的時間已過，請先修改時間」並仍是暫停；其餘 404「排程不存在」
func Test_Controller_ResumeExpired_AndMissing(t *testing.T) {
	h := newHarness(t)
	next, paused := time.Date(2026, 7, 1, 1, 0, 0, 0, time.UTC), time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	h.repository.Put(schedule.Schedule{ID: 5, Title: "過期", Kind: "static", Prompt: "p", Cron: "2026-07-01 09:00", Status: "active", NextRun: &next, PausedAt: &paused, ChatID: 1001, Sphere: "personal"})

	resumeStatus, resumeBody := h.send(t, http.MethodPost, "/api/schedules/5/resume", "")
	row, _ := h.repository.Get(t.Context(), 5)
	pauseStatus, pauseBody := h.send(t, http.MethodPost, "/api/schedules/99/pause", "")
	editStatus, _ := h.send(t, http.MethodPut, "/api/schedules/99", `{"title":"a","prompt":"b","sphere":"work","chat_id":"1001"}`)

	if resumeStatus != http.StatusBadRequest || resumeBody != `{"ok":false,"error":"這個一次性排程的時間已過，請先修改時間"}` || row.PausedAt == nil {
		t.Fatalf("resume: %d %s paused %v", resumeStatus, resumeBody, row.PausedAt)
	}
	if pauseStatus != http.StatusNotFound || pauseBody != `{"ok":false,"error":"排程不存在"}` || editStatus != http.StatusNotFound {
		t.Fatalf("missing: %d %s / %d", pauseStatus, pauseBody, editStatus)
	}
}

// Feature: 控制台排程 API
//
//	Scenario: 儲存層失敗時回固定訊息，內部錯誤文字不進回應（go-schedules: API errors do not expose internal error text）
//	  Given 儲存層每次呼叫都失敗並帶內部文字「disk is gone」
//	  When 列出、取得、建立、刪除
//	  Then 都回 500 與「列出排程失敗」「讀取排程失敗」「建立排程失敗」「刪除排程失敗」，回應不含「disk」
func Test_Controller_StoreFailure_ShowsFixedMessage(t *testing.T) {
	h := newHarness(t)
	h.repository.FailWith = errors.New("disk is gone")
	tests := []struct{ method, path, body, want string }{
		{http.MethodGet, "/api/schedules", "", "列出排程失敗"},
		{http.MethodGet, "/api/schedules/1", "", "讀取排程失敗"},
		{http.MethodPost, "/api/schedules", staticBody, "建立排程失敗"},
		{http.MethodDelete, "/api/schedules/1", "", "刪除排程失敗"},
	}
	for _, testCase := range tests {
		status, body := h.send(t, testCase.method, testCase.path, testCase.body)
		if status != http.StatusInternalServerError || body != `{"ok":false,"error":"`+testCase.want+`"}` {
			t.Errorf("%s %s: %d %s", testCase.method, testCase.path, status, body)
		}
	}
}
