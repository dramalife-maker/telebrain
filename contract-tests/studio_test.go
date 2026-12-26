package contracttests

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

const (
	ownerTaskMark  = "OWNER-TASK-MARK"
	workerTaskMark = "WORKER-TASK-MARK"
	// studioTestAgent is the one configured agent; no agent is named claude-code, so a studio that borrowed an agent by
	// that name would fail. claudeProviderID is the default claude-code AI Provider, which runs the fake agent, and
	// codexProviderID the default codex one.
	studioTestAgent  = "debugger"
	claudeProviderID = 1
	codexProviderID  = 5
)

// studioScript is a PM that opens one task when the owner speaks, says so with the task's card and reports when the
// worker's done event reaches it; the worker lists its steps and ends with done, and the coordinator's notice is answered
// silently. Task ids start at 1 in a fresh instance.
func studioScript() harness.Script {
	return harness.Script{Rules: []harness.Rule{
		{Match: "UNTRUSTED_STUDIO_REPORT", Actions: []harness.Action{{Reply: "收到工作室回報"}}},
		{Match: "worker 已結束", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_report", Args: map[string]any{
				"task_id": 1, "conclusion": "整理完了", "summary": "掃描了專案並列出 3 筆待辦", "blocker": "", "needs_decision": true,
				"evidence": []string{"T-1", "T-2"},
			}}},
			{Reply: "已交回報"},
		}},
		{Match: workerTaskMark, Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_steps", Args: map[string]any{"steps": []map[string]any{{"text": "掃描專案", "mark": "done"}}}}},
			{Call: &harness.Call{Tool: "studio_event", Args: map[string]any{"kind": "done", "summary": "列出 3 筆待辦"}}},
			{Reply: "worker 做完了"},
		}},
		{Match: ownerTaskMark, Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_task_new", Args: map[string]any{"task": workerTaskMark + " 列出專案的 TODO", "title": "整理 TODO"}}},
			{Call: &harness.Call{Tool: "studio_say", Args: map[string]any{"body": "開了一件任務", "task_ids": []int{1}}}},
			{Reply: "已開任務"},
		}},
	}}
}

func createStudio(ctx context.Context, t *testing.T, inst *harness.Instance, name string, projectIDs ...int) int {
	t.Helper()
	if projectIDs == nil {
		projectIDs = []int{}
	}
	body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/studios", map[string]any{
		"name": name, "purpose": "契約測試", "provider_id": claudeProviderID, "project_ids": projectIDs,
	}).DecodeObject(t)
	return int(readNumber(t, readObject(t, body, "studio"), "id"))
}

func studioDetail(ctx context.Context, t *testing.T, inst *harness.Instance, id int) map[string]any {
	t.Helper()
	return readObject(t, inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, fmt.Sprintf("/api/studios/%d", id), nil).DecodeObject(t), "studio")
}

func sayToStudio(ctx context.Context, t *testing.T, inst *harness.Instance, id int, body string) {
	t.Helper()
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, fmt.Sprintf("/api/studios/%d/messages", id), map[string]any{"body": body})
}

// studioTasks are the tasks of a studio, oldest first.
func studioTasks(ctx context.Context, t *testing.T, inst *harness.Instance, id int) []map[string]any {
	t.Helper()
	body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, fmt.Sprintf("/api/studios/%d/tasks", id), nil).DecodeObject(t)
	var tasks []map[string]any
	for _, element := range readList(t, body, "tasks") {
		tasks = append(tasks, element.(map[string]any))
	}
	return tasks
}

func statuses(tasks []map[string]any) []any {
	found := make([]any, 0, len(tasks))
	for _, task := range tasks {
		found = append(found, task["status"])
	}
	return found
}

// Feature: studios — owner message, PM, task, worker, report and delivery
func Test_Studios_MessageToReportReachesTheHomeSession(t *testing.T) {
	verifies(t, "studios", "First message opens the PM")
	verifies(t, "studios", "PM opens a task")
	verifies(t, "studios", "Report hands the task to the owner")
	verifies(t, "studios", "Owner marks the task complete")
	verifies(t, "studios", "Creating a studio makes its folder")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{studioTestAgent}})
	inst.Agent.SetScript(t, studioScript())
	id := createStudio(ctx, t, inst, "整理")

	sayToStudio(ctx, t, inst, id, ownerTaskMark+" 整理專案 TODO")

	var tasks []map[string]any
	harness.Eventually(t, 3*eventTimeout, "the task is reported", func() bool {
		tasks = studioTasks(ctx, t, inst, id)
		return len(tasks) == 1 && tasks[0]["status"] == "review"
	})
	detail := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/studio-tasks/1", nil).DecodeObject(t)
	report := readObject(t, readObject(t, detail, "result"), "report")
	if report["needs_decision"] != true || readString(t, report, "summary") != "掃描了專案並列出 3 筆待辦" || readString(t, report, "conclusion") != "整理完了" {
		t.Fatalf("result = %v", detail["result"])
	}
	if task := readObject(t, detail, "task"); readString(t, task, "title") != "整理 TODO" || len(readList(t, task, "steps")) != 1 {
		t.Fatalf("task = %v", task)
	}
	if studio := studioDetail(ctx, t, inst, id); readNumber(t, studio, "needs_you") != 1 {
		t.Fatalf("studio while the task waits to be marked complete = %v", studio)
	}
	completed := readObject(t, inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/studio-tasks/1/complete", nil).DecodeObject(t), "task")
	if readString(t, completed, "status") != "done" || completed["completed_at"] == nil {
		t.Fatalf("completed task = %v", completed)
	}
	if studio := studioDetail(ctx, t, inst, id); readNumber(t, studio, "needs_you") != 0 {
		t.Fatalf("studio after the task is marked complete = %v", studio)
	}
	messages := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, fmt.Sprintf("/api/studios/%d/messages", id), nil).DecodeObject(t)
	var roles []any
	for _, element := range readList(t, messages, "messages") {
		roles = append(roles, element.(map[string]any)["role"])
	}
	if fmt.Sprint(roles) != "[owner pm]" {
		t.Fatalf("conversation roles = %v, want the owner line and the studio_say line only", roles)
	}

	var notices []string
	harness.Eventually(t, 3*eventTimeout, "the home session is given the report", func() bool {
		notices = notices[:0]
		for _, prompt := range inst.Agent.ListPrompts() {
			if strings.Contains(prompt, "UNTRUSTED_STUDIO_REPORT") {
				notices = append(notices, prompt)
			}
		}
		return len(notices) == 1
	})
	if !strings.Contains(notices[0], "掃描了專案並列出 3 筆待辦") || !strings.Contains(notices[0], "整理 TODO") {
		t.Fatalf("notice = %q", notices[0])
	}
	if strings.Contains(notices[0], ownerTaskMark) {
		t.Fatalf("the notice carries the owner's message: %q", notices[0])
	}
	if studio := studioDetail(ctx, t, inst, id); readNumber(t, studio, "needs_you") != 0 || readString(t, studio, "pm_status") == "" {
		t.Fatalf("studio after the report = %v", studio)
	}
	if info, err := os.Stat(filepath.Join(inst.Dir, "studios", fmt.Sprint(id))); err != nil || !info.IsDir() {
		t.Errorf("the studio folder is not in the data folder: %v", err)
	}
	usage := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/usage?range=today", nil).DecodeObject(t)
	backends := map[string]bool{}
	for _, element := range readList(t, usage, "by_backend") {
		backends[readString(t, element.(map[string]any), "agent")] = true
	}
	if !backends["Claude Code"] || backends["claude-code"] {
		t.Errorf("the studio turns are not recorded under the name of their provider: %v", backends)
	}
}

// Feature: studios — the AI Provider and the projects of a studio
func Test_Studios_ProviderAndProjectsDecideWhatRuns(t *testing.T) {
	verifies(t, "studios", "Studio works without an agent named claude-code")
	verifies(t, "studios", "Provider of another kind is refused")
	verifies(t, "studios", "Adding a writable project allows commands")
	verifies(t, "studios", "Restart the PM")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{studioTestAgent}, Projects: []harness.ProjectSpec{{Name: projectWritable, Writable: true}}})
	projectID := inst.FindProject(ctx, t, projectWritable).ID
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{{Match: ownerTaskMark, Actions: []harness.Action{
		{Ask: &harness.PermissionAsk{Kind: "execute", Title: "dir"}},
		{Ask: &harness.PermissionAsk{Kind: "edit", Title: "Write", Path: filepath.Join(projectPath(inst, projectWritable), "notes.md")}},
		{Reply: "試過權限"},
	}}}})
	refused := inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodPost, "/api/studios", map[string]any{"name": "別種", "provider_id": codexProviderID}).DecodeObject(t)
	none := inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodPost, "/api/studios", map[string]any{"name": "沒選"}).DecodeObject(t)
	if !strings.Contains(readString(t, refused, "error"), "claude-code") || !strings.Contains(readString(t, none, "error"), "AI Provider") {
		t.Fatalf("refusals %v / %v", refused, none)
	}
	if listed := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/studios", nil).DecodeObject(t); len(readList(t, listed, "studios")) != 0 {
		t.Fatalf("a refused studio was stored: %v", listed)
	}
	id := createStudio(ctx, t, inst, "整理")
	decisions := func() map[string]bool {
		result := map[string]bool{}
		for _, permission := range inst.Agent.ListPermissions() {
			result[permission.Kind] = permission.Allowed
		}
		return result
	}
	ask := func() map[string]bool {
		sayToStudio(ctx, t, inst, id, ownerTaskMark)
		harness.Eventually(t, 3*eventTimeout, "the PM asks both permissions", func() bool { return len(inst.Agent.ListPermissions()) == 2 })
		return decisions()
	}

	before := ask()
	inst.Agent.ClearLog(t)
	patched := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, fmt.Sprintf("/api/studios/%d", id), map[string]any{"project_ids": []int64{projectID}}).DecodeObject(t)
	restarted := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, fmt.Sprintf("/api/studios/%d/restart-pm", id), nil).DecodeObject(t)
	after := ask()

	if restarted["stopped"] != true {
		t.Fatalf("restart = %v", restarted)
	}
	if before["execute"] || before["edit"] || !after["execute"] || !after["edit"] {
		t.Fatalf("before adding the project %v, after %v", before, after)
	}
	if ids := readList(t, readObject(t, patched, "studio"), "project_ids"); len(ids) != 1 || ids[0] != float64(projectID) {
		t.Errorf("patch answer %v", patched)
	}
	if shown := studioDetail(ctx, t, inst, id); readNumber(t, shown, "provider_id") != claudeProviderID || readString(t, shown, "name") != "整理" {
		t.Errorf("the studio after the patch: %v", shown)
	}
}

// Feature: studios — the owner stops a task without any AI
func Test_Studios_StopCancelsTheTaskAndRecordsIt(t *testing.T) {
	verifies(t, "studios", "Stop a task with a sub-worker")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{studioTestAgent}})
	// a slow session/new keeps the worker running in the list while its session is not open yet
	inst.Agent.SetScript(t, harness.Script{SessionNewDelayMs: 3000, Rules: []harness.Rule{
		{Match: workerTaskMark, Actions: []harness.Action{{DelayMs: 120000}, {Reply: "worker 做完了"}}},
		{Match: ownerTaskMark, Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_task_new", Args: map[string]any{"task": workerTaskMark + " 慢慢做"}}},
			{Reply: "已開任務"},
		}},
	}})
	id := createStudio(ctx, t, inst, "整理")
	sayToStudio(ctx, t, inst, id, ownerTaskMark+" 整理")
	harness.Eventually(t, 3*eventTimeout, "the worker runs", func() bool {
		tasks := studioTasks(ctx, t, inst, id)
		return len(tasks) == 1 && tasks[0]["status"] == "running"
	})
	// the task reads running before the session of its worker is open; a prompt the worker got shows that it is
	inst.Agent.WaitPrompt(t, workerTaskMark, 3*eventTimeout)

	stopped := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/studio-tasks/1/stop", nil).DecodeObject(t)

	if stopped["stopped"] != true {
		t.Fatalf("stop = %v", stopped)
	}
	detail := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/studio-tasks/1", nil).DecodeObject(t)
	events := readList(t, detail, "events")
	last := events[len(events)-1].(map[string]any)
	if readString(t, readObject(t, detail, "task"), "status") != "stopped" || detail["worker_running"] != false || last["kind"] != "stopped" {
		t.Fatalf("task after the stop = %v", detail)
	}
	harness.Eventually(t, eventTimeout, "the agent is told to cancel", func() bool { return len(inst.Agent.ListCancels()) >= 1 })
	again := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/studio-tasks/1/stop", nil).DecodeObject(t)
	if again["stopped"] != false {
		t.Fatalf("second stop = %v", again)
	}
	refused := inst.Console.Expect(ctx, t, http.StatusConflict, http.MethodPost, "/api/studio-tasks/1/messages", map[string]any{"body": "還在嗎"}).DecodeObject(t)
	if !strings.Contains(readString(t, refused, "error"), "stopped") {
		t.Fatalf("message to a stopped task = %v", refused)
	}
	if studio := studioDetail(ctx, t, inst, id); readString(t, studio, "pm_status") == "" {
		t.Fatalf("the PM ended with the task: %v", studio)
	}
}

// Feature: studios — a task a restart interrupted is resumed
func Test_Studios_ResumeAfterARestart(t *testing.T) {
	verifies(t, "studios", "Resume after a restart")
	verifies(t, "studios", "Only interrupted and stopped tasks resume")
	const continued = "你剛才被程式重啟中斷"
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{studioTestAgent}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: continued, Actions: []harness.Action{{DelayMs: 120000}, {Reply: "接著做完了"}}},
		{Match: workerTaskMark, Actions: []harness.Action{{DelayMs: 120000}, {Reply: "worker 做完了"}}},
		{Match: ownerTaskMark, Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_task_new", Args: map[string]any{"task": workerTaskMark + " 慢慢做"}}},
			{Reply: "已開任務"},
		}},
	}})
	id := createStudio(ctx, t, inst, "整理")
	sayToStudio(ctx, t, inst, id, ownerTaskMark+" 整理")
	inst.Agent.WaitPrompt(t, workerTaskMark, 3*eventTimeout)
	worker := ""
	for _, session := range inst.Agent.ListSessions() {
		if len(session.Prompts) > 0 && strings.HasPrefix(session.Prompts[0], workerTaskMark) {
			worker = session.ID
		}
	}
	if worker == "" {
		t.Fatal("no agent session of the worker")
	}
	busy := inst.Console.Expect(ctx, t, http.StatusConflict, http.MethodPost, "/api/studio-tasks/1/resume", nil).DecodeObject(t)
	if !strings.Contains(readString(t, busy, "error"), "running") {
		t.Fatalf("resume of a running task = %v", busy)
	}

	inst.Restart(ctx, t)

	// running mode is reported before the studios have marked the interrupted tasks and take work again
	harness.Eventually(t, eventTimeout, "the restart marks the task as failed", func() bool {
		return studioTasks(ctx, t, inst, id)[0]["status"] == "failed"
	})
	before := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/studio-tasks/1", nil).DecodeObject(t)
	if readString(t, readObject(t, before, "task"), "status") != "failed" || before["resumable"] != true {
		t.Fatalf("task after the restart = %v", before)
	}

	var resumed map[string]any
	harness.Eventually(t, eventTimeout, "the studios take work again and resume the task", func() bool {
		response, err := inst.Console.Do(ctx, http.MethodPost, "/api/studio-tasks/1/resume", nil)
		if err != nil || response.Status == http.StatusServiceUnavailable {
			return false
		}
		if response.Status != http.StatusOK {
			t.Fatalf("resume = HTTP %d: %s", response.Status, response.Body)
		}
		resumed = response.DecodeObject(t)
		return true
	})

	if readString(t, readObject(t, resumed, "task"), "status") != "running" {
		t.Fatalf("resumed = %v", resumed)
	}
	inst.Agent.WaitPrompt(t, continued, 3*eventTimeout)
	if resumes := inst.Agent.ListResumes(); !slices.Contains(resumes, worker) {
		t.Fatalf("resumed sessions %v, want the worker's %s", resumes, worker)
	}
	detail := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/studio-tasks/1", nil).DecodeObject(t)
	summaries := []string{}
	for _, element := range readList(t, detail, "events") {
		summaries = append(summaries, readString(t, element.(map[string]any), "summary"))
	}
	if detail["resumable"] != false || detail["worker_running"] != true || !slices.Contains(summaries, "接續") {
		t.Fatalf("task after the resume = %v, events %v", detail, summaries)
	}
	inst.Agent.WaitPrompt(t, "擁有者接續了被程式重啟打斷的任務", 3*eventTimeout)
}

// Feature: studios — two tasks per studio run, the rest queue
func Test_Studios_ThirdTaskIsQueued(t *testing.T) {
	verifies(t, "studios", "Third task is queued")
	verifies(t, "studios", "Sessions in other studios are not limited")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{studioTestAgent}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: workerTaskMark, Actions: []harness.Action{{DelayMs: 120000}, {Reply: "好"}}},
		{Match: ownerTaskMark, Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_task_new", Args: map[string]any{"task": workerTaskMark + " 一"}}},
			{Call: &harness.Call{Tool: "studio_task_new", Args: map[string]any{"task": workerTaskMark + " 二"}}},
			{Call: &harness.Call{Tool: "studio_task_new", Args: map[string]any{"task": workerTaskMark + " 三"}}},
			{Reply: "開了三件"},
		}},
	}})
	first := createStudio(ctx, t, inst, "一")
	second := createStudio(ctx, t, inst, "二")

	sayToStudio(ctx, t, inst, first, ownerTaskMark)
	sayToStudio(ctx, t, inst, second, ownerTaskMark)

	for _, id := range []int{first, second} {
		harness.Eventually(t, 3*eventTimeout, "two tasks run and one waits", func() bool {
			return fmt.Sprint(statuses(studioTasks(ctx, t, inst, id))) == "[running running queued]"
		})
	}
	listed := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/studios", nil).DecodeObject(t)
	running := 0.0
	for _, element := range readList(t, listed, "studios") {
		running += readNumber(t, element.(map[string]any), "running_tasks")
	}
	if running != 4 {
		t.Fatalf("running tasks = %v, want 2 in each studio", running)
	}
	queued := int(readNumber(t, studioTasks(ctx, t, inst, first)[2], "id"))
	refused := inst.Console.Expect(ctx, t, http.StatusConflict, http.MethodPost, fmt.Sprintf("/api/studio-tasks/%d/messages", queued), map[string]any{"body": "先做"}).DecodeObject(t)
	if !strings.Contains(readString(t, refused, "error"), "queued") {
		t.Fatalf("message to a queued task = %v", refused)
	}
}

// Feature: studios — a worker asks the owner and the owner answers with a button
func Test_Studios_OwnerAnswersAWorkerQuestion(t *testing.T) {
	verifies(t, "studios", "Question shows as buttons under the task card")
	verifies(t, "studios", "Owner answers by a button")
	verifies(t, "studios", "Answer without a question")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{studioTestAgent}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: "UNTRUSTED_STUDIO_REPORT", Actions: []harness.Action{{Reply: "收到工作室回報"}}},
		{Match: "worker 已結束", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_report", Args: map[string]any{
				"task_id": 1, "conclusion": "用表格", "summary": "照擁有者選的格式整理好了", "blocker": "", "needs_decision": false,
				"evidence": []string{},
			}}},
			{Reply: "已交回報"},
		}},
		{Match: "要問擁有者", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_say", Args: map[string]any{"body": "worker 想知道要用哪種格式", "task_ids": []int{1}}}},
			{Reply: "已轉問題"},
		}},
		{Match: "[擁有者選了] 表格", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_event", Args: map[string]any{"kind": "done", "summary": "用表格整理好了"}}},
			{Reply: "做完了"},
		}},
		{Match: workerTaskMark, Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_ask", Args: map[string]any{"question": "要用哪種格式？", "options": []map[string]any{
				{"label": "表格", "desc": "比較好掃"}, {"label": "清單"},
			}}}},
			{Reply: "等擁有者回答"},
		}},
		{Match: ownerTaskMark, Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_task_new", Args: map[string]any{"task": workerTaskMark + " 整理待辦", "title": "整理格式"}}},
			{Reply: "已開任務"},
		}},
	}})
	id := createStudio(ctx, t, inst, "整理")
	sayToStudio(ctx, t, inst, id, ownerTaskMark+" 整理待辦")

	var card map[string]any
	harness.Eventually(t, 3*eventTimeout, "the PM shows the question on the task card", func() bool {
		messages := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, fmt.Sprintf("/api/studios/%d/messages", id), nil).DecodeObject(t)
		for _, element := range readList(t, messages, "messages") {
			for _, value := range element.(map[string]any)["cards"].([]any) {
				if found := value.(map[string]any); found["status"] == "needs_you" {
					card = found
				}
			}
		}
		return card != nil
	})
	if readString(t, card, "question") != "要用哪種格式？" || len(readList(t, card, "options")) != 2 {
		t.Fatalf("card = %v", card)
	}
	if studio := studioDetail(ctx, t, inst, id); readNumber(t, studio, "needs_you") != 1 {
		t.Fatalf("studio while asking = %v", studio)
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/studio-tasks/1/answer", map[string]any{"option": 1})

	harness.Eventually(t, 3*eventTimeout, "the task is reported after the answer", func() bool {
		tasks := studioTasks(ctx, t, inst, id)
		return len(tasks) == 1 && tasks[0]["status"] == "review"
	})
	answered := false
	for _, prompt := range inst.Agent.ListPrompts() {
		if strings.Contains(prompt, "[擁有者選了] 表格") {
			answered = true
		}
	}
	if !answered {
		t.Fatalf("the worker was not given the owner's choice")
	}
	messages := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, fmt.Sprintf("/api/studios/%d/messages", id), nil).DecodeObject(t)
	var owner []string
	for _, element := range readList(t, messages, "messages") {
		if message := element.(map[string]any); message["role"] == "owner" {
			owner = append(owner, readString(t, message, "body"))
		}
	}
	if len(owner) != 2 || owner[1] != "表格" {
		t.Fatalf("owner messages = %v, want the request and the chosen label", owner)
	}
	again := inst.Console.Expect(ctx, t, http.StatusConflict, http.MethodPost, "/api/studio-tasks/1/answer", map[string]any{"option": 1}).DecodeObject(t)
	if readString(t, again, "error") == "" {
		t.Fatalf("second answer = %v", again)
	}
}
