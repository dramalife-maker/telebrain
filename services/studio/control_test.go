package studio_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/domain/agent"
	studiodomain "telebrain/domain/studio"
)

// stoppedEventID is the id of the stopped event of a session, 0 when it has none.
func (h *harness) stoppedEventID(sessionID int64) int64 {
	for _, event := range h.events(sessionID) {
		if event.Kind == studiodomain.EventStopped {
			return event.ID
		}
	}
	return 0
}

// sessionByText is the session of a studio whose task text starts with prefix.
func (h *harness) sessionByText(studioID int64, prefix string) studiodomain.Session {
	h.t.Helper()
	for _, row := range h.sessionsOf(studioID) {
		if strings.HasPrefix(row.TaskText, prefix) {
			return row
		}
	}
	h.t.Fatalf("no session for %q", prefix)
	return studiodomain.Session{}
}

// Feature: 停止任務
//
//	Scenario: 停止任務先停子 worker 再停 worker，不經過 AI；任務 stopped、PM 收到通知、排隊的下一件開始；再停一次回 false
//	  Given 任務一的 worker 開了一個子 worker，兩個都在跑；任務二、三，三在排隊
//	  When 擁有者停止任務一，再停一次
//	  Then 子 worker 的 stopped 事件比 worker 的早，兩個都 stopped 並被取消；任務一 stopped、事件「被擁有者停止」；PM 收到停止通知；任務三開始；第二次 false
//
// spectra-scenario: studios / Stop a task with a sub-worker
func Test_Control_StopATaskWithASubWorker(t *testing.T) {
	h := newHarness(t)
	h.useScripts(once("開三件", func(session *fakeSession) {
		for _, task := range []string{"任務一", "任務二", "任務三"} {
			h.call(session, "studio_task_new", `{"task":"`+task+`"}`)
		}
	}), func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "任務一") {
			h.call(session, "studio_spawn", `{"task":"子任務"}`)
		}
		return session.hold(ctx, nil)
	}, holdTurn)
	created := h.newStudio("整理")
	h.say(created.ID, "開三件")
	worker := h.waitWorker("任務一")
	sub := h.waitWorker("子任務")
	h.waitFor("task 3 to queue", func() bool { return h.statusOf(3) == studiodomain.TaskQueued })
	workerRow, subRow := h.sessionByText(created.ID, "任務一"), h.sessionByText(created.ID, "子任務")

	stopped, err := h.manager.StopTask(h.ctx, 1)
	again, againErr := h.manager.StopTask(h.ctx, 1)
	h.waitWorker("任務三")
	pm := h.waitRole(rolePM, 1)
	h.waitPrompt(pm, "擁有者停止了任務 #1")

	if !stopped || err != nil || again || againErr != nil {
		t.Fatalf("stopped %v %v, again %v %v", stopped, err, again, againErr)
	}
	subStop, workerStop := h.stoppedEventID(subRow.ID), h.stoppedEventID(workerRow.ID)
	if subStop == 0 || workerStop == 0 || subStop > workerStop || h.session(subRow.ID).Status != studiodomain.SessionStopped || h.session(workerRow.ID).Status != studiodomain.SessionStopped {
		t.Fatalf("sub-worker stop %d, worker stop %d, sessions %+v / %+v", subStop, workerStop, h.session(subRow.ID), h.session(workerRow.ID))
	}
	if !worker.closed.Load() || !sub.closed.Load() {
		t.Error("an agent session was not closed")
	}
	task := h.task(1)
	events := h.taskEvents(1)
	if task.Status != studiodomain.TaskStopped || !slices.ContainsFunc(events, func(event studiodomain.Event) bool {
		return event.Summary == "被擁有者停止" && event.SessionID == 0
	}) {
		t.Errorf("task %+v, events %+v", task, events)
	}
}

// Feature: 刪除任務
//
//	Scenario: 刪除進行中的任務先停掉它的 session，再刪任務與它的紀錄；PM 對話加一行系統訊息、PM 收到通知；排隊的下一件開始。刪除排隊中的任務不開 worker
//	  Given 任務一、二在跑，三、四在排隊
//	  When 擁有者刪除任務四，再刪除任務一
//	  Then 任務一與四都不見；任務一的 worker 被取消；PM 對話有「任務「任務一」已刪除。」；任務三開始，沒有任務四的 worker
//
// spectra-scenario: studios / Delete a running task
// spectra-scenario: studios / Delete a queued task
func Test_Control_DeleteTasks(t *testing.T) {
	h := newHarness(t)
	h.useScripts(once("開四件", func(session *fakeSession) {
		for _, task := range []string{"任務一", "任務二", "任務三", "任務四"} {
			h.call(session, "studio_task_new", `{"task":"`+task+`"}`)
		}
	}), holdTurn, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開四件")
	first := h.waitWorker("任務一")
	h.waitFor("task 4 to queue", func() bool { return h.statusOf(4) == studiodomain.TaskQueued })

	queuedErr := h.manager.DeleteTask(h.ctx, 4)
	runningErr := h.manager.DeleteTask(h.ctx, 1)
	h.waitWorker("任務三")
	pm := h.waitRole(rolePM, 1)
	h.waitPrompt(pm, "擁有者刪除了任務 #1「任務一」")

	if queuedErr != nil || runningErr != nil {
		t.Fatalf("delete queued %v, running %v", queuedErr, runningErr)
	}
	if _, err := h.repo.Task(h.ctx, 1); !errors.Is(err, studiodomain.ErrNotFound) {
		t.Errorf("task 1 %v", err)
	}
	if _, err := h.repo.Task(h.ctx, 4); !errors.Is(err, studiodomain.ErrNotFound) {
		t.Errorf("task 4 %v", err)
	}
	if !first.closed.Load() || len(h.tasks(created.ID)) != 2 {
		t.Errorf("worker closed %v, tasks %+v", first.closed.Load(), h.tasks(created.ID))
	}
	if !slices.ContainsFunc(h.messages(created.ID), func(message studiodomain.Message) bool {
		return message.Role == studiodomain.MessageSystem && message.Body == "任務「任務一」已刪除。"
	}) {
		t.Errorf("messages %+v", h.messages(created.ID))
	}
	for _, session := range h.withRole(roleWorker) {
		if strings.HasPrefix(session.promptTexts()[0], "任務四") {
			t.Error("the deleted queued task started")
		}
	}
}

// Feature: 任務頁
//
//	Scenario: 擁有者在任務頁改標題；空白的標題被拒
//	  Given 一件任務
//	  When 改成「新標題」，再改成空白
//	  Then 第一次成功、標題變了；第二次 ErrTitle、標題不變
//
// spectra-scenario: studios / Rename from the task page
func Test_Control_RenameATask(t *testing.T) {
	h := newHarness(t)
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO","title":"TODO"}`, &answers{}), holdTurn, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開任務")
	h.waitWorker("整理 TODO")

	renamed, err := h.manager.RenameTask(h.ctx, 1, "  新標題 ")
	_, blank := h.manager.RenameTask(h.ctx, 1, "  ")

	if err != nil || renamed.Title != "新標題" || !errors.Is(blank, studiodomain.ErrTitle) || h.task(1).Title != "新標題" {
		t.Fatalf("renamed %+v %v, blank %v, task %+v", renamed, err, blank, h.task(1))
	}
}

// Feature: 時限
//
//	Scenario: worker 跑滿 60 分鐘（不算等擁有者的時間）就停掉它與它的子 worker，任務 failed「逾時」，PM 收到通知
//	  Given worker 開了一個子 worker 後問擁有者
//	  When 等了 120 分鐘才回答，再過 59 分鐘檢查、再過 2 分鐘檢查
//	  Then 等的時候與 59 分鐘時都沒逾時；61 分鐘時子 worker 先 stopped、worker failed、任務 failed「逾時」、PM 收到通知
//
// spectra-scenario: studios / Waiting for the owner does not count
// spectra-scenario: studios / Worker times out with its sub-worker
func Test_Control_WorkerTimesOutWithoutTheWait(t *testing.T) {
	h := newHarness(t)
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO"}`, &answers{}), func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "整理 TODO") {
			h.call(session, "studio_spawn", `{"task":"子任務"}`)
			h.call(session, "studio_ask", `{"question":"要合併嗎","options":[{"label":"要"},{"label":"不要"}]}`)
			return nil
		}
		return session.hold(ctx, nil)
	}, holdTurn)
	created := h.newStudio("整理")
	h.say(created.ID, "開任務")
	h.waitWorker("子任務")
	h.waitFor("the question", func() bool { return h.statusOf(1) == studiodomain.TaskNeedsYou })

	h.clock.Advance(120 * time.Minute)
	h.manager.CheckTimeouts(h.ctx)
	whileWaiting := h.task(1).Status
	if _, err := h.manager.Answer(h.ctx, 1, 0); err != nil {
		t.Fatal(err)
	}
	h.clock.Advance(59 * time.Minute)
	h.manager.CheckTimeouts(h.ctx)
	beforeTheLimit := h.task(1).Status
	h.clock.Advance(2 * time.Minute)
	h.manager.CheckTimeouts(h.ctx)
	pm := h.waitRole(rolePM, 1)
	h.waitPrompt(pm, "逾時")

	if whileWaiting != studiodomain.TaskNeedsYou || beforeTheLimit != studiodomain.TaskRunning {
		t.Fatalf("while waiting %q, at 59 minutes %q", whileWaiting, beforeTheLimit)
	}
	worker, sub := h.sessionByText(created.ID, "整理 TODO"), h.sessionByText(created.ID, "子任務")
	events := h.taskEvents(1)
	if task := h.task(1); task.Status != studiodomain.TaskFailed || events[len(events)-1].Summary != "逾時" {
		t.Fatalf("task %+v, events %+v", task, events)
	}
	if worker.Status != studiodomain.SessionFailed || sub.Status != studiodomain.SessionStopped || h.stoppedEventID(sub.ID) == 0 {
		t.Errorf("worker %+v, sub-worker %+v", worker, sub)
	}
}

// Feature: 重啟
//
//	Scenario: 啟動時把上次沒結束的 session 標 failed 並寫 interrupted、進行中的任務 failed；沒送達的回報與打斷的通知交給協調者；排隊的任務照常開始
//	  Given 資料庫裡有執行中的 PM 與一件任務的 worker、一件排隊的任務，和一筆沒送達的回報
//	  When 啟動 manager，再 Recover 一次
//	  Then PM 與 worker failed、各有一個 interrupted；進行中的任務 failed；協調者被叫；排隊的任務沒有被打斷；第二次 Recover 沒有新事件
//
// spectra-scenario: studios / Task interrupted by a restart
// spectra-scenario: studios / Undelivered report is sent after a restart
func Test_Control_RestartInterruptsRunningSessions(t *testing.T) {
	h := newHarness(t, func(options *harnessOptions) { options.unstarted = true })
	now := h.clock.Now()
	created, err := h.repo.CreateStudio(h.ctx, studiodomain.Draft{Name: "整理", ProviderID: claudeProviderID}, now)
	if err != nil {
		t.Fatal(err)
	}
	pm, _ := h.repo.OpenSession(h.ctx, studiodomain.NewSession{StudioID: created.ID, Role: studiodomain.RolePM, TaskText: "工作室 PM"}, now)
	running, _ := h.repo.CreateTask(h.ctx, studiodomain.NewTask{StudioID: created.ID, Title: "進行中", TaskText: "進行中的任務"}, pm.ID, now)
	started, _, err := h.repo.StartNext(h.ctx, created.ID, studiodomain.DefaultLimits, now)
	if err != nil {
		t.Fatal(err)
	}
	report := `{"conclusion":"舊回報","summary":"x","blocker":"","needs_decision":false,"evidence":[]}`
	if _, err := h.repo.AppendEvent(h.ctx, studiodomain.Event{StudioID: created.ID, SessionID: pm.ID, Kind: studiodomain.EventReport, Summary: "舊回報", ReportJSON: &report, Notify: true, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(h.manager.Start(h.ctx))
	interruptedEvents := func() int {
		count := 0
		for _, id := range []int64{pm.ID, started.Worker.ID} {
			for _, event := range h.events(id) {
				if event.Kind == studiodomain.EventInterrupted {
					count++
				}
			}
		}
		return count
	}
	first := interruptedEvents()
	again := h.manager.Recover(h.ctx)

	if again != nil || first != 2 || interruptedEvents() != 2 {
		t.Fatalf("recover again %v, interrupted events %d then %d", again, first, interruptedEvents())
	}
	for _, id := range []int64{pm.ID, started.Worker.ID} {
		if row := h.session(id); row.Status != studiodomain.SessionFailed || row.Running() {
			t.Errorf("session %d: %+v", id, row)
		}
	}
	if task := h.task(running.ID); task.Status != studiodomain.TaskFailed {
		t.Errorf("running task %+v", task)
	}
	h.waitFor("the coordinator to be asked", func() bool { return h.notifier.calls.Load() > 0 })
	pending, _ := h.notices.Pending(h.ctx)
	if len(pending) == 0 || pending[0].Event.Kind != studiodomain.EventReport {
		t.Errorf("pending notices %+v", pending)
	}
}

// Feature: 清理
//
//	Scenario: 清理先刪 7 天前的 worker 輸出，再刪 90 天前的 PM 對話與事件；工作室不刪
//	  Given 一件任務的 worker 有 8 天前與 1 天前的輸出，PM 對話有 91 天前與 10 天前的話
//	  When 清理
//	  Then 只剩 1 天前的輸出與 10 天前的話，工作室還在
//
// spectra-scenario: studios / Old output is removed first
func Test_Control_PruneRemovesOldOutputFirst(t *testing.T) {
	h := newHarness(t)
	created := h.newStudio("整理")
	now := h.clock.Now()
	pm, _ := h.repo.OpenSession(h.ctx, studiodomain.NewSession{StudioID: created.ID, Role: studiodomain.RolePM, TaskText: "工作室 PM"}, now.AddDate(0, 0, -9))
	if _, err := h.repo.CreateTask(h.ctx, studiodomain.NewTask{StudioID: created.ID, Title: "TODO", TaskText: "整理 TODO"}, pm.ID, now.AddDate(0, 0, -9)); err != nil {
		t.Fatal(err)
	}
	started, _, err := h.repo.StartNext(h.ctx, created.ID, studiodomain.DefaultLimits, now.AddDate(0, 0, -9))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []studiodomain.LogEntry{
		{SessionID: started.Worker.ID, Kind: studiodomain.LogText, Body: "舊輸出", CreatedAt: now.AddDate(0, 0, -8)},
		{SessionID: started.Worker.ID, Kind: studiodomain.LogText, Body: "新輸出", CreatedAt: now.AddDate(0, 0, -1)},
	} {
		if _, err := h.repo.AppendLog(h.ctx, entry); err != nil {
			t.Fatal(err)
		}
	}
	for _, message := range []studiodomain.Message{
		{StudioID: created.ID, Role: studiodomain.MessageOwner, Body: "舊話", CreatedAt: now.AddDate(0, 0, -91)},
		{StudioID: created.ID, Role: studiodomain.MessageOwner, Body: "新話", CreatedAt: now.AddDate(0, 0, -10)},
	} {
		if _, err := h.repo.AppendMessage(h.ctx, message); err != nil {
			t.Fatal(err)
		}
	}

	h.manager.Prune(h.ctx)

	logs, _ := h.repo.Logs(h.ctx, started.Task.ID, 0, 10)
	messages := h.messages(created.ID)
	if len(logs) != 1 || logs[0].Body != "新輸出" || len(messages) != 1 || messages[0].Body != "新話" {
		t.Fatalf("logs %+v, messages %+v", logs, messages)
	}
	if _, err := h.repo.Studio(h.ctx, created.ID); err != nil {
		t.Errorf("the studio was deleted: %v", err)
	}
}

// Feature: worker 輸出
//
//	Scenario: worker 的文字在工具呼叫、滿 400 字與回合結束時寫成一行輸出，工具呼叫寫一行工具名稱
//	  Given worker 在一個回合裡說「先讀檔」、呼叫工具 Read TODO.md、說 450 個字、說「讀完了」
//	  When 回合結束
//	  Then 輸出依序是「先讀檔」、工具「Read TODO.md」、450 字那行、「讀完了」
//
// spectra-scenario: studios / Output appears while the worker runs
func Test_Control_WorkerOutputIsKeptAsLines(t *testing.T) {
	h := newHarness(t)
	long := strings.Repeat("字", 450)
	release := make(chan struct{})
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO"}`, &answers{}), func(session *fakeSession, ctx context.Context, _ string) error {
		session.emit(agent.Event{Kind: agent.EventText, Text: "先讀檔"})
		session.emit(agent.Event{Kind: agent.EventTool, ToolKind: "read", ToolTitle: "Read TODO.md"})
		session.emit(agent.Event{Kind: agent.EventText, Text: long})
		session.emit(agent.Event{Kind: agent.EventText, Text: "讀完了"})
		return session.hold(ctx, release)
	}, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開任務")
	h.waitWorker("整理 TODO")

	logs := func() []studiodomain.LogEntry {
		entries, err := h.repo.Logs(h.ctx, 1, 0, 10)
		if err != nil {
			t.Fatal(err)
		}
		return entries
	}
	h.waitFor("three lines while the turn runs", func() bool { return len(logs()) == 3 })
	close(release)
	h.waitFor("the last line", func() bool { return len(logs()) == 4 })

	var got []string
	for _, entry := range logs() {
		got = append(got, string(entry.Kind)+":"+entry.Body)
	}
	want := []string{string(studiodomain.LogText) + ":先讀檔", string(studiodomain.LogTool) + ":Read TODO.md", string(studiodomain.LogText) + ":" + long, string(studiodomain.LogText) + ":讀完了"}
	if !slices.Equal(got, want) {
		t.Fatalf("output %q", got)
	}
}
