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

// studioFixture serves the tools with a registry and records what the handlers of the three roles were called with.
type studioFixture struct {
	handler http.Handler
	runs    *RunRegistry
	calls   []string
	said    []StudioSayArguments
	opened  []StudioTaskNewArguments
	sent    []StudioTaskSendArguments
	reports []StudioReportArguments
	steps   []StudioStepsArguments
	events  []StudioEventArguments
	asked   []StudioAskArguments
	askedPM []StudioAskPMArguments
	spawned []StudioSpawnArguments
}

func newStudioFixture(t *testing.T) *studioFixture {
	t.Helper()
	fixture := &studioFixture{runs: NewRunRegistry()}
	fixture.handler = NewHandler(nil, NewMessageTools(relay.New()), nil, nil, nil, NewGeneralTools(nil, nil, nil, time.Now), nil, fixture.runs, nil)
	return fixture
}

func record[T any](fixture *studioFixture, name string, into *[]T, answer string) func(context.Context, T) string {
	return func(_ context.Context, arguments T) string {
		fixture.calls = append(fixture.calls, name)
		*into = append(*into, arguments)
		return answer
	}
}

func (fixture *studioFixture) pm() (token string, end func()) {
	return fixture.runs.BeginStudioPM(StudioPMRun{
		Say:      record(fixture, "say", &fixture.said, "已說"),
		TaskNew:  record(fixture, "task_new", &fixture.opened, "任務 #3 已開始"),
		TaskSend: record(fixture, "task_send", &fixture.sent, "已轉給 worker"),
		Report:   record(fixture, "report", &fixture.reports, "回報已收到"),
	})
}

func (fixture *studioFixture) worker() (token string, end func()) {
	return fixture.runs.BeginStudioWorker(StudioWorkerRun{
		Steps: record(fixture, "steps", &fixture.steps, "步驟已更新"),
		Event: record(fixture, "event", &fixture.events, "事件已記錄"),
		AskPM: record(fixture, "ask_pm", &fixture.askedPM, "已送給 PM"),
		Ask:   record(fixture, "ask", &fixture.asked, "問題已送出"),
		Spawn: record(fixture, "spawn", &fixture.spawned, "已開子 worker 9"),
	})
}

func (fixture *studioFixture) subWorker() (token string, end func()) {
	return fixture.runs.BeginStudioSubWorker(StudioSubWorkerRun{
		Event: record(fixture, "sub_event", &fixture.events, "事件已記錄"),
	})
}

// Feature: 工作室工具
//
//	Scenario: PM 只看得到四個 PM 工具，worker 五個 worker 工具，子 worker 只有 studio_event，常駐大腦沒有工作室工具
//	  Given PM、worker、子 worker 與常駐大腦的 token
//	  When 列工具
//	  Then 各自只有自己角色的工具
//
// spectra-scenario: studios / Sub-worker cannot spawn
// spectra-scenario: studios / Worker cannot open a task
func Test_Studio_ToolsByRole(t *testing.T) {
	fixture := newStudioFixture(t)
	pm, _ := fixture.pm()
	worker, _ := fixture.worker()
	sub, _ := fixture.subWorker()

	pmTools := toolNames(t, postAs(t, fixture.handler, pm, listRequest))
	workerTools := toolNames(t, postAs(t, fixture.handler, worker, listRequest))
	subTools := toolNames(t, postAs(t, fixture.handler, sub, listRequest))
	resident := toolNames(t, postAs(t, fixture.handler, "", listRequest))

	if !slices.Equal(pmTools, []string{"studio_report", "studio_say", "studio_task_new", "studio_task_send"}) ||
		!slices.Equal(workerTools, []string{"studio_ask", "studio_ask_pm", "studio_event", "studio_spawn", "studio_steps"}) ||
		!slices.Equal(subTools, []string{"studio_event"}) {
		t.Fatalf("pm %v, worker %v, sub-worker %v", pmTools, workerTools, subTools)
	}
	for _, name := range resident {
		if strings.HasPrefix(name, "studio_") {
			t.Errorf("the resident brain is offered %s", name)
		}
	}
}

// Feature: 工作室工具
//
//	Scenario: 角色以外的工具一律失敗，也沒有呼叫到任何處理函式
//	  Given PM、worker、子 worker 的 token
//	  When PM 呼叫 send_message 與 studio_spawn，worker 呼叫 studio_task_new 與 studio_say，子 worker 呼叫 studio_spawn 與 studio_steps
//	  Then 每個呼叫都是錯誤，沒有任何處理函式被呼叫
//
// spectra-scenario: studios / PM cannot send messages
// spectra-scenario: studios / Worker cannot open a task
// spectra-scenario: studios / Sub-worker cannot spawn
func Test_Studio_ToolsOutsideTheRoleFail(t *testing.T) {
	fixture := newStudioFixture(t)
	pm, _ := fixture.pm()
	worker, _ := fixture.worker()
	sub, _ := fixture.subWorker()

	answers := map[string]string{
		"pm send":         postAs(t, fixture.handler, pm, callRequest("send_message", `{"chat_id":"1","text":"hi"}`)),
		"pm spawn":        postAs(t, fixture.handler, pm, callRequest("studio_spawn", `{"task":"x"}`)),
		"worker task_new": postAs(t, fixture.handler, worker, callRequest("studio_task_new", `{"task":"x"}`)),
		"worker say":      postAs(t, fixture.handler, worker, callRequest("studio_say", `{"body":"x"}`)),
		"sub spawn":       postAs(t, fixture.handler, sub, callRequest("studio_spawn", `{"task":"x"}`)),
		"sub steps":       postAs(t, fixture.handler, sub, callRequest("studio_steps", `{"steps":[{"text":"a","mark":"todo"}]}`)),
	}

	for name, body := range answers {
		if !strings.Contains(body, `"error"`) {
			t.Errorf("%s answered %s", name, body)
		}
	}
	if len(fixture.calls) != 0 {
		t.Errorf("handlers called: %v", fixture.calls)
	}
}

// Feature: 工作室工具
//
//	Scenario: 工具把參數原樣交給該 session 的處理函式，答案原樣回給 agent
//	  Given PM、worker 與子 worker 的 token
//	  When PM 說話帶任務卡、開任務（帶標題、模型與強度）、轉話、交回報；worker 列步驟、寫事件、問擁有者、開子 worker；子 worker 寫事件
//	  Then 處理函式收到的參數與送出的相同，回答是處理函式的文字
//
// spectra-scenario: studios / PM opens a task
// spectra-scenario: studios / Worker lists steps
// spectra-scenario: studios / Worker opens a sub-worker
func Test_Studio_ToolsPassTheArgumentsOn(t *testing.T) {
	fixture := newStudioFixture(t)
	pm, _ := fixture.pm()
	worker, _ := fixture.worker()
	sub, _ := fixture.subWorker()

	answers := []string{
		postAs(t, fixture.handler, pm, callRequest("studio_say", `{"body":"開好了","task_ids":[3,4],"handover_id":8}`)),
		postAs(t, fixture.handler, pm, callRequest("studio_task_new", `{"task":"列出 TODO","title":"TODO","model":"sonnet","effort":"low"}`)),
		postAs(t, fixture.handler, pm, callRequest("studio_task_new", `{"task":"再一個"}`)),
		postAs(t, fixture.handler, pm, callRequest("studio_task_send", `{"task_id":3,"message":"也看 docs","owner_message_ids":[7]}`)),
		postAs(t, fixture.handler, pm, callRequest("studio_report",
			`{"task_id":3,"conclusion":"完成","summary":"摘要","blocker":"","needs_decision":true,"evidence":["a.md","b.md"]}`)),
		postAs(t, fixture.handler, worker, callRequest("studio_steps", `{"steps":[{"text":"讀檔","mark":"done"},{"text":"整理","mark":"doing"}]}`)),
		postAs(t, fixture.handler, worker, callRequest("studio_event", `{"kind":"blocked","summary":"找不到檔"}`)),
		postAs(t, fixture.handler, worker, callRequest("studio_ask_pm", `{"question":"之前選過哪個格式？"}`)),
		postAs(t, fixture.handler, worker, callRequest("studio_ask", `{"question":"要刪舊檔嗎？","options":[{"label":"刪","desc":"省空間"},{"label":"留"}]}`)),
		postAs(t, fixture.handler, worker, callRequest("studio_spawn", `{"task":"查 docs","model":"opus"}`)),
		postAs(t, fixture.handler, sub, callRequest("studio_event", `{"kind":"done","summary":"查完"}`)),
	}

	for position, want := range []string{"已說", "任務 #3 已開始", "任務 #3 已開始", "已轉給 worker", "回報已收到", "步驟已更新", "事件已記錄", "已送給 PM", "問題已送出", "已開子 worker 9", "事件已記錄"} {
		if !strings.Contains(answers[position], want) {
			t.Errorf("answer %d is %s, want %s", position, answers[position], want)
		}
	}
	if len(fixture.said) != 1 || fixture.said[0].Body != "開好了" || !slices.Equal(fixture.said[0].TaskIDs, []int64{3, 4}) || fixture.said[0].HandoverID != 8 {
		t.Errorf("said %+v", fixture.said)
	}
	if len(fixture.opened) != 2 || fixture.opened[0].Task != "列出 TODO" || fixture.opened[0].Title == nil || *fixture.opened[0].Title != "TODO" ||
		fixture.opened[0].Model == nil || *fixture.opened[0].Model != "sonnet" || fixture.opened[0].Effort == nil || *fixture.opened[0].Effort != "low" ||
		fixture.opened[1].Title != nil || fixture.opened[1].Model != nil || fixture.opened[1].Effort != nil {
		t.Errorf("opened %+v", fixture.opened)
	}
	if len(fixture.sent) != 1 || fixture.sent[0].TaskID != 3 || fixture.sent[0].Message != "也看 docs" || !slices.Equal(fixture.sent[0].OwnerMessageIDs, []int64{7}) {
		t.Errorf("sent %+v", fixture.sent)
	}
	if len(fixture.reports) != 1 || fixture.reports[0].TaskID != 3 || fixture.reports[0].Conclusion != "完成" || !fixture.reports[0].NeedsDecision ||
		!slices.Equal(fixture.reports[0].Evidence, []string{"a.md", "b.md"}) {
		t.Errorf("reports %+v", fixture.reports)
	}
	if len(fixture.steps) != 1 || !slices.Equal(fixture.steps[0].Steps, []StudioStep{{Text: "讀檔", Mark: "done"}, {Text: "整理", Mark: "doing"}}) {
		t.Errorf("steps %+v", fixture.steps)
	}
	if len(fixture.askedPM) != 1 || fixture.askedPM[0].Question != "之前選過哪個格式？" {
		t.Errorf("asked the PM %+v", fixture.askedPM)
	}
	if len(fixture.asked) != 1 || fixture.asked[0].Question != "要刪舊檔嗎？" ||
		!slices.Equal(fixture.asked[0].Options, []StudioOption{{Label: "刪", Description: "省空間"}, {Label: "留"}}) {
		t.Errorf("asked %+v", fixture.asked)
	}
	if len(fixture.spawned) != 1 || fixture.spawned[0].Task != "查 docs" || fixture.spawned[0].Model == nil || *fixture.spawned[0].Model != "opus" || fixture.spawned[0].Effort != nil {
		t.Errorf("spawned %+v", fixture.spawned)
	}
	if len(fixture.events) != 2 || fixture.events[0].Kind != "blocked" || fixture.events[0].Summary != "找不到檔" || fixture.events[1].Kind != "done" {
		t.Errorf("events %+v", fixture.events)
	}
	if !slices.Equal(fixture.calls, []string{"say", "task_new", "task_new", "task_send", "report", "steps", "event", "ask_pm", "ask", "spawn", "sub_event"}) {
		t.Errorf("calls %v", fixture.calls)
	}
}

// Feature: 工作室工具
//
//	Scenario: token 一撤銷就沒有工具可用，呼叫也失敗；撤銷可以重複呼叫
//	  Given PM、worker 與子 worker 的 token
//	  When 撤銷（PM 兩次），再列工具與呼叫
//	  Then 都沒有工具，呼叫是錯誤，處理函式沒被呼叫
//
// spectra-scenario: studios / Stop a task with a sub-worker
func Test_Studio_RevokedTokenOffersNothing(t *testing.T) {
	fixture := newStudioFixture(t)
	pm, endPM := fixture.pm()
	worker, endWorker := fixture.worker()
	sub, endSub := fixture.subWorker()
	endPM()
	endPM()
	endWorker()
	endSub()

	for name, token := range map[string]string{"pm": pm, "worker": worker, "sub-worker": sub} {
		if tools := toolNames(t, postAs(t, fixture.handler, token, listRequest)); len(tools) != 0 {
			t.Errorf("%s still offered %v", name, tools)
		}
		if fixture.runs.Known(token) {
			t.Errorf("the revoked %s token is still known", name)
		}
	}
	called := postAs(t, fixture.handler, pm, callRequest("studio_say", `{"body":"x"}`))
	evented := postAs(t, fixture.handler, sub, callRequest("studio_event", `{"kind":"done","summary":"x"}`))
	if !strings.Contains(called, `"error"`) || !strings.Contains(evented, `"error"`) || len(fixture.calls) != 0 {
		t.Fatalf("called %s, evented %s, handlers %v", called, evented, fixture.calls)
	}
}

// Feature: 工作室工具
//
//	Scenario: 角色工具與保留標題：每個角色允許的不在保留裡，其他角色的工具與一般工具都在保留裡
//	  Given PM、worker 與子 worker 的工具
//	  When 取角色允許的與保留的工具名稱
//	  Then 角色允許的不在保留裡；另一個角色的工具與 send_message、mytodo_add 在保留裡
//
// spectra-scenario: studios / PM cannot send messages
func Test_Studio_ReservedToolNames(t *testing.T) {
	cases := map[string]struct {
		role     []string
		reserved []string
	}{
		"pm":         {StudioPMTools(), []string{"studio_spawn", "studio_event", "studio_steps", "send_message", "mytodo_add"}},
		"worker":     {StudioWorkerTools(), []string{"studio_say", "studio_task_new", "studio_report", "send_message"}},
		"sub-worker": {StudioSubWorkerTools(), []string{"studio_spawn", "studio_steps", "studio_ask", "studio_say", "send_message"}},
	}
	for name, testCase := range cases {
		reserved := StudioReservedTools(testCase.role)
		for _, allowed := range testCase.role {
			if slices.Contains(reserved, allowed) {
				t.Errorf("%s: its own %s is reserved", name, allowed)
			}
		}
		for _, other := range testCase.reserved {
			if !slices.Contains(reserved, other) {
				t.Errorf("%s: %s is not reserved", name, other)
			}
		}
	}
}
