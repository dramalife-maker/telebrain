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
	"slices"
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

// operatorFake answers the writes the console asks the running studios for and records them; err fails every one.
type operatorFake struct {
	err    error
	calls  []string
	edits  []studio.Edit
	drafts []studio.Draft
	stopOK bool
}

func (fake *operatorFake) record(format string, arguments ...any) error {
	fake.calls = append(fake.calls, fmt.Sprintf(format, arguments...))
	return fake.err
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

func (fake *operatorFake) OwnerMessage(_ context.Context, studioID int64, body string) (studio.Message, error) {
	if err := fake.record("say %d %s", studioID, body); err != nil {
		return studio.Message{}, err
	}
	return studio.Message{ID: 31, StudioID: studioID, Role: studio.MessageOwner, Body: body, CreatedAt: time.Date(2026, 12, 18, 9, 0, 0, 0, taipei.Location)}, nil
}

func (fake *operatorFake) RestartPM(_ context.Context, studioID int64) (bool, error) {
	return fake.stopOK, fake.record("restart %d", studioID)
}

func (fake *operatorFake) SetPaused(_ context.Context, studioID int64, paused bool) (studio.Studio, error) {
	status := studio.StatusActive
	if paused {
		status = studio.StatusPaused
	}
	return studio.Studio{ID: studioID, Name: "存在的", Status: status}, fake.record("paused %d %v", studioID, paused)
}

func (fake *operatorFake) task(id int64) studio.Task {
	return studio.Task{ID: id, StudioID: 1, Title: "整理 TODO", TaskText: "整理 TODO", Status: studio.TaskRunning, CreatedAt: time.Date(2026, 12, 18, 9, 0, 0, 0, taipei.Location)}
}

func (fake *operatorFake) Answer(_ context.Context, taskID int64, choice int) (studio.Task, error) {
	if err := fake.record("answer %d %d", taskID, choice); err != nil {
		return studio.Task{}, err
	}
	task := fake.task(taskID)
	task.Answer = &choice
	return task, nil
}

func (fake *operatorFake) OwnerToTask(_ context.Context, taskID int64, text string) (studio.Task, error) {
	if err := fake.record("tell %d %s", taskID, text); err != nil {
		return studio.Task{}, err
	}
	return fake.task(taskID), nil
}

func (fake *operatorFake) AnswerDecision(_ context.Context, id int64, answer studio.DecisionAnswer) (studio.Task, error) {
	said := "in words " + answer.Text
	if answer.Option != nil {
		said = fmt.Sprintf("option %d", *answer.Option)
	}
	return studio.Task{}, fake.record("decide %d %s", id, said)
}

func (fake *operatorFake) RenameTask(_ context.Context, taskID int64, title string) (studio.Task, error) {
	if err := fake.record("rename %d %s", taskID, title); err != nil {
		return studio.Task{}, err
	}
	task := fake.task(taskID)
	task.Title = title
	return task, nil
}

func (fake *operatorFake) StopTask(_ context.Context, taskID int64) (bool, error) {
	return fake.stopOK, fake.record("stop %d", taskID)
}

func (fake *operatorFake) ResumeTask(_ context.Context, taskID int64) (studio.Task, error) {
	return studio.Task{ID: taskID, Title: "掃描", Status: studio.TaskRunning}, fake.record("resume %d", taskID)
}

func (fake *operatorFake) CompleteTask(_ context.Context, taskID int64) (studio.Task, error) {
	if err := fake.record("complete %d", taskID); err != nil {
		return studio.Task{}, err
	}
	task := fake.task(taskID)
	completed := time.Date(2026, 12, 23, 9, 0, 0, 0, taipei.Location)
	task.Status, task.EndedAt, task.CompletedAt = studio.TaskDone, &completed, &completed
	return task, nil
}

func (fake *operatorFake) DeleteTask(_ context.Context, taskID int64) error {
	return fake.record("delete %d", taskID)
}

type fixture struct {
	t        *testing.T
	ctx      context.Context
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
	controller := studioctrl.NewController(query.NewListStudios(repo), query.NewGetStudio(repo), query.NewListMessages(repo), query.NewListTasks(repo),
		query.NewGetTask(repo), query.NewTaskLog(repo), command.NewManageStudios(operator, repo), query.NewDecisions(repo))
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	api := app.Group("/api")
	api.Get("/studios", handler.ResponseHandler(controller.List))
	api.Post("/studios", handler.BodyHandler(controller.Create))
	api.Patch("/studios/:id", handler.BodyHandler(controller.Update))
	api.Get("/studios/:id", handler.ResponseHandler(controller.Get))
	api.Get("/studios/:id/messages", handler.ResponseHandler(controller.Messages))
	api.Post("/studios/:id/messages", handler.BodyHandler(controller.Say))
	api.Post("/studios/:id/restart-pm", handler.ResponseHandler(controller.RestartPM))
	api.Post("/studios/:id/pause", handler.ResponseHandler(controller.Pause))
	api.Post("/studios/:id/resume", handler.ResponseHandler(controller.Resume))
	api.Get("/studios/:id/tasks", handler.ResponseHandler(controller.Tasks))
	api.Get("/studio-tasks/:id", handler.ResponseHandler(controller.Task))
	api.Patch("/studio-tasks/:id", handler.BodyHandler(controller.Rename))
	api.Delete("/studio-tasks/:id", handler.ResponseHandler(controller.Delete))
	api.Post("/studio-tasks/:id/answer", handler.BodyHandler(controller.Answer))
	api.Post("/studio-tasks/:id/messages", handler.BodyHandler(controller.Tell))
	api.Post("/studio-tasks/:id/stop", handler.ResponseHandler(controller.Stop))
	api.Post("/studio-tasks/:id/resume", handler.ResponseHandler(controller.ResumeTask))
	api.Post("/studio-tasks/:id/read", handler.ResponseHandler(controller.MarkRead))
	api.Post("/studio-tasks/:id/complete", handler.ResponseHandler(controller.Complete))
	api.Post("/studios/:id/read", handler.ResponseHandler(controller.MarkAllRead))
	api.Get("/studio-decisions", handler.ResponseHandler(controller.Decisions))
	api.Get("/studio-decisions/:id", handler.ResponseHandler(controller.Decision))
	api.Post("/studio-decisions/:id/answer", handler.BodyHandler(controller.AnswerDecision))
	api.Get("/studio-tasks/:id/log", handler.ResponseHandler(controller.Log))
	return &fixture{t: t, ctx: ctx, repo: repo, operator: operator, app: app, now: time.Date(2026, 12, 18, 10, 0, 0, 0, taipei.Location)}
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
	created, err := f.repo.CreateStudio(f.ctx, studio.Draft{Name: name, Purpose: "整理", ProviderID: 5, WindowModel: "opus", WindowEffort: "high"}, f.now)
	if err != nil {
		f.t.Fatal(err)
	}
	return created
}

func (f *fixture) pm(studioID int64) studio.Session {
	f.t.Helper()
	opened, err := f.repo.OpenSession(f.ctx, studio.NewSession{StudioID: studioID, Role: studio.RolePM, TaskText: "整理 TODO", Model: "opus", Effort: "high"}, f.now.Add(-30*time.Minute))
	if err != nil {
		f.t.Fatal(err)
	}
	return opened
}

// started stores a task under the PM and starts it.
func (f *fixture) started(studioID, pmID int64, text string) studio.Started {
	f.t.Helper()
	if _, err := f.repo.CreateTask(f.ctx, studio.NewTask{StudioID: studioID, TaskText: text}, pmID, f.now.Add(-20*time.Minute)); err != nil {
		f.t.Fatal(err)
	}
	started, ok, err := f.repo.StartNext(f.ctx, studioID, studio.DefaultLimits, f.now.Add(-20*time.Minute))
	if err != nil || !ok {
		f.t.Fatalf("start: %v %v", ok, err)
	}
	return started
}

func (f *fixture) ask(started studio.Started) studio.Task {
	f.t.Helper()
	asked, err := f.repo.Ask(f.ctx, started.Task.ID, started.Worker.ID, "要刪舊檔嗎？",
		[]studio.Option{{Label: "刪", Desc: "省空間"}, {Label: "留"}}, f.now.Add(-10*time.Minute))
	if err != nil {
		f.t.Fatal(err)
	}
	return asked
}

func (f *fixture) message(message studio.Message) studio.Message {
	f.t.Helper()
	if message.CreatedAt.IsZero() {
		message.CreatedAt = f.now
	}
	stored, err := f.repo.AppendMessage(f.ctx, message)
	if err != nil {
		f.t.Fatal(err)
	}
	return stored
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
//	Scenario: 清單帶出狀態、PM 狀態、worker 在跑的任務數與需要你的任務數；沒 PM 的 pm_status 是空字串；PM 模型與強度用 pm_ 開頭的欄位
//	  Given W-1 沒有 session；W-2 有閒置的 PM 與一件等擁有者回答、worker 回合已結束的任務；W-3 的 worker 回報 blocked、回合未結束；W-4 只開著 PM；W-5 的 worker 在跑；W-6 暫停
//	  When 讀 /api/studios
//	  Then 狀態依序 idle、idle、working、idle、working、paused；W-3 與 W-5 的 running_tasks 是 1；W-2 的 needs_you 是 1、pm_status 是 idle
//
// spectra-scenario: studios / Status follows events
// spectra-scenario: studios / Open PM alone is idle
// spectra-scenario: studios / Running worker pulses
// spectra-scenario: studios / Paused studio is yellow
func Test_Controller_List_ShowsStateAndNeedsYou(t *testing.T) {
	f := newFixture(t)
	f.studio("閒置")
	busy := f.studio("忙碌")
	busyPM := f.pm(busy.ID)
	if _, err := f.repo.SetStatus(f.ctx, busyPM.ID, studio.SessionIdle, f.now); err != nil {
		t.Fatal(err)
	}
	asking := f.started(busy.ID, busyPM.ID, "整理 TODO")
	f.ask(asking)
	if _, err := f.repo.SetStatus(f.ctx, asking.Worker.ID, studio.SessionIdle, f.now); err != nil {
		t.Fatal(err)
	}
	blocked := f.studio("回報 blocked")
	blockedStarted := f.started(blocked.ID, f.pm(blocked.ID).ID, "掃描")
	if _, err := f.repo.SetStatus(f.ctx, blockedStarted.Worker.ID, studio.SessionBlocked, f.now); err != nil {
		t.Fatal(err)
	}
	f.pm(f.studio("只開 PM").ID)
	working := f.studio("工作中")
	f.started(working.ID, f.pm(working.ID).ID, "盤點")
	paused := f.studio("暫停")
	f.pm(paused.ID)
	if _, err := f.repo.SetStudioStatus(f.ctx, paused.ID, studio.StatusPaused, f.now); err != nil {
		t.Fatal(err)
	}

	status, body := f.request(http.MethodGet, "/api/studios", "")

	studios := objects(body["studios"])
	if status != http.StatusOK || len(studios) != 6 {
		t.Fatalf("status %d, body %v", status, body)
	}
	wantStates := []string{"idle", "idle", "working", "idle", "working", "paused"}
	wantRunning, wantNeedsYou := []float64{0, 0, 1, 0, 1, 0}, []float64{0, 1, 0, 0, 0, 0}
	for index, row := range studios {
		if row["state"] != wantStates[index] || row["running_tasks"] != wantRunning[index] || row["needs_you"] != wantNeedsYou[index] {
			t.Errorf("studio %d: %v", index, row)
		}
	}
	if studios[0]["pm_status"] != "" || studios[1]["pm_status"] != "idle" || studios[0]["pm_model"] != "opus" || studios[0]["pm_effort"] != "high" {
		t.Errorf("pm fields %v / %v", studios[0], studios[1])
	}
	for _, old := range []string{"window_model", "window_effort", "needs_decision"} {
		if _, there := studios[0][old]; there {
			t.Errorf("the list still has %s", old)
		}
	}
}

// Feature: 工作室 API
//
//	Scenario: 詳情是工作室本身；不存在 404、壞 id 400
//	  Given W-1 有一件等擁有者回答的任務
//	  When 讀 /api/studios/1、/api/studios/99、/api/studios/abc
//	  Then 200 且 needs_you 是 1；404；400
func Test_Controller_Get_ShowsTheStudio(t *testing.T) {
	f := newFixture(t)
	row := f.studio("整理")
	f.ask(f.started(row.ID, f.pm(row.ID).ID, "整理 TODO"))

	status, body := f.request(http.MethodGet, fmt.Sprintf("/api/studios/%d", row.ID), "")
	missing, _ := f.request(http.MethodGet, "/api/studios/99", "")
	bad, _ := f.request(http.MethodGet, "/api/studios/abc", "")

	shown, _ := body["studio"].(map[string]any)
	if status != http.StatusOK || shown["name"] != "整理" || shown["needs_you"] != float64(1) || missing != http.StatusNotFound || bad != http.StatusBadRequest {
		t.Fatalf("status %d %v, missing %d, bad %d", status, body, missing, bad)
	}
	if created, _ := shown["created_at"].(string); !strings.HasSuffix(created, "+08:00") {
		t.Errorf("created_at %q is not Taiwan time", created)
	}
}

// Feature: 工作室對話
//
//	Scenario: 對話依序回最新 50 則，?before= 往前翻；PM 訊息帶任務卡（標題、狀態、一行摘要、問題與選項），刪掉的任務卡標 deleted
//	  Given W-1 有一件等回答的任務與一件已刪的任務；對話有 52 則，最後一則 PM 訊息帶這兩件任務
//	  When 讀對話、用第一則的 id 往前翻、用壞的 before
//	  Then 第一頁 50 則舊的在前，最後一則的卡片依序是等回答的任務與 deleted；往前翻拿到最早的 2 則；壞的 before 400；不存在的工作室 404
//
// spectra-scenario: studios / Owner and PM messages
// spectra-scenario: studios / Question shows as buttons under the PM message
// spectra-scenario: studios / Delete a running task
func Test_Controller_Messages_PagesAndCards(t *testing.T) {
	f := newFixture(t)
	row := f.studio("整理")
	pmSession := f.pm(row.ID)
	asked := f.ask(f.started(row.ID, pmSession.ID, "整理 TODO"))
	gone, err := f.repo.CreateTask(f.ctx, studio.NewTask{StudioID: row.ID, TaskText: "之後刪掉"}, pmSession.ID, f.now)
	if err != nil {
		t.Fatal(err)
	}
	for index := range 51 {
		f.message(studio.Message{StudioID: row.ID, Role: studio.MessageOwner, Body: fmt.Sprintf("第 %d 則", index+1)})
	}
	f.message(studio.Message{StudioID: row.ID, Role: studio.MessagePM, Body: "兩件任務", TaskIDs: []int64{asked.ID, gone.ID}})
	if err := f.repo.DeleteTask(f.ctx, gone.ID); err != nil {
		t.Fatal(err)
	}

	status, page := f.request(http.MethodGet, fmt.Sprintf("/api/studios/%d/messages", row.ID), "")
	messages := objects(page["messages"])
	if status != http.StatusOK || len(messages) != studio.MessagePage {
		t.Fatalf("status %d, %d messages", status, len(messages))
	}
	_, older := f.request(http.MethodGet, fmt.Sprintf("/api/studios/%d/messages?before=%v", row.ID, messages[0]["id"]), "")
	bad, _ := f.request(http.MethodGet, fmt.Sprintf("/api/studios/%d/messages?before=abc", row.ID), "")
	missing, _ := f.request(http.MethodGet, "/api/studios/99/messages", "")

	last := messages[len(messages)-1]
	cards := objects(last["cards"])
	if last["role"] != "pm" || last["body"] != "兩件任務" || len(cards) != 2 {
		t.Fatalf("last message %v", last)
	}
	options := objects(cards[0]["options"])
	if cards[0]["task_id"] != float64(asked.ID) || cards[0]["deleted"] != false || cards[0]["status"] != "needs_you" || cards[0]["title"] != "整理 TODO" ||
		cards[0]["question"] != "要刪舊檔嗎？" || cards[0]["summary"] == "" || len(options) != 2 || options[0]["label"] != "刪" || options[0]["desc"] != "省空間" {
		t.Errorf("card %v", cards[0])
	}
	if cards[1]["task_id"] != float64(gone.ID) || cards[1]["deleted"] != true {
		t.Errorf("deleted card %v", cards[1])
	}
	if messages[0]["body"] != "第 3 則" || fmt.Sprint(objects(messages[0]["cards"])) != "[]" {
		t.Errorf("first of the page %v", messages[0])
	}
	earliest := objects(older["messages"])
	if len(earliest) != 2 || earliest[0]["body"] != "第 1 則" || earliest[1]["body"] != "第 2 則" || bad != http.StatusBadRequest || missing != http.StatusNotFound {
		t.Errorf("older %v, bad %d, missing %d", older, bad, missing)
	}
}

// Feature: 工作室任務
//
//	Scenario: 任務清單帶最新一筆摘要；任務頁帶步驟、問題、更新、回報與 worker 是否在跑；回答以 1 起算；紀錄用 ?after= 往後讀
//	  Given W-1 的任務 A 列了步驟、問過也被回答、有兩行輸出、worker 已結束且有回報；任務 B 排隊中
//	  When 讀任務清單、A 的任務頁、A 的紀錄（全部與第一行之後）、不存在的任務
//	  Then 清單兩件、B 是 queued；A 的 steps、answer=2、events 依序、result 帶回報欄位、worker_running=false；紀錄兩行與一行；404
//
// spectra-scenario: studios / Worker lists steps
// spectra-scenario: studios / Report hands the task to the owner
// spectra-scenario: studios / Output appears while the worker runs
func Test_Controller_Tasks_DetailAndLog(t *testing.T) {
	f := newFixture(t)
	row := f.studio("整理")
	pmSession := f.pm(row.ID)
	started := f.started(row.ID, pmSession.ID, "整理 TODO\n第二行")
	if _, err := f.repo.CreateTask(f.ctx, studio.NewTask{StudioID: row.ID, TaskText: "整理 CHANGELOG"}, pmSession.ID, f.now); err != nil {
		t.Fatal(err)
	}
	taskID := started.Task.ID
	if _, err := f.repo.SetSteps(f.ctx, taskID, started.Worker.ID, []studio.Step{{Text: "讀檔", Mark: studio.StepDone}, {Text: "整理", Mark: studio.StepDoing}}, f.now.Add(-15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	f.ask(started)
	choice := 1
	if _, err := f.repo.Answer(f.ctx, studio.AnswerDraft{TaskID: taskID, Choice: &choice, Summary: "擁有者選了「留」"}, f.now.Add(-5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	var firstLog int64
	for index, body := range []string{"讀 TODO.md", "Read TODO.md"} {
		saved, err := f.repo.AppendLog(f.ctx, studio.LogEntry{SessionID: started.Worker.ID, Kind: []studio.LogKind{studio.LogText, studio.LogTool}[index], Body: body, CreatedAt: f.now})
		if err != nil {
			t.Fatal(err)
		}
		if index == 0 {
			firstLog = saved.ID
		}
	}
	if _, err := f.repo.EndSession(f.ctx, started.Worker.ID, studio.SessionDone, &studio.Event{StudioID: row.ID, SessionID: started.Worker.ID, TaskID: &taskID, Kind: studio.EventDone, Summary: "完成", CreatedAt: f.now}, f.now); err != nil {
		t.Fatal(err)
	}
	report := studio.Report{Conclusion: "整理完了", Summary: "整理了 12 筆待辦", Evidence: []string{"TODO.md"}}.JSON()
	if _, err := f.repo.ReportTask(f.ctx, taskID, studio.Event{StudioID: row.ID, SessionID: pmSession.ID, TaskID: &taskID, Kind: studio.EventReport, Summary: "整理完了", ReportJSON: &report, Notify: true, CreatedAt: f.now}, f.now); err != nil {
		t.Fatal(err)
	}

	listStatus, list := f.request(http.MethodGet, fmt.Sprintf("/api/studios/%d/tasks", row.ID), "")
	detailStatus, detail := f.request(http.MethodGet, fmt.Sprintf("/api/studio-tasks/%d", taskID), "")
	_, log := f.request(http.MethodGet, fmt.Sprintf("/api/studio-tasks/%d/log", taskID), "")
	firstStatus, first := f.request(http.MethodGet, fmt.Sprintf("/api/studio-tasks/%d/log?after=0", taskID), "")
	_, after := f.request(http.MethodGet, fmt.Sprintf("/api/studio-tasks/%d/log?after=%d", taskID, firstLog), "")
	negative, _ := f.request(http.MethodGet, fmt.Sprintf("/api/studio-tasks/%d/log?after=-1", taskID), "")
	missing, _ := f.request(http.MethodGet, "/api/studio-tasks/99", "")
	missingLog, _ := f.request(http.MethodGet, "/api/studio-tasks/99/log", "")

	tasks := objects(list["tasks"])
	if listStatus != http.StatusOK || len(tasks) != 2 || tasks[0]["status"] != "review" || tasks[0]["summary"] != "整理完了" || tasks[1]["status"] != "queued" ||
		tasks[1]["title"] != "整理 CHANGELOG" || tasks[1]["started_at"] != nil {
		t.Fatalf("tasks %d %v", listStatus, tasks)
	}
	task, _ := detail["task"].(map[string]any)
	steps := objects(task["steps"])
	if detailStatus != http.StatusOK || task["title"] != "整理 TODO" || task["task"] != "整理 TODO\n第二行" || task["answer"] != float64(2) ||
		task["question"] != "" || len(steps) != 2 || steps[1]["mark"] != "doing" || detail["worker_running"] != false || task["ended_at"] == nil {
		t.Fatalf("detail %d %v", detailStatus, detail)
	}
	var kinds []string
	for _, event := range objects(detail["events"]) {
		kinds = append(kinds, event["kind"].(string))
	}
	if strings.Join(kinds, ",") != "assigned,started,steps,asked,answered,done,report" {
		t.Errorf("events %v", kinds)
	}
	result, _ := detail["result"].(map[string]any)
	body, _ := result["report"].(map[string]any)
	if result["conclusion"] != "整理完了" || body["summary"] != "整理了 12 筆待辦" || fmt.Sprint(body["evidence"]) != "[TODO.md]" {
		t.Errorf("result %v", result)
	}
	entries, later := objects(log["entries"]), objects(after["entries"])
	if len(entries) != 2 || entries[0]["kind"] != "text" || entries[1]["kind"] != "tool" || entries[1]["sub"] != false || len(later) != 1 || later[0]["body"] != "Read TODO.md" {
		t.Errorf("log %v, after %v", entries, later)
	}
	if firstStatus != http.StatusOK || len(objects(first["entries"])) != 2 || negative != http.StatusBadRequest {
		t.Errorf("after=0 %d %v, after=-1 %d", firstStatus, first, negative)
	}
	if missing != http.StatusNotFound || missingLog != http.StatusNotFound {
		t.Errorf("missing %d, missing log %d", missing, missingLog)
	}
}

// Feature: 工作室 API
//
//	Scenario: 寫入把輸入原樣交給工作室服務並回結果；選項 1 起算轉成 0 起算；選項 0 不呼叫服務直接 400；停止與重開 PM 回 stopped；暫停與繼續回工作室的狀態
//	  Given 工作室服務正常，W-1 存在
//	  When 新增工作室、對 W-1 說話、重開 PM、暫停、繼續、回答任務 4 的第 2 個選項、在任務頁說話、改名、停止、刪除、回答選項 0、停止 abc
//	  Then 服務收到的依序是原樣的輸入；回答的 answer 是 2；選項 0 與壞 id 是 400
//
// spectra-scenario: studios / Owner answers by a button
// spectra-scenario: studios / Owner adds a detail on the task page
// spectra-scenario: studios / Rename from the task page
// spectra-scenario: studios / Restart the PM
// spectra-scenario: studios / Pausing a studio keeps what waits
func Test_Controller_Writes_PassTheInputToTheStudios(t *testing.T) {
	f := newFixture(t)
	row := f.studio("存在的")

	createStatus, created := f.request(http.MethodPost, "/api/studios", `{"name":"整理","purpose":"整理 TODO","provider_id":5,"project_ids":[2,1],"pm_model":"opus","pm_effort":"high"}`)
	sayStatus, said := f.request(http.MethodPost, fmt.Sprintf("/api/studios/%d/messages", row.ID), `{"body":"幫我整理 TODO"}`)
	restartStatus, restarted := f.request(http.MethodPost, fmt.Sprintf("/api/studios/%d/restart-pm", row.ID), "")
	pauseStatus, paused := f.request(http.MethodPost, fmt.Sprintf("/api/studios/%d/pause", row.ID), "")
	resumeStatus, resumed := f.request(http.MethodPost, fmt.Sprintf("/api/studios/%d/resume", row.ID), "")
	answerStatus, answered := f.request(http.MethodPost, "/api/studio-tasks/4/answer", `{"option":2}`)
	tellStatus, _ := f.request(http.MethodPost, "/api/studio-tasks/4/messages", `{"body":"只看 Windows"}`)
	renameStatus, renamed := f.request(http.MethodPatch, "/api/studio-tasks/4", `{"title":"新名稱"}`)
	stopStatus, stopped := f.request(http.MethodPost, "/api/studio-tasks/4/stop", "")
	deleteStatus, deleted := f.request(http.MethodDelete, "/api/studio-tasks/4", "")
	zeroStatus, _ := f.request(http.MethodPost, "/api/studio-tasks/4/answer", `{"option":0}`)
	badStatus, _ := f.request(http.MethodPost, "/api/studio-tasks/abc/stop", "")
	brokenStatus, _ := f.request(http.MethodPost, "/api/studios", "{")

	shown, _ := created["studio"].(map[string]any)
	if createStatus != http.StatusOK || shown["id"] != float64(7) || shown["state"] != "idle" || shown["pm_model"] != "opus" || shown["pm_effort"] != "high" ||
		fmt.Sprint(shown["project_ids"]) != "[2 1]" {
		t.Errorf("create %d %v", createStatus, created)
	}
	if len(f.operator.drafts) != 1 || !reflect.DeepEqual(f.operator.drafts[0], studio.Draft{Name: "整理", Purpose: "整理 TODO", ProviderID: 5, ProjectIDs: []int64{2, 1}, WindowModel: "opus", WindowEffort: "high"}) {
		t.Errorf("drafts %+v", f.operator.drafts)
	}
	message, _ := said["message"].(map[string]any)
	if sayStatus != http.StatusOK || message["role"] != "owner" || message["body"] != "幫我整理 TODO" || fmt.Sprint(message["cards"]) != "[]" {
		t.Errorf("say %d %v", sayStatus, said)
	}
	answeredTask, _ := answered["task"].(map[string]any)
	renamedTask, _ := renamed["task"].(map[string]any)
	if restartStatus != http.StatusOK || restarted["stopped"] != true || answerStatus != http.StatusOK || answeredTask["answer"] != float64(2) ||
		tellStatus != http.StatusOK || renameStatus != http.StatusOK || renamedTask["title"] != "新名稱" ||
		stopStatus != http.StatusOK || stopped["stopped"] != true || deleteStatus != http.StatusOK || deleted["ok"] != true {
		t.Errorf("restart %d, answer %d %v, tell %d, rename %d %v, stop %d, delete %d", restartStatus, answerStatus, answered, tellStatus, renameStatus, renamed, stopStatus, deleteStatus)
	}
	want := []string{
		fmt.Sprintf("say %d 幫我整理 TODO", row.ID), fmt.Sprintf("restart %d", row.ID), fmt.Sprintf("paused %d true", row.ID), fmt.Sprintf("paused %d false", row.ID), "answer 4 1", "tell 4 只看 Windows", "rename 4 新名稱", "stop 4", "delete 4",
	}
	if !reflect.DeepEqual(f.operator.calls, want) {
		t.Errorf("calls %q", f.operator.calls)
	}
	pausedStudio, _ := paused["studio"].(map[string]any)
	resumedStudio, _ := resumed["studio"].(map[string]any)
	if pauseStatus != http.StatusOK || pausedStudio["status"] != "paused" || resumeStatus != http.StatusOK || resumedStudio["status"] != "active" {
		t.Errorf("pause %d %v, resume %d %v", pauseStatus, paused, resumeStatus, resumed)
	}
	if zeroStatus != http.StatusBadRequest || badStatus != http.StatusBadRequest || brokenStatus != http.StatusBadRequest {
		t.Errorf("option 0 %d, bad id %d, broken body %d", zeroStatus, badStatus, brokenStatus)
	}
	f.operator.stopOK = false
	if _, again := f.request(http.MethodPost, "/api/studio-tasks/5/stop", ""); again["stopped"] != false {
		t.Errorf("stopping an ended task %v", again)
	}
	if missing, _ := f.request(http.MethodPost, "/api/studios/99/restart-pm", ""); missing != http.StatusNotFound {
		t.Errorf("restart of no studio %d", missing)
	}
}

// Feature: 工作室 API
//
//	Scenario: 寫入把拒絕原因翻成擁有者看得懂的狀態與文字：沒問題、狀態不對、worker 已結束、Provider 不能用回 409；欄位不合格 400；找不到 404；沒就緒 503
//	  Given 工作室服務依序回各種錯誤
//	  When 新增、說話、回答、在任務頁說話、改名、停止、刪除、重開 PM
//	  Then 狀態與訊息如表
//
// spectra-scenario: studios / Duplicate name is refused
// spectra-scenario: studios / Removed provider blocks messages
// spectra-scenario: studios / Answer without a question
// spectra-scenario: studios / Queued task refuses messages
// spectra-scenario: studios / Sending to a finished task is refused
// spectra-scenario: studios / Rename from the task page
func Test_Controller_Writes_ExplainRefusals(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		method  string
		path    string
		body    string
		status  int
		message string
	}{
		{"duplicate name", studio.ErrNameTaken, http.MethodPost, "/api/studios", `{"name":"整理"}`, http.StatusConflict, "已經有同名的工作室"},
		{"bad name", studio.ErrName, http.MethodPost, "/api/studios", `{"name":""}`, http.StatusBadRequest, studio.ErrName.Error()},
		{"provider refused", &studio.ProviderRefused{Cause: fmt.Errorf("%w：AI Provider「Codex」的類型是 codex，這裡只能用 claude-code，請重新選擇", domainagent.ErrProviderUnusable)}, http.MethodPost, "/api/studios", `{"name":"整理","provider_id":8}`, http.StatusBadRequest, "「Codex」"},
		{"no provider", studio.ErrProviderRequired, http.MethodPost, "/api/studios", `{"name":"整理"}`, http.StatusBadRequest, "請選擇 AI Provider"},
		{"unknown project", studio.ErrProjectNotFound, http.MethodPatch, "/api/studios/1", `{"project_ids":[9]}`, http.StatusBadRequest, studio.ErrProjectNotFound.Error()},
		{"model refused", &studio.ModelRefused{Cause: errors.New(`模型 "x" 不在已啟用的 claude-code 模型裡`)}, http.MethodPost, "/api/studios", `{"name":"整理","pm_model":"x"}`, http.StatusBadRequest, "不在已啟用的 claude-code 模型裡"},
		{"provider gone at a message", fmt.Errorf("%w：AI Provider #99 不存在，請重新選擇", domainagent.ErrProviderUnusable), http.MethodPost, "/api/studios/1/messages", `{"body":"整理"}`, http.StatusConflict, "#99"},
		{"blank message", studio.ErrMessage, http.MethodPost, "/api/studios/1/messages", `{"body":""}`, http.StatusBadRequest, studio.ErrMessage.Error()},
		{"unknown studio", studio.ErrNotFound, http.MethodPost, "/api/studios/9/messages", `{"body":"整理"}`, http.StatusNotFound, "找不到"},
		{"not running", studio.ErrNotRunning, http.MethodPost, "/api/studios/1/messages", `{"body":"整理"}`, http.StatusServiceUnavailable, "工作室尚未就緒"},
		{"no question", studio.ErrNoQuestion, http.MethodPost, "/api/studio-tasks/1/answer", `{"option":1}`, http.StatusConflict, studio.ErrNoQuestion.Error()},
		{"no such option", studio.ErrChoice, http.MethodPost, "/api/studio-tasks/1/answer", `{"option":5}`, http.StatusBadRequest, studio.ErrChoice.Error()},
		{"queued task", &studio.TaskStatusError{Status: studio.TaskQueued}, http.MethodPost, "/api/studio-tasks/1/messages", `{"body":"補充"}`, http.StatusConflict, "queued"},
		{"worker ended", studio.ErrWorkerEnded, http.MethodPost, "/api/studio-tasks/1/messages", `{"body":"補充"}`, http.StatusConflict, studio.ErrWorkerEnded.Error()},
		{"long task message", studio.ErrOwnerToTask, http.MethodPost, "/api/studio-tasks/1/messages", `{"body":""}`, http.StatusBadRequest, studio.ErrOwnerToTask.Error()},
		{"blank title", studio.ErrTitle, http.MethodPatch, "/api/studio-tasks/1", `{"title":"  "}`, http.StatusBadRequest, studio.ErrTitle.Error()},
		{"stop unknown", studio.ErrNotFound, http.MethodPost, "/api/studio-tasks/9/stop", ``, http.StatusNotFound, "找不到"},
		{"stop not running", studio.ErrNotRunning, http.MethodPost, "/api/studio-tasks/1/stop", ``, http.StatusServiceUnavailable, "工作室尚未就緒"},
		{"delete unknown", studio.ErrNotFound, http.MethodDelete, "/api/studio-tasks/9", ``, http.StatusNotFound, "找不到"},
		{"restart not running", studio.ErrNotRunning, http.MethodPost, "/api/studios/1/restart-pm", ``, http.StatusServiceUnavailable, "工作室尚未就緒"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture(t)
			f.studio("存在的")
			f.operator.err = testCase.err

			status, body := f.request(testCase.method, testCase.path, testCase.body)

			message, _ := body["error"].(string)
			if status != testCase.status || !strings.Contains(message, testCase.message) || body["ok"] != false {
				t.Fatalf("status %d, body %v", status, body)
			}
		})
	}
}

// Feature: 工作室 API
//
//	Scenario: PATCH 只改帶了的欄位，沒帶的照原樣交給服務；名稱不在可改的欄位裡；PM 模型與強度用 pm_model、pm_effort
//	  Given 工作室 W-1：Provider 5、用途「整理」、模型 opus、強度 high
//	  When PATCH 只帶 purpose；再 PATCH 帶 provider_id 7、project_ids [1,2] 與 pm_model sonnet；再 PATCH 帶 name
//	  Then 第一次交給服務的是新用途與原本的 Provider、模型、強度；第二次是新 Provider、專案與模型、用途照舊；name 被忽略
//
// spectra-scenario: studios / Adding a writable project allows commands
func Test_Controller_Update_KeepsWhatIsLeftOut(t *testing.T) {
	f := newFixture(t)
	row := f.studio("整理")

	first, firstBody := f.request(http.MethodPatch, fmt.Sprintf("/api/studios/%d", row.ID), `{"purpose":"新用途"}`)
	second, _ := f.request(http.MethodPatch, fmt.Sprintf("/api/studios/%d", row.ID), `{"provider_id":7,"project_ids":[1,2],"pm_model":"sonnet"}`)
	third, _ := f.request(http.MethodPatch, fmt.Sprintf("/api/studios/%d", row.ID), `{"name":"改名"}`)
	missing, _ := f.request(http.MethodPatch, "/api/studios/99", `{"purpose":"x"}`)

	if first != http.StatusOK || second != http.StatusOK || third != http.StatusOK || missing != http.StatusNotFound || len(f.operator.edits) != 3 {
		t.Fatalf("statuses %d %d %d %d, edits %+v", first, second, third, missing, f.operator.edits)
	}
	want := []studio.Edit{
		{Purpose: "新用途", ProviderID: 5, WindowModel: "opus", WindowEffort: "high", ProjectIDs: []int64{}},
		{Purpose: "整理", ProviderID: 7, WindowModel: "sonnet", WindowEffort: "high", ProjectIDs: []int64{1, 2}},
		{Purpose: "整理", ProviderID: 5, WindowModel: "opus", WindowEffort: "high", ProjectIDs: []int64{}},
	}
	for index := range want {
		if !reflect.DeepEqual(f.operator.edits[index], want[index]) {
			t.Errorf("edit %d = %+v, want %+v", index, f.operator.edits[index], want[index])
		}
	}
	if updated, _ := firstBody["studio"].(map[string]any); updated["purpose"] != "新用途" || updated["pm_model"] != "opus" {
		t.Errorf("patch answer %v", firstBody)
	}
}

// Feature: 接續被重啟打斷的任務
//
//	Scenario: 接續路由把任務交給工作室服務並回任務；被拒的任務回 409 並寫明狀態；壞 id 400
//	  Given 工作室服務
//	  When 接續任務 3、接續一件不能接續的、接續 abc
//	  Then 第一個 200 帶 running 的任務；第二個 409 訊息含狀態；第三個 400
//
// spectra-scenario: studios / Only interrupted and stopped tasks resume
func Test_Controller_ResumeTask(t *testing.T) {
	f := newFixture(t)

	status, body := f.request(http.MethodPost, "/api/studio-tasks/3/resume", "")
	f.operator.err = &studio.NotResumableError{Status: studio.TaskDone}
	refused, refusal := f.request(http.MethodPost, "/api/studio-tasks/4/resume", "")
	bad, _ := f.request(http.MethodPost, "/api/studio-tasks/abc/resume", "")
	f.operator.err = &studio.NotResumableError{Status: studio.TaskQueued}
	stopped, stoppedBody := f.request(http.MethodPost, "/api/studio-tasks/4/resume", "")

	task, _ := body["task"].(map[string]any)
	if status != http.StatusOK || task["id"] != float64(3) || task["status"] != "running" {
		t.Errorf("resume %d %v", status, body)
	}
	message, _ := refusal["error"].(string)
	if refused != http.StatusConflict || !strings.Contains(message, "done") || !strings.Contains(message, "被程式重啟打斷") || bad != http.StatusBadRequest {
		t.Errorf("refused %d %q, bad id %d", refused, message, bad)
	}
	if reason, _ := stoppedBody["error"].(string); stopped != http.StatusConflict || !strings.Contains(reason, "queued") {
		t.Errorf("queued %d %q", stopped, reason)
	}
}

// Feature: 停止任務
//
//	Scenario: worker 已做完、等 PM 回報的任務停不了，回 409 並用白話寫原因
//	  Given 工作室服務說任務在等回報
//	  When 停止任務 3
//	  Then 409，訊息寫 worker 已經做完、在等 PM 交回報
//
// spectra-scenario: studios / Stop after the worker is done
func Test_Controller_StopRefusesATaskThatWaitsForItsReport(t *testing.T) {
	f := newFixture(t)
	f.operator.err = studio.ErrAwaitingReport

	status, body := f.request(http.MethodPost, "/api/studio-tasks/3/stop", "")

	if message, _ := body["error"].(string); status != http.StatusConflict || !strings.Contains(message, "worker 已經做完，在等 PM 交回報") {
		t.Errorf("stop %d %v", status, body)
	}
}

// Feature: 接續被重啟打斷的任務
//
//	Scenario: 任務詳情寫明能不能接續；接續後任務有兩個 worker session，worker_running 看的是還在跑的那個
//	  Given 一件被重啟打斷的任務
//	  When 讀詳情，放回佇列並開新的 worker 後再讀
//	  Then 先是 resumable true、worker_running false；之後 resumable false、worker_running true
//
// spectra-scenario: studios / Resume after a restart
func Test_Controller_Task_TellsWhetherItCanResume(t *testing.T) {
	f := newFixture(t)
	row := f.studio("整理")
	pm, err := f.repo.OpenSession(f.ctx, studio.NewSession{StudioID: row.ID, Role: studio.RolePM, TaskText: "PM"}, f.now)
	if err != nil {
		t.Fatal(err)
	}
	task, err := f.repo.CreateTask(f.ctx, studio.NewTask{StudioID: row.ID, TaskText: "整理 TODO"}, pm.ID, f.now)
	if err != nil {
		t.Fatal(err)
	}
	start := func() {
		if _, ok, err := f.repo.StartNext(f.ctx, row.ID, studio.DefaultLimits, f.now); err != nil || !ok {
			t.Fatalf("start: %v %v", ok, err)
		}
	}
	start()
	if _, err := f.repo.InterruptRunning(f.ctx, f.now); err != nil {
		t.Fatal(err)
	}

	_, interrupted := f.request(http.MethodGet, fmt.Sprintf("/api/studio-tasks/%d", task.ID), "")
	if _, err := f.repo.ResumeTask(f.ctx, task.ID, f.now); err != nil {
		t.Fatal(err)
	}
	start()
	_, resumed := f.request(http.MethodGet, fmt.Sprintf("/api/studio-tasks/%d", task.ID), "")

	if interrupted["resumable"] != true || interrupted["worker_running"] != false || resumed["resumable"] != false || resumed["worker_running"] != true {
		t.Fatalf("interrupted %v %v, resumed %v %v", interrupted["resumable"], interrupted["worker_running"], resumed["resumable"], resumed["worker_running"])
	}
}

// Feature: 完成未看
//
//	Scenario: 清單、任務清單、任務頁與對話卡片都帶未讀；GET 不會標已讀；POST read 標已讀並回有沒有改，再標一次回沒改；不存在的任務 404
//	  Given 工作室 W-1 有一件交了回報的任務與一則帶它的卡片的 PM 訊息，另一件還在跑的任務
//	  When 讀清單、任務清單、任務頁、訊息兩次，標已讀兩次，標不存在的任務，再讀
//	  Then 標之前 unread 是 1、該任務與卡片是 true、另一件 false，讀兩次都一樣；第一次標 changed 為真、第二次為假；之後都沒有未讀；不存在的 404
//
// spectra-scenario: studios / Finished task is marked in the list
// spectra-scenario: studios / Opening the task clears the mark
// spectra-scenario: studios / Marking twice changes nothing
func Test_Controller_UnreadReports(t *testing.T) {
	f := newFixture(t)
	room := f.studio("整理")
	pm := f.pm(room.ID)
	finished := f.started(room.ID, pm.ID, "整理 TODO")
	f.started(room.ID, pm.ID, "盤點")
	report := `{"conclusion":"好了","summary":"整理完"}`
	if _, err := f.repo.ReportTask(f.ctx, finished.Task.ID, studio.Event{StudioID: room.ID, SessionID: pm.ID, Kind: studio.EventReport, Summary: "好了", ReportJSON: &report, Notify: true, CreatedAt: f.now}, f.now); err != nil {
		t.Fatal(err)
	}
	f.message(studio.Message{StudioID: room.ID, Role: studio.MessagePM, Body: "交回報了", TaskIDs: []int64{finished.Task.ID}})
	path := fmt.Sprintf("/api/studio-tasks/%d", finished.Task.ID)
	read := func() (listed float64, tasks, card, detail bool) {
		_, studios := f.request(http.MethodGet, "/api/studios", "")
		_, taskList := f.request(http.MethodGet, fmt.Sprintf("/api/studios/%d/tasks", room.ID), "")
		_, messages := f.request(http.MethodGet, fmt.Sprintf("/api/studios/%d/messages", room.ID), "")
		_, one := f.request(http.MethodGet, path, "")
		listed, _ = objects(studios["studios"])[0]["unread"].(float64)
		for _, task := range objects(taskList["tasks"]) {
			if task["id"] == float64(finished.Task.ID) {
				tasks, _ = task["unread"].(bool)
			} else if task["unread"] != false {
				t.Errorf("another task is unread: %v", task)
			}
		}
		card, _ = objects(objects(messages["messages"])[0]["cards"])[0]["unread"].(bool)
		detail, _ = one["task"].(map[string]any)["unread"].(bool)
		return listed, tasks, card, detail
	}

	listedBefore, tasksBefore, cardBefore, detailBefore := read()
	listedTwice, _, _, _ := read()
	firstStatus, first := f.request(http.MethodPost, path+"/read", "")
	_, second := f.request(http.MethodPost, path+"/read", "")
	missingStatus, _ := f.request(http.MethodPost, "/api/studio-tasks/999/read", "")
	listedAfter, tasksAfter, cardAfter, detailAfter := read()

	if listedBefore != 1 || listedTwice != 1 || !tasksBefore || !cardBefore || !detailBefore {
		t.Errorf("before: list %v (again %v), tasks %v, card %v, task %v", listedBefore, listedTwice, tasksBefore, cardBefore, detailBefore)
	}
	if firstStatus != http.StatusOK || first["changed"] != true || second["changed"] != false || second["ok"] != true || missingStatus != http.StatusNotFound {
		t.Errorf("marking: %d %v, again %v, missing %d", firstStatus, first, second, missingStatus)
	}
	if listedAfter != 0 || tasksAfter || cardAfter || detailAfter {
		t.Errorf("after: list %v, tasks %v, card %v, task %v", listedAfter, tasksAfter, cardAfter, detailAfter)
	}
}

// Feature: 全部標為已讀
//
//	Scenario: 一次標掉一個工作室的未讀，不動別的工作室；重按回沒改；不存在的工作室 404
//	  Given 工作室一有兩件、工作室二有一件交了回報的任務
//	  When 標工作室一兩次，標不存在的工作室
//	  Then 第一次 changed 為真、工作室一 unread 為 0、它的任務都已讀；第二次為假；工作室二仍是 1；不存在的 404
//
// spectra-scenario: studios / All tasks of one studio are marked read
func Test_Controller_MarkAllRead(t *testing.T) {
	f := newFixture(t)
	report := `{"conclusion":"好了"}`
	var rooms []studio.Studio
	for index, name := range []string{"一", "二"} {
		room := f.studio(name)
		rooms = append(rooms, room)
		pm := f.pm(room.ID)
		for range 2 - index {
			started := f.started(room.ID, pm.ID, "整理")
			if _, err := f.repo.ReportTask(f.ctx, started.Task.ID, studio.Event{StudioID: room.ID, SessionID: pm.ID, Kind: studio.EventReport, Summary: "好了", ReportJSON: &report, CreatedAt: f.now}, f.now); err != nil {
				t.Fatal(err)
			}
		}
	}
	counts := func() (float64, float64) {
		_, studios := f.request(http.MethodGet, "/api/studios", "")
		rows := objects(studios["studios"])
		return rows[0]["unread"].(float64), rows[1]["unread"].(float64)
	}
	firstBefore, secondBefore := counts()

	status, first := f.request(http.MethodPost, fmt.Sprintf("/api/studios/%d/read", rooms[0].ID), "")
	_, again := f.request(http.MethodPost, fmt.Sprintf("/api/studios/%d/read", rooms[0].ID), "")
	missing, _ := f.request(http.MethodPost, "/api/studios/999/read", "")
	firstAfter, secondAfter := counts()
	_, tasks := f.request(http.MethodGet, fmt.Sprintf("/api/studios/%d/tasks", rooms[0].ID), "")

	if firstBefore != 2 || secondBefore != 1 || firstAfter != 0 || secondAfter != 1 {
		t.Errorf("unread before %v/%v, after %v/%v", firstBefore, secondBefore, firstAfter, secondAfter)
	}
	if status != http.StatusOK || first["changed"] != true || again["changed"] != false || again["ok"] != true || missing != http.StatusNotFound {
		t.Errorf("marking: %d %v, again %v, missing %d", status, first, again, missing)
	}
	for _, task := range objects(tasks["tasks"]) {
		if task["unread"] != false {
			t.Errorf("a task of the studio is still unread: %v", task)
		}
	}
}

// Feature: 任務等擁有者標完成
//
//	Scenario: 交了回報的任務顯示 review、算進需要你、沒有完成時間；標完成回 done 與完成時間；狀態不對 409 含狀態；壞編號 400
//	  Given 工作室 W-1 有一件交了回報的任務與一件還在跑的任務
//	  When 讀清單與任務，標完成，再讓工作室服務回狀態錯誤，最後用 abc
//	  Then 交了回報的任務 status 是 review、completed_at 是 null，W-1 needs_you 是 1；標完成 200 帶 done 與 completed_at；狀態錯誤 409 含 running；abc 400
//
// spectra-scenario: studios / Report waits for the owner
// spectra-scenario: studios / Owner marks the task complete
// spectra-scenario: studios / Completing a running task is refused
func Test_Controller_OwnerCompletesTask(t *testing.T) {
	f := newFixture(t)
	room := f.studio("整理")
	pm := f.pm(room.ID)
	finished := f.started(room.ID, pm.ID, "設定頁說明盤點")
	f.started(room.ID, pm.ID, "盤點")
	report := `{"conclusion":"12 個欄位沒說明","summary":"盤點完"}`
	if _, err := f.repo.ReportTask(f.ctx, finished.Task.ID, studio.Event{StudioID: room.ID, SessionID: pm.ID, Kind: studio.EventReport, Summary: "12 個欄位沒說明", ReportJSON: &report, CreatedAt: f.now}, f.now); err != nil {
		t.Fatal(err)
	}

	_, studios := f.request(http.MethodGet, "/api/studios", "")
	_, detail := f.request(http.MethodGet, fmt.Sprintf("/api/studio-tasks/%d", finished.Task.ID), "")
	status, completed := f.request(http.MethodPost, fmt.Sprintf("/api/studio-tasks/%d/complete", finished.Task.ID), "")
	f.operator.err = &studio.TaskStatusError{Status: studio.TaskRunning}
	refused, refusal := f.request(http.MethodPost, "/api/studio-tasks/4/complete", "")
	bad, _ := f.request(http.MethodPost, "/api/studio-tasks/abc/complete", "")

	task, _ := detail["task"].(map[string]any)
	if task["status"] != "review" || task["completed_at"] != nil || task["summary"] != "12 個欄位沒說明" || objects(studios["studios"])[0]["needs_you"] != float64(1) {
		t.Errorf("before: task %v, studio %v", task, objects(studios["studios"])[0])
	}
	done, _ := completed["task"].(map[string]any)
	if status != http.StatusOK || done["status"] != "done" || done["completed_at"] == nil || !slices.Contains(f.operator.calls, fmt.Sprintf("complete %d", finished.Task.ID)) {
		t.Errorf("complete %d %v, calls %v", status, completed, f.operator.calls)
	}
	if message, _ := refusal["error"].(string); refused != http.StatusConflict || !strings.Contains(message, "running") || bad != http.StatusBadRequest {
		t.Errorf("refused %d %q, bad id %d", refused, message, bad)
	}
}

// Feature: 工作室的決定
//
//	Scenario: 清單列出在等的決定，一項帶選項說明、交代與步驟；處理過的 409、不是問題的 404
//	  Given W-1 的任務在等「要刪舊檔嗎？」，列過一步
//	  When 讀清單與那一項，之後在控制台回答，再讀一次清單、那一項與不存在的編號
//	  Then 清單帶工作室、任務、問題與時間；一項帶兩個選項、交代與步驟；回答後清單空、那一項 409「這項決定已經處理過了」；不存在的 404
//
// spectra-scenario: studio-decisions / Decision of a studio's own task is listed
func Test_Controller_Decisions(t *testing.T) {
	f := newFixture(t)
	row := f.studio("整理")
	started := f.started(row.ID, f.pm(row.ID).ID, "整理 TODO\n第二行")
	if _, err := f.repo.SetSteps(f.ctx, started.Task.ID, started.Worker.ID, []studio.Step{{Text: "讀檔", Mark: studio.StepDone}}, f.now); err != nil {
		t.Fatal(err)
	}
	f.ask(started)

	listStatus, list := f.request(http.MethodGet, "/api/studio-decisions", "")
	waiting := objects(list["decisions"])
	if listStatus != http.StatusOK || len(waiting) != 1 {
		t.Fatalf("list %d %v", listStatus, list)
	}
	path := fmt.Sprintf("/api/studio-decisions/%v", waiting[0]["id"])
	oneStatus, one := f.request(http.MethodGet, path, "")
	choice := 0
	if _, err := f.repo.Answer(f.ctx, studio.AnswerDraft{TaskID: started.Task.ID, Choice: &choice, Summary: "刪"}, f.now); err != nil {
		t.Fatal(err)
	}
	_, empty := f.request(http.MethodGet, "/api/studio-decisions", "")
	handledStatus, handled := f.request(http.MethodGet, path, "")
	missing, _ := f.request(http.MethodGet, "/api/studio-decisions/99999", "")

	if waiting[0]["studio_id"] != float64(row.ID) || waiting[0]["studio_name"] != "整理" || waiting[0]["task_id"] != float64(started.Task.ID) || waiting[0]["task_title"] != "整理 TODO" ||
		waiting[0]["question"] != "要刪舊檔嗎？" || waiting[0]["asked_at"] != "2026-12-18T09:50:00+08:00" {
		t.Errorf("listed %v", waiting[0])
	}
	options, steps := objects(one["options"]), objects(one["steps"])
	if oneStatus != http.StatusOK || one["task"] != "整理 TODO\n第二行" || len(options) != 2 || options[0]["desc"] != "省空間" || options[1]["label"] != "留" || len(steps) != 1 || steps[0]["mark"] != "done" {
		t.Errorf("one %d %v", oneStatus, one)
	}
	if fmt.Sprint(objects(empty["decisions"])) != "[]" || handledStatus != http.StatusConflict || !strings.Contains(fmt.Sprint(handled), "這項決定已經處理過了") || missing != http.StatusNotFound {
		t.Errorf("after the answer: list %v, one %d %v, missing %d", empty, handledStatus, handled, missing)
	}
}

// Feature: 工作室的決定
//
//	Scenario: 回答只能給選項或一段話其中一個；每種失敗有自己的狀態碼
//	  Given 回答工作室決定的端點
//	  When 送選項、送一段話、兩個都給、都不給，再讓服務回各種錯誤
//	  Then 選項與一段話照樣送到那個編號；兩個都給與都不給 400 而且沒有送出；選項不存在與字數不對 400、已處理 409、找不到 404、沒有在執行 503
//
// spectra-scenario: studio-decisions / Answer with an option
// spectra-scenario: studio-decisions / Answer in the owner's own words
// spectra-scenario: studio-decisions / Stale page answers an old question
func Test_Controller_AnswerDecision(t *testing.T) {
	f := newFixture(t)
	const path = "/api/studio-decisions/501/answer"
	option, _ := f.request(http.MethodPost, path, `{"option":0}`)
	words, _ := f.request(http.MethodPost, path, `{"text":"用店面外觀，但裁成直的"}`)
	both, _ := f.request(http.MethodPost, path, `{"option":0,"text":"也可以"}`)
	neither, _ := f.request(http.MethodPost, path, `{}`)

	if option != http.StatusOK || words != http.StatusOK || both != http.StatusBadRequest || neither != http.StatusBadRequest {
		t.Errorf("option %d, words %d, both %d, neither %d", option, words, both, neither)
	}
	if want := []string{"decide 501 option 0", "decide 501 in words 用店面外觀，但裁成直的"}; !slices.Equal(f.operator.calls, want) {
		t.Errorf("calls %q", f.operator.calls)
	}
	for _, failure := range []struct {
		err  error
		want int
	}{
		{studio.ErrChoice, http.StatusBadRequest}, {studio.ErrOwnerToTask, http.StatusBadRequest}, {studio.ErrDecisionHandled, http.StatusConflict},
		{studio.ErrNotFound, http.StatusNotFound}, {studio.ErrNotRunning, http.StatusServiceUnavailable},
	} {
		f.operator.err = failure.err
		if status, body := f.request(http.MethodPost, path, `{"option":5}`); status != failure.want {
			t.Errorf("%v: %d %v", failure.err, status, body)
		}
	}
}
