package mcp

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/domain/relay"
)

// studioFixture serves the tools with a registry and records what the two roles' handlers were called with.
type studioFixture struct {
	handler http.Handler
	runs    *RunRegistry
	spawned []StudioSpawnArguments
	reports []StudioReportArguments
	events  []StudioEventArguments
}

func newStudioFixture(t *testing.T) *studioFixture {
	t.Helper()
	fixture := &studioFixture{runs: NewRunRegistry()}
	fixture.handler = NewHandler(nil, NewMessageTools(relay.New()), nil, nil, nil, NewGeneralTools(nil, nil, nil, time.Now), nil, fixture.runs)
	return fixture
}

func (fixture *studioFixture) window() (token string, end func()) {
	return fixture.runs.BeginStudioWindow(StudioWindowRun{
		Spawn: func(_ context.Context, arguments StudioSpawnArguments) string {
			fixture.spawned = append(fixture.spawned, arguments)
			return "已開 worker 9"
		},
		Report: func(_ context.Context, arguments StudioReportArguments) string {
			fixture.reports = append(fixture.reports, arguments)
			return "回報已收到"
		},
	})
}

func (fixture *studioFixture) worker() (token string, end func()) {
	return fixture.runs.BeginStudioWorker(StudioWorkerRun{Event: func(_ context.Context, arguments StudioEventArguments) string {
		fixture.events = append(fixture.events, arguments)
		return "事件已記錄"
	}})
}

// Feature: 工作室工具
//
//	Scenario: 窗口的 token 只看得到 studio_spawn 與 studio_report；worker 的只看得到 studio_event；常駐大腦沒有任何工作室工具
//	  Given 一個窗口 token、一個 worker token 與常駐大腦的 token
//	  When 列工具
//	  Then 窗口兩個、worker 一個、常駐大腦沒有 studio_ 開頭的工具
//
// spectra-scenario: studios / Worker cannot spawn
func Test_Studio_ToolsByRole(t *testing.T) {
	fixture := newStudioFixture(t)
	window, _ := fixture.window()
	worker, _ := fixture.worker()

	windowTools := toolNames(t, postAs(t, fixture.handler, window, listRequest))
	workerTools := toolNames(t, postAs(t, fixture.handler, worker, listRequest))
	resident := toolNames(t, postAs(t, fixture.handler, "", listRequest))

	if !slices.Equal(windowTools, []string{"studio_report", "studio_spawn"}) || !slices.Equal(workerTools, []string{"studio_event"}) {
		t.Fatalf("window %v, worker %v", windowTools, workerTools)
	}
	for _, name := range resident {
		if strings.HasPrefix(name, "studio_") {
			t.Errorf("the resident brain is offered %s", name)
		}
	}
}

// Feature: 工作室工具
//
//	Scenario: worker 呼叫 studio_spawn、窗口呼叫 send_message 都失敗，也沒有呼叫到任何處理函式
//	  Given 窗口與 worker 的 token
//	  When worker 呼叫 studio_spawn，窗口呼叫 send_message 與 studio_event
//	  Then 三個呼叫都是錯誤，沒有開 worker、沒有寫事件
//
// spectra-scenario: studios / Worker cannot spawn
// spectra-scenario: studios / Window cannot send messages
func Test_Studio_ToolsOutsideTheRoleFail(t *testing.T) {
	fixture := newStudioFixture(t)
	window, _ := fixture.window()
	worker, _ := fixture.worker()

	spawn := postAs(t, fixture.handler, worker, callRequest("studio_spawn", `{"task":"x"}`))
	send := postAs(t, fixture.handler, window, callRequest("send_message", `{"chat_id":"1","text":"hi"}`))
	event := postAs(t, fixture.handler, window, callRequest("studio_event", `{"kind":"done","summary":"x"}`))

	for name, body := range map[string]string{"spawn": spawn, "send": send, "event": event} {
		if !strings.Contains(body, `"error"`) {
			t.Errorf("%s answered %s", name, body)
		}
	}
	if len(fixture.spawned) != 0 || len(fixture.events) != 0 {
		t.Errorf("spawned %v, events %v", fixture.spawned, fixture.events)
	}
}

// Feature: 工作室工具
//
//	Scenario: 工具把參數原樣交給該 session 的處理函式，答案原樣回給 agent
//	  Given 窗口與 worker 的 token
//	  When 窗口 spawn（帶模型與強度）、report（帶證據），worker 寫事件
//	  Then 處理函式收到的參數與送出的相同，回答是處理函式的文字
//
// spectra-scenario: studios / Worker with its own model
func Test_Studio_ToolsPassTheArgumentsOn(t *testing.T) {
	fixture := newStudioFixture(t)
	window, _ := fixture.window()
	worker, _ := fixture.worker()

	spawned := postAs(t, fixture.handler, window, callRequest("studio_spawn", `{"task":"列出 TODO","model":"sonnet","effort":"low"}`))
	bare := postAs(t, fixture.handler, window, callRequest("studio_spawn", `{"task":"再一個"}`))
	reported := postAs(t, fixture.handler, window, callRequest("studio_report",
		`{"conclusion":"完成","summary":"摘要","blocker":"","needs_decision":true,"evidence":["a.md","b.md"]}`))
	evented := postAs(t, fixture.handler, worker, callRequest("studio_event", `{"kind":"blocked","summary":"找不到檔"}`))

	if !strings.Contains(spawned, "已開 worker 9") || !strings.Contains(reported, "回報已收到") || !strings.Contains(evented, "事件已記錄") || !strings.Contains(bare, "已開 worker 9") {
		t.Fatalf("answers %s %s %s", spawned, reported, evented)
	}
	if len(fixture.spawned) != 2 || fixture.spawned[0].Task != "列出 TODO" || fixture.spawned[0].Model == nil || *fixture.spawned[0].Model != "sonnet" ||
		fixture.spawned[0].Effort == nil || *fixture.spawned[0].Effort != "low" || fixture.spawned[1].Model != nil || fixture.spawned[1].Effort != nil {
		t.Errorf("spawned %+v", fixture.spawned)
	}
	if len(fixture.reports) != 1 || fixture.reports[0].Conclusion != "完成" || !fixture.reports[0].NeedsDecision || !slices.Equal(fixture.reports[0].Evidence, []string{"a.md", "b.md"}) {
		t.Errorf("reports %+v", fixture.reports)
	}
	if len(fixture.events) != 1 || fixture.events[0].Kind != "blocked" || fixture.events[0].Summary != "找不到檔" {
		t.Errorf("events %+v", fixture.events)
	}
}

// Feature: 工作室工具
//
//	Scenario: token 一撤銷就沒有工具可用，呼叫也失敗；撤銷可以重複呼叫
//	  Given 窗口與 worker 的 token
//	  When 撤銷（兩次），再列工具與呼叫
//	  Then 都沒有工具，呼叫是錯誤，處理函式沒被呼叫
//
// spectra-scenario: studios / A run token is revoked
func Test_Studio_RevokedTokenOffersNothing(t *testing.T) {
	fixture := newStudioFixture(t)
	window, endWindow := fixture.window()
	worker, endWorker := fixture.worker()
	endWindow()
	endWindow()
	endWorker()

	windowTools := toolNames(t, postAs(t, fixture.handler, window, listRequest))
	workerTools := toolNames(t, postAs(t, fixture.handler, worker, listRequest))
	called := postAs(t, fixture.handler, window, callRequest("studio_report", `{"conclusion":"完成","summary":"x"}`))

	if len(windowTools) != 0 || len(workerTools) != 0 || !strings.Contains(called, `"error"`) || len(fixture.reports) != 0 {
		t.Fatalf("tools %v %v, called %s, reports %v", windowTools, workerTools, called, fixture.reports)
	}
	if fixture.runs.Known(window) {
		t.Error("a revoked token is still known")
	}
}

// Feature: 工作室工具
//
//	Scenario: 角色工具與保留標題：窗口、worker 各自的權限標題，加上另一個角色與一般工具的標題都列在保留
//	  Given 窗口與 worker 的工具
//	  When 取角色允許的與保留的工具名稱
//	  Then 角色允許的不在保留裡；另一個角色的工具與 send_message 在保留裡
func Test_Studio_ReservedToolNames(t *testing.T) {
	windowReserved := StudioReservedTools(StudioWindowTools())
	workerReserved := StudioReservedTools(StudioWorkerTools())

	if slices.Contains(windowReserved, "studio_spawn") || !slices.Contains(windowReserved, "studio_event") || !slices.Contains(windowReserved, "send_message") ||
		slices.Contains(workerReserved, "studio_event") || !slices.Contains(workerReserved, "studio_spawn") || !slices.Contains(workerReserved, "mytodo_add") {
		t.Fatalf("window reserved %v, worker reserved %v", windowReserved, workerReserved)
	}
}
