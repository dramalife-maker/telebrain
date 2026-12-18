package studio_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"telebrain/application/studio/command"
	"telebrain/application/studio/query"
	"telebrain/cmd/rdbms/migrate"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	studioctrl "telebrain/controllers/studio"
	"telebrain/database/repository"
	domainagent "telebrain/domain/agent"
	"telebrain/domain/studio"

	"pkg/rdbms"
	"pkg/taipei"

	"github.com/gofiber/fiber/v3"
)

// operatorFake answers the writes the console asks the running studios for; err fails every one of them.
type operatorFake struct {
	err      error
	edits    []studio.Edit
	drafts   []studio.Draft
	assigned []string
	stopped  []int64
	stopOK   bool
}

func (fake *operatorFake) CreateStudio(_ context.Context, draft studio.Draft) (studio.Studio, error) {
	fake.drafts = append(fake.drafts, draft)
	if fake.err != nil {
		return studio.Studio{}, fake.err
	}
	return studio.Studio{ID: 7, Name: draft.Name, Purpose: draft.Purpose, ProviderID: &draft.ProviderID, ProjectIDs: draft.ProjectIDs, WindowModel: draft.WindowModel, WindowEffort: draft.WindowEffort, Status: studio.StatusActive, CreatedAt: time.Date(2026, 12, 18, 9, 0, 0, 0, taipei.Location)}, nil
}

func (fake *operatorFake) UpdateStudio(_ context.Context, id int64, edit studio.Edit) (studio.Studio, error) {
	fake.edits = append(fake.edits, edit)
	if fake.err != nil {
		return studio.Studio{}, fake.err
	}
	provider := edit.ProviderID
	return studio.Studio{ID: id, Name: "整理", Purpose: edit.Purpose, ProviderID: &provider, ProjectIDs: edit.ProjectIDs, WindowModel: edit.WindowModel, WindowEffort: edit.WindowEffort, Status: studio.StatusActive, CreatedAt: time.Date(2026, 12, 18, 9, 0, 0, 0, taipei.Location)}, nil
}

func (fake *operatorFake) Assign(_ context.Context, studioID int64, taskText string) (studio.Session, error) {
	fake.assigned = append(fake.assigned, fmt.Sprintf("%d:%s", studioID, taskText))
	if fake.err != nil {
		return studio.Session{}, fake.err
	}
	return studio.Session{ID: 42, StudioID: studioID}, nil
}

func (fake *operatorFake) Stop(_ context.Context, sessionID int64) (bool, error) {
	fake.stopped = append(fake.stopped, sessionID)
	return fake.stopOK, fake.err
}

type fixture struct {
	t        *testing.T
	repo     *repository.StudioRepository
	operator *operatorFake
	app      *fiber.App
	now      time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "studio.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewStudioRepository(db)
	operator := &operatorFake{stopOK: true}
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, taipei.Location)
	controller := studioctrl.NewController(query.NewListStudios(repo), query.NewGetStudio(repo), command.NewManageStudios(operator, repo).WithClock(func() time.Time { return now }))
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	api := app.Group("/api")
	api.Get("/studios", handler.ResponseHandler(controller.List))
	api.Post("/studios", handler.BodyHandler(controller.Create))
	api.Patch("/studios/:id", handler.BodyHandler(controller.Update))
	api.Get("/studios/:id", handler.ResponseHandler(controller.Get))
	api.Post("/studios/:id/assign", handler.BodyHandler(controller.Assign))
	api.Post("/studios/:id/reports/:event/read", handler.ResponseHandler(controller.MarkRead))
	api.Post("/studio-sessions/:id/stop", handler.ResponseHandler(controller.Stop))
	return &fixture{t: t, repo: repo, operator: operator, app: app, now: now}
}

func (f *fixture) request(method, path, body string) (int, map[string]any) {
	f.t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := f.app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		f.t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	decoded := map[string]any{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		f.t.Fatalf("body %q: %v", raw, err)
	}
	return response.StatusCode, decoded
}

func (f *fixture) studio(name string) studio.Studio {
	f.t.Helper()
	created, err := f.repo.CreateStudio(context.Background(), studio.Draft{Name: name, Purpose: "整理", ProviderID: 5, WindowModel: "opus", WindowEffort: "high"}, f.now)
	if err != nil {
		f.t.Fatal(err)
	}
	return created
}

func (f *fixture) open(session studio.NewSession) studio.Session {
	f.t.Helper()
	opened, err := f.repo.OpenSession(context.Background(), session, studio.Limits{Sessions: 10, WorkersPerStudio: 10}, f.now.Add(-30*time.Minute))
	if err != nil {
		f.t.Fatal(err)
	}
	return opened
}

func (f *fixture) event(event studio.Event) studio.Event {
	f.t.Helper()
	if event.CreatedAt.IsZero() {
		event.CreatedAt = f.now.Add(-10 * time.Minute)
	}
	stored, err := f.repo.AppendEvent(context.Background(), event)
	if err != nil {
		f.t.Fatal(err)
	}
	return stored
}

func (f *fixture) report(studioID, sessionID int64, needsDecision bool) studio.Event {
	f.t.Helper()
	report := studio.Report{Conclusion: "整理完了", Summary: "整理了 12 筆待辦", NeedsDecision: needsDecision, Evidence: []string{"T-1"}}
	text := report.JSON()
	return f.event(studio.Event{StudioID: studioID, SessionID: sessionID, Kind: studio.EventReport, Summary: report.Conclusion, ReportJSON: &text, NeedsDecision: needsDecision, Notify: true})
}

func objects(value any) []map[string]any {
	list, _ := value.([]any)
	result := make([]map[string]any, 0, len(list))
	for _, item := range list {
		result = append(result, item.(map[string]any))
	}
	return result
}

// Feature: 工作室 API
//
//	Scenario: 清單依狀態與徽章：沒任務的閒置、窗口在跑的工作中、有 worker 卡住的卡住；需要決定的未讀回報算進徽章，已讀後熄滅
//	  Given 三個工作室：W-1 沒有任務、W-2 窗口在跑、W-3 的 worker 卡住且有一則需要決定的回報
//	  When 讀 /api/studios，再打開 W-3 的那則回報後再讀
//	  Then 狀態依序 idle、working、stuck；W-3 的 needs_decision 由 1 變 0；每個工作室的 running_sessions 是自己的執行中數
//
// spectra-scenario: studios / Decision badge
// spectra-scenario: studios / Status follows events
func Test_Controller_List_ShowsStateAndBadge(t *testing.T) {
	f := newFixture(t)
	f.studio("閒置")
	busy := f.studio("忙碌")
	f.open(studio.NewSession{StudioID: busy.ID, Role: studio.RoleWindow, TaskText: "整理"})
	stuck := f.studio("卡住")
	window := f.open(studio.NewSession{StudioID: stuck.ID, Role: studio.RoleWindow, TaskText: "整理"})
	parent := window.ID
	worker := f.open(studio.NewSession{StudioID: stuck.ID, Role: studio.RoleWorker, ParentID: &parent, TaskText: "掃描"})
	if _, err := f.repo.SetStatus(context.Background(), worker.ID, studio.SessionBlocked, f.now); err != nil {
		t.Fatal(err)
	}
	report := f.report(stuck.ID, window.ID, true)

	status, before := f.request(http.MethodGet, "/api/studios", "")
	readStatus, _ := f.request(http.MethodPost, fmt.Sprintf("/api/studios/%d/reports/%d/read", stuck.ID, report.ID), "")
	_, after := f.request(http.MethodGet, "/api/studios", "")

	studios := objects(before["studios"])
	if status != http.StatusOK || len(studios) != 3 || readStatus != http.StatusOK {
		t.Fatalf("status %d, read %d, body %v", status, readStatus, before)
	}
	wantStates, wantRunning := []string{"idle", "working", "stuck"}, []float64{0, 1, 2}
	for index, row := range studios {
		if row["state"] != wantStates[index] || row["running_sessions"] != wantRunning[index] {
			t.Errorf("studio %d: %v", index, row)
		}
	}
	if studios[2]["needs_decision"] != float64(1) || objects(after["studios"])[2]["needs_decision"] != float64(0) {
		t.Errorf("badge before %v, after %v", studios[2]["needs_decision"], objects(after["studios"])[2]["needs_decision"])
	}
}

// Feature: 工作室 API
//
//	Scenario: 詳情給最新一次指派的窗口與 worker（窗口在前）、每個 session 的最後一筆事件，與回報歷史（新的在前、含欄位與已讀時間）
//	  Given 一個工作室跑過兩次指派：舊窗口有回報、新窗口有一個 worker 與事件
//	  When 讀 /api/studios/{id}
//	  Then sessions 只有新窗口與它的 worker，窗口在前；每個 session 帶最後一筆事件；reports 兩則，新的在前，已讀的有 read_at
//
// spectra-scenario: studios / Status follows events
func Test_Controller_Get_ShowsTheLatestAssignmentAndReports(t *testing.T) {
	f := newFixture(t)
	row := f.studio("整理")
	oldWindow := f.open(studio.NewSession{StudioID: row.ID, Role: studio.RoleWindow, TaskText: "舊任務"})
	oldReport := f.report(row.ID, oldWindow.ID, false)
	oldParent := oldWindow.ID
	f.open(studio.NewSession{StudioID: row.ID, Role: studio.RoleWorker, ParentID: &oldParent, TaskText: "舊的 worker"})
	if _, err := f.repo.SetStatus(context.Background(), oldWindow.ID, studio.SessionDone, f.now.Add(-20*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.repo.MarkRead(context.Background(), oldReport.ID, f.now); err != nil {
		t.Fatal(err)
	}
	window := f.open(studio.NewSession{StudioID: row.ID, Role: studio.RoleWindow, TaskText: "整理 TODO\n第二行", Model: "opus", Effort: "high"})
	parent := window.ID
	worker := f.open(studio.NewSession{StudioID: row.ID, Role: studio.RoleWorker, ParentID: &parent, TaskText: "掃描專案"})
	f.event(studio.Event{StudioID: row.ID, SessionID: worker.ID, Kind: studio.EventProgress, Summary: "掃描到一半"})
	f.report(row.ID, window.ID, true)

	status, body := f.request(http.MethodGet, fmt.Sprintf("/api/studios/%d", row.ID), "")

	sessions, reports := objects(body["sessions"]), objects(body["reports"])
	if status != http.StatusOK || len(sessions) != 2 || len(reports) != 2 {
		t.Fatalf("status %d, body %v", status, body)
	}
	if sessions[0]["role"] != "window" || sessions[0]["task"] != "整理 TODO" || sessions[1]["role"] != "worker" || sessions[1]["parent_id"] != float64(window.ID) {
		t.Errorf("sessions %v", sessions)
	}
	last, _ := sessions[1]["last_event"].(map[string]any)
	if last["kind"] != "progress" || last["summary"] != "掃描到一半" {
		t.Errorf("worker last event %v", sessions[1]["last_event"])
	}
	if reports[0]["needs_decision"] != true || reports[0]["read_at"] != nil || reports[1]["read_at"] == nil {
		t.Errorf("reports %v", reports)
	}
	inner, _ := reports[0]["report"].(map[string]any)
	if inner["summary"] != "整理了 12 筆待辦" || fmt.Sprint(inner["evidence"]) != "[T-1]" {
		t.Errorf("report body %v", reports[0]["report"])
	}
	if started, _ := sessions[0]["started_at"].(string); !strings.HasSuffix(started, "+08:00") {
		t.Errorf("started_at %q is not Taiwan time", started)
	}
}

// Feature: 工作室 API
//
//	Scenario: 讀不存在的工作室與壞 id；回報要屬於這個工作室才能標已讀
//	  Given 兩個工作室，W-2 有一則回報
//	  When 讀 /api/studios/99、/api/studios/abc，用 W-1 的路徑標 W-2 的回報已讀
//	  Then 404、400、404；W-2 的回報仍未讀
func Test_Controller_Get_RefusesWhatIsNotThere(t *testing.T) {
	f := newFixture(t)
	f.studio("一")
	second := f.studio("二")
	window := f.open(studio.NewSession{StudioID: second.ID, Role: studio.RoleWindow, TaskText: "整理"})
	report := f.report(second.ID, window.ID, true)

	missing, _ := f.request(http.MethodGet, "/api/studios/99", "")
	bad, _ := f.request(http.MethodGet, "/api/studios/abc", "")
	foreign, _ := f.request(http.MethodPost, fmt.Sprintf("/api/studios/1/reports/%d/read", report.ID), "")

	if missing != http.StatusNotFound || bad != http.StatusBadRequest || foreign != http.StatusNotFound {
		t.Fatalf("missing %d, bad %d, foreign %d", missing, bad, foreign)
	}
	if unread, _ := f.repo.UnreadDecisions(context.Background(), second.ID); unread != 1 {
		t.Errorf("the report was marked read through another studio: %d unread", unread)
	}
}

// Feature: 工作室 API
//
//	Scenario: 寫入把拒絕原因翻成擁有者看得懂的狀態與文字：同名、已有任務在跑、session 上限、worker 上限回 409 並寫明哪一條；欄位不合格回 400；沒就緒回 503
//	  Given 工作室服務依序回各種錯誤
//	  When 新增、指派、停止
//	  Then 狀態與訊息如表；上限訊息帶出上限數字
//
// spectra-scenario: studios / Second assignment while a window runs
// spectra-scenario: studios / Fourth session is refused
// spectra-scenario: studios / Duplicate name is refused
func Test_Controller_Writes_ExplainRefusals(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		path    string
		body    string
		status  int
		message string
	}{
		{"duplicate name", studio.ErrNameTaken, "/api/studios", `{"name":"整理"}`, http.StatusConflict, "已經有同名的工作室"},
		{"window running", studio.ErrWindowRunning, "/api/studios/1/assign", `{"task":"整理"}`, http.StatusConflict, "已有任務在跑"},
		{"session limit", studio.ErrSessionLimit, "/api/studios/1/assign", `{"task":"整理"}`, http.StatusConflict, "全部工作室同時最多 3 個"},
		{"worker limit", studio.ErrWorkerLimit, "/api/studios/1/assign", `{"task":"整理"}`, http.StatusConflict, "每個工作室同時最多 2 個"},
		{"bad task", studio.ErrTask, "/api/studios/1/assign", `{"task":""}`, http.StatusBadRequest, "任務必須是 1 到 2000 字"},
		{"bad name", studio.ErrName, "/api/studios", `{"name":""}`, http.StatusBadRequest, "工作室名稱必須是 1 到 40 字"},
		{"provider refused", &studio.ProviderRefused{Cause: fmt.Errorf("%w：AI Provider「Codex」的類型是 codex，這裡只能用 claude-code，請重新選擇", domainagent.ErrProviderUnusable)}, "/api/studios", `{"name":"整理","provider_id":8}`, http.StatusBadRequest, "「Codex」"},
		{"no provider", studio.ErrProviderRequired, "/api/studios", `{"name":"整理"}`, http.StatusBadRequest, "請選擇 AI Provider"},
		{"unknown project", studio.ErrProjectNotFound, "/api/studios/1", `{"project_ids":[9]}`, http.StatusBadRequest, "專案不存在"},
		{"provider gone at assignment", fmt.Errorf("%w：AI Provider #99 不存在，請重新選擇", domainagent.ErrProviderUnusable), "/api/studios/1/assign", `{"task":"整理"}`, http.StatusConflict, "#99"},
		{"model refused", &studio.ModelRefused{Cause: errors.New(`模型 "x" 不在已啟用的 claude-code 模型裡`)}, "/api/studios", `{"name":"整理","window_model":"x"}`, http.StatusBadRequest, "不在已啟用的 claude-code 模型裡"},
		{"unknown studio", studio.ErrNotFound, "/api/studios/9/assign", `{"task":"整理"}`, http.StatusNotFound, "找不到"},
		{"not running", studio.ErrNotRunning, "/api/studios/1/assign", `{"task":"整理"}`, http.StatusServiceUnavailable, "工作室尚未就緒"},
		{"stop unknown", studio.ErrNotFound, "/api/studio-sessions/9/stop", ``, http.StatusNotFound, "找不到"},
		{"stop not running", studio.ErrNotRunning, "/api/studio-sessions/1/stop", ``, http.StatusServiceUnavailable, "工作室尚未就緒"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture(t)
			f.operator.err = testCase.err

			method := http.MethodPost
			if strings.HasPrefix(testCase.path, "/api/studios/") && strings.Count(testCase.path, "/") == 3 {
				method = http.MethodPatch
				f.studio("存在的")
			}
			status, body := f.request(method, testCase.path, testCase.body)

			message, _ := body["error"].(string)
			if status != testCase.status || !strings.Contains(message, testCase.message) || body["ok"] != false {
				t.Fatalf("status %d, body %v", status, body)
			}
		})
	}
}

// Feature: 工作室 API
//
//	Scenario: 新增、指派與停止把輸入交給工作室服務並回結果；停掉已結束的 session 回 stopped=false；壞 id 回 400
//	  Given 工作室服務正常
//	  When 新增「整理」、指派 W-1、停止 session 5 與已結束的 session 6、停止 abc
//	  Then 新增回工作室、指派回窗口 session id 42、停止回 stopped；壞 id 400；服務收到的是原樣的名稱與任務
//
// spectra-scenario: studios / Assignment starts a window
func Test_Controller_Writes_PassTheInputToTheStudios(t *testing.T) {
	f := newFixture(t)

	createStatus, created := f.request(http.MethodPost, "/api/studios", `{"name":"整理","purpose":"整理 TODO","provider_id":5,"project_ids":[2,1],"window_model":"opus","window_effort":"high"}`)
	assignStatus, assigned := f.request(http.MethodPost, "/api/studios/3/assign", `{"task":"整理專案 TODO"}`)
	stopStatus, stopped := f.request(http.MethodPost, "/api/studio-sessions/5/stop", "")
	f.operator.stopOK = false
	_, again := f.request(http.MethodPost, "/api/studio-sessions/6/stop", "")
	badStatus, _ := f.request(http.MethodPost, "/api/studio-sessions/abc/stop", "")
	brokenStatus, _ := f.request(http.MethodPost, "/api/studios", "{")

	row, _ := created["studio"].(map[string]any)
	if createStatus != http.StatusOK || row["id"] != float64(7) || row["name"] != "整理" || row["state"] != "idle" || row["window_model"] != "opus" || row["provider_id"] != float64(5) || fmt.Sprint(row["project_ids"]) != "[2 1]" {
		t.Errorf("create %d %v", createStatus, created)
	}
	if assignStatus != http.StatusOK || assigned["session_id"] != float64(42) || fmt.Sprint(f.operator.assigned) != "[3:整理專案 TODO]" {
		t.Errorf("assign %d %v %v", assignStatus, assigned, f.operator.assigned)
	}
	if stopStatus != http.StatusOK || stopped["stopped"] != true || again["stopped"] != false || fmt.Sprint(f.operator.stopped) != "[5 6]" {
		t.Errorf("stop %d %v / %v, calls %v", stopStatus, stopped, again, f.operator.stopped)
	}
	if badStatus != http.StatusBadRequest || brokenStatus != http.StatusBadRequest {
		t.Errorf("bad id %d, broken body %d", badStatus, brokenStatus)
	}
	if len(f.operator.drafts) != 1 || !reflect.DeepEqual(f.operator.drafts[0], studio.Draft{Name: "整理", Purpose: "整理 TODO", ProviderID: 5, ProjectIDs: []int64{2, 1}, WindowModel: "opus", WindowEffort: "high"}) {
		t.Errorf("drafts %+v", f.operator.drafts)
	}
}

// Feature: 工作室 API
//
//	Scenario: PATCH 只改帶了的欄位，沒帶的照原樣交給服務；名稱不在可改的欄位裡；詳情與清單帶出 Provider 與專案
//	  Given 工作室 W-1：Provider 5、用途「整理」、模型 opus、強度 high
//	  When PATCH 只帶 purpose；再 PATCH 帶 provider_id 7 與 project_ids [1,2]；再 PATCH 帶 name
//	  Then 第一次交給服務的是新用途與原本的 Provider、模型、強度；第二次是新 Provider 與專案、用途照舊；name 被忽略；讀回詳情帶 provider_id 與 project_ids
//
// spectra-scenario: studios / Adding a writable project allows commands
func Test_Controller_Update_KeepsWhatIsLeftOut(t *testing.T) {
	f := newFixture(t)
	row := f.studio("整理")

	first, firstBody := f.request(http.MethodPatch, fmt.Sprintf("/api/studios/%d", row.ID), `{"purpose":"新用途"}`)
	second, _ := f.request(http.MethodPatch, fmt.Sprintf("/api/studios/%d", row.ID), `{"provider_id":7,"project_ids":[1,2]}`)
	third, _ := f.request(http.MethodPatch, fmt.Sprintf("/api/studios/%d", row.ID), `{"name":"改名"}`)
	missing, _ := f.request(http.MethodPatch, "/api/studios/99", `{"purpose":"x"}`)
	_, detail := f.request(http.MethodGet, fmt.Sprintf("/api/studios/%d", row.ID), "")

	if first != http.StatusOK || second != http.StatusOK || third != http.StatusOK || missing != http.StatusNotFound || len(f.operator.edits) != 3 {
		t.Fatalf("statuses %d %d %d %d, edits %+v", first, second, third, missing, f.operator.edits)
	}
	want := []studio.Edit{
		{Purpose: "新用途", ProviderID: 5, WindowModel: "opus", WindowEffort: "high", ProjectIDs: []int64{}},
		{Purpose: "整理", ProviderID: 7, WindowModel: "opus", WindowEffort: "high", ProjectIDs: []int64{1, 2}},
		{Purpose: "整理", ProviderID: 5, WindowModel: "opus", WindowEffort: "high", ProjectIDs: []int64{}},
	}
	for index := range want {
		if !reflect.DeepEqual(f.operator.edits[index], want[index]) {
			t.Errorf("edit %d = %+v, want %+v", index, f.operator.edits[index], want[index])
		}
	}
	shown, _ := detail["studio"].(map[string]any)
	if shown["provider_id"] != float64(5) || fmt.Sprint(shown["project_ids"]) != "[]" || shown["name"] != "整理" {
		t.Errorf("detail studio %v", shown)
	}
	if updated, _ := firstBody["studio"].(map[string]any); updated["purpose"] != "新用途" {
		t.Errorf("patch answer %v", firstBody)
	}
}
