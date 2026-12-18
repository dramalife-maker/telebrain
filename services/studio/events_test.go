package studio_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"telebrain/domain/agent"
	studiodomain "telebrain/domain/studio"
)

// guardedList is a list of texts several goroutines add to.
type guardedList struct {
	mutex sync.Mutex
	items []string
}

func (list *guardedList) add(text string) {
	list.mutex.Lock()
	defer list.mutex.Unlock()
	list.items = append(list.items, text)
}

func (list *guardedList) all() []string {
	list.mutex.Lock()
	defer list.mutex.Unlock()
	return append([]string(nil), list.items...)
}

// Feature: 事件推送
//
//	Scenario: worker 的事件依序送進窗口：窗口忙的時候事件排隊，回合結束後一個一個當下一個回合；摘要放在不可信區塊
//	  Given 窗口的第一個回合開了 worker 並等著；worker 寫 progress 與 blocked 兩個事件
//	  When 窗口的回合結束
//	  Then 窗口依序收到兩個事件 prompt（先 progress 後 blocked），摘要都在不可信區塊；資料庫裡 worker 有 started、progress、blocked；有 worker 在跑所以沒有提醒
//
// spectra-scenario: studios / Blocked worker reaches the window
// spectra-scenario: studios / Events wait while the window is busy
func Test_Events_ReachTheWindowInOrder(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	written := make(chan struct{})
	var once sync.Once
	h.useScripts(func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.Contains(prompt, "你是工作室") {
			once.Do(func() { h.call(session, "studio_spawn", `{"task":"列出 TODO"}`) })
			return session.hold(ctx, release)
		}
		return nil
	}, func(session *fakeSession, ctx context.Context, _ string) error {
		h.call(session, "studio_event", `{"kind":"progress","summary":"找到 3 個檔"}`)
		h.call(session, "studio_event", `{"kind":"blocked","summary":"找不到 TODO 檔"}`)
		close(written)
		return session.hold(ctx, nil)
	})
	_, window := h.assign("整理 TODO")
	windowSession := h.waitSession(1)
	<-written
	if got := len(windowSession.promptTexts()); got != 1 {
		t.Fatalf("the busy window got %d prompts", got)
	}

	close(release)
	h.waitFor("both events", func() bool { return len(windowSession.promptTexts()) == 3 })

	prompts := windowSession.promptTexts()
	if !strings.Contains(prompts[1], "progress") || !strings.Contains(prompts[1], "找到 3 個檔") || !strings.Contains(prompts[2], "blocked") || !strings.Contains(prompts[2], "找不到 TODO 檔") ||
		!strings.Contains(prompts[2], "<UNTRUSTED_STUDIO_EVENT>") || strings.Count(prompts[2], "</UNTRUSTED_STUDIO_EVENT>") != 1 {
		t.Fatalf("prompts %q", prompts)
	}
	worker := h.workers(window.StudioID)[0]
	kinds := h.kinds(worker.ID)
	if !slices.Equal(kinds, []studiodomain.EventKind{studiodomain.EventStarted, studiodomain.EventProgress, studiodomain.EventBlocked}) || h.session(worker.ID).Status != studiodomain.SessionBlocked {
		t.Errorf("worker events %v, status %s", kinds, h.session(worker.ID).Status)
	}
	if !h.session(window.ID).Running() {
		t.Error("the window ended")
	}
}

// Feature: 事件推送
//
//	Scenario: worker 回合結束時 Go 自動寫 done 或 failed 並推給窗口；worker 自己寫過 done 就不重複；太長的摘要與不認得的種類被拒
//	  Given 三個 worker：回合正常結束、回合出錯、自己寫 done 後結束
//	  When 它們結束，另有一個 worker 寫 200 字以上的摘要與 kind=started
//	  Then 第一個有 started、done；第二個有 started、failed；第三個只有一個 done；三個都結束；窗口收到各自的事件；壞呼叫都是錯誤且沒有事件
//
// spectra-scenario: studios / Blocked worker reaches the window
func Test_Events_WorkerTurnEndWritesDoneOrFailed(t *testing.T) {
	h := newHarness(t, func(options *harnessOptions) {
		options.limits = studiodomain.Limits{Sessions: 10, WorkersPerStudio: 10}
	})
	bad := make(chan string, 2)
	var once sync.Once
	h.useScripts(func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.Contains(prompt, "你是工作室") {
			once.Do(func() {
				for _, task := range []string{"正常結束", "會出錯", "自己寫 done", "寫壞事件"} {
					h.call(session, "studio_spawn", `{"task":"`+task+`"}`)
				}
			})
		}
		return nil
	}, func(session *fakeSession, ctx context.Context, prompt string) error {
		switch {
		case strings.HasPrefix(prompt, "會出錯"):
			return context.DeadlineExceeded
		case strings.HasPrefix(prompt, "自己寫 done"):
			h.call(session, "studio_event", `{"kind":"done","summary":"全部做完"}`)
		case strings.HasPrefix(prompt, "寫壞事件"):
			bad <- h.call(session, "studio_event", `{"kind":"progress","summary":"`+strings.Repeat("長", 201)+`"}`)
			bad <- h.call(session, "studio_event", `{"kind":"started","summary":"x"}`)
			return session.hold(ctx, nil)
		}
		return nil
	})
	studio, window := h.assign("整理 TODO")
	windowSession := h.waitSession(1)
	h.waitFor("the three workers to end", func() bool {
		ended := 0
		for _, worker := range h.workers(studio.ID) {
			if !worker.Running() {
				ended++
			}
		}
		return ended == 3
	})
	h.waitFor("the window to hear of all three", func() bool { return len(windowSession.promptTexts()) >= 4 })
	h.waitFor("the fourth worker to have started", func() bool {
		for _, worker := range h.workers(studio.ID) {
			if worker.Task == "寫壞事件" {
				return len(h.kinds(worker.ID)) >= 1
			}
		}
		return false
	})

	byTask := map[string][]studiodomain.EventKind{}
	for _, worker := range h.workers(studio.ID) {
		byTask[worker.Task] = h.kinds(worker.ID)
	}
	if !slices.Equal(byTask["正常結束"], []studiodomain.EventKind{studiodomain.EventStarted, studiodomain.EventDone}) ||
		!slices.Equal(byTask["會出錯"], []studiodomain.EventKind{studiodomain.EventStarted, studiodomain.EventFailed}) ||
		!slices.Equal(byTask["自己寫 done"], []studiodomain.EventKind{studiodomain.EventStarted, studiodomain.EventDone}) ||
		!slices.Equal(byTask["寫壞事件"], []studiodomain.EventKind{studiodomain.EventStarted}) {
		t.Fatalf("events by task %v", byTask)
	}
	first, second := <-bad, <-bad
	if !strings.Contains(first, "summary") || !strings.Contains(second, "kind") || !strings.Contains(first, `"isError":true`) || !strings.Contains(second, `"isError":true`) {
		t.Errorf("bad calls answered %s / %s", first, second)
	}
	joined := strings.Join(windowSession.promptTexts()[1:], "\n")
	for _, want := range []string{"done", "failed", "全部做完"} {
		if !strings.Contains(joined, want) {
			t.Errorf("the window was not told %q: %q", want, joined)
		}
	}
	_ = window
}

// Feature: 窗口回報
//
//	Scenario: 回報存成 report 事件，工具回成功；窗口要等這個回合結束才關閉；關閉後 token 失效、窗口 done；回報通知協調者，並記錄送達時間
//	  Given 窗口在回合中呼叫 studio_report
//	  When 回合結束
//	  Then 呼叫當下窗口仍在執行、session 沒關；回合結束後窗口 done、session 已關；report 事件帶欄位、需要通知；協調者收到一則通知含事件編號與不可信區塊；標記送達後 delivered_at 有值
//
// spectra-scenario: studios / Report is delivered
func Test_Report_IsStoredAndDeliveredAfterTheTurn(t *testing.T) {
	h := newHarness(t)
	var answer string
	var runningDuringReport, closedDuringReport bool
	h.useScripts(func(session *fakeSession, _ context.Context, _ string) error {
		answer = h.call(session, "studio_report", reportArguments)
		runningDuringReport = h.session(1).Running()
		closedDuringReport = session.closed.Load()
		return nil
	}, nil)
	studio, window := h.assign("整理 TODO")

	ended := h.waitEnded(window.ID)

	if !strings.Contains(answer, "回報已收到") || !runningDuringReport || closedDuringReport || ended.Status != studiodomain.SessionDone || !h.waitSession(1).closed.Load() {
		t.Fatalf("answer %s, running %v, closed during %v, status %s", answer, runningDuringReport, closedDuringReport, ended.Status)
	}
	reports, err := h.repo.Reports(h.ctx, studio.ID, 10)
	if err != nil || len(reports) != 1 {
		t.Fatalf("reports %+v %v", reports, err)
	}
	report, parsed := studiodomain.ParseReport(*reports[0].ReportJSON)
	if !parsed || reports[0].Summary != "TODO 已整理成 12 項" || report.Summary != "整理了三個專案" || report.NeedsDecision || !slices.Equal(report.Evidence, []string{"TODO.md"}) || !reports[0].Notify || reports[0].DeliveredAt != nil {
		t.Fatalf("report %+v %+v", reports[0], report)
	}
	h.waitFor("the coordinator to be told", func() bool { return h.notifier.calls.Load() > 0 })
	pending, err := h.notices.Pending(h.ctx)
	if err != nil || len(pending) != 1 || pending[0].StudioName != "整理" || pending[0].Event.ID != reports[0].ID {
		t.Fatalf("pending %+v %v", pending, err)
	}
	prompt := studiodomain.NoticePrompt(pending[0])
	if !strings.Contains(prompt, "TODO 已整理成 12 項") || !strings.Contains(prompt, "事件 #") {
		t.Errorf("notice %q", prompt)
	}
	if marked, err := h.notices.Mark(h.ctx, reports[0].ID); err != nil || !marked {
		t.Fatalf("mark %v %v", marked, err)
	}
	delivered, _ := h.repo.Reports(h.ctx, studio.ID, 1)
	if delivered[0].DeliveredAt == nil {
		t.Error("the delivery time was not recorded")
	}
}

// Feature: 窗口回報
//
//	Scenario: 太長的結論被退回、點名欄位、沒有 report 事件，窗口繼續；回報交過一次後再交被拒
//	  Given 窗口呼叫 studio_report
//	  When 結論 61 字；之後交一份合格的；再交一次
//	  Then 第一次錯誤並點名 conclusion；第二次成功；第三次錯誤；只有一個 report 事件
//
// spectra-scenario: studios / Over-long conclusion is refused
func Test_Report_RefusesWhatBreaksALimit(t *testing.T) {
	h := newHarness(t)
	var answers []string
	h.useScripts(func(session *fakeSession, _ context.Context, _ string) error {
		long := `{"conclusion":"` + strings.Repeat("結", 61) + `","summary":"x","needs_decision":false}`
		answers = append(answers, h.call(session, "studio_report", long))
		answers = append(answers, h.call(session, "studio_report", reportArguments))
		answers = append(answers, h.call(session, "studio_report", reportArguments))
		return nil
	}, nil)
	studio, window := h.assign("整理 TODO")

	h.waitEnded(window.ID)

	reports, _ := h.repo.Reports(h.ctx, studio.ID, 10)
	if len(answers) != 3 || !strings.Contains(answers[0], "conclusion") || !strings.Contains(answers[0], `"isError":true`) || strings.Contains(answers[1], `"isError":true`) || !strings.Contains(answers[2], `"isError":true`) || len(reports) != 1 {
		t.Fatalf("answers %v, reports %d", answers, len(reports))
	}
}

// Feature: 窗口回報
//
//	Scenario: 窗口交回報後還在跑的 worker 一起停，寫 stopped 事件，token 失效
//	  Given 窗口開了一個 worker 後交回報
//	  When 窗口結束
//	  Then worker 狀態 stopped、有 stopped 事件、agent session 被取消與關閉、token 失效
//
// spectra-scenario: studios / Report is delivered
func Test_Report_StopsTheRunningWorkers(t *testing.T) {
	h := newHarness(t)
	h.useScripts(func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.Contains(prompt, "你是工作室") {
			h.call(session, "studio_spawn", `{"task":"列出 TODO"}`)
			h.waitFor("the worker to start", func() bool { return h.backend.count() == 2 })
			h.call(session, "studio_report", reportArguments)
			return nil
		}
		return session.hold(ctx, nil)
	}, nil)
	studio, window := h.assign("整理 TODO")

	h.waitEnded(window.ID)

	workerRow := h.waitEnded(h.workers(studio.ID)[0].ID)
	workerSession := h.backend.session(2)
	h.waitFor("the worker session to close", func() bool { return workerSession.closed.Load() })
	if workerRow.Status != studiodomain.SessionStopped || !slices.Contains(h.kinds(workerRow.ID), studiodomain.EventStopped) || h.runs.Known(workerSession.options.MCPServers[0].Token) {
		t.Fatalf("worker %+v, events %v", workerRow, h.kinds(workerRow.ID))
	}
	select {
	case <-workerSession.cancelled:
	default:
		t.Error("the worker turn was not cancelled")
	}
}

// Feature: 窗口回報
//
//	Scenario: 送不出去的通知留著，之後重送成功才記送達時間
//	  Given 協調者忙，第一次通知沒有送達
//	  When 協調者空閒後重試
//	  Then 第一次之後 delivered_at 是空的；重試後有值
//
// spectra-scenario: studios / Undelivered report is sent after a restart
func Test_Report_NoticeIsRetriedUntilItIsDelivered(t *testing.T) {
	h := newHarness(t)
	idle := false
	var mutex sync.Mutex
	h.notifier.deliver = func(ctx context.Context) {
		mutex.Lock()
		defer mutex.Unlock()
		if !idle {
			return
		}
		pending, _ := h.notices.Pending(ctx)
		for _, notice := range pending {
			_, _ = h.notices.Mark(ctx, notice.Event.ID)
		}
	}
	h.useScripts(func(session *fakeSession, _ context.Context, _ string) error {
		h.call(session, "studio_report", reportArguments)
		return nil
	}, nil)
	studio, window := h.assign("整理 TODO")
	h.waitEnded(window.ID)
	h.waitFor("the first attempt", func() bool { return h.notifier.calls.Load() >= 1 })
	reports, _ := h.repo.Reports(h.ctx, studio.ID, 1)
	if reports[0].DeliveredAt != nil {
		t.Fatal("delivered while the coordinator was busy")
	}

	mutex.Lock()
	idle = true
	mutex.Unlock()
	h.manager.RetryNotices(h.ctx)

	reports, _ = h.repo.Reports(h.ctx, studio.ID, 1)
	if reports[0].DeliveredAt == nil {
		t.Error("the retry did not deliver")
	}
}

// Feature: 沒交回報的窗口
//
//	Scenario: 回合結束沒交回報、沒有 worker、佇列是空的：提醒一次；提醒後交回報就正常結束
//	  Given 窗口的第一個回合沒有呼叫 studio_report
//	  When 回合結束
//	  Then 窗口收到一則提醒 prompt 要它呼叫 studio_report；它在提醒的回合交回報後窗口 done、沒有 failed 事件
//
// spectra-scenario: studios / Reminder after a silent turn
func Test_Window_ReminderAfterASilentTurn(t *testing.T) {
	h := newHarness(t)
	h.useScripts(func(session *fakeSession, _ context.Context, prompt string) error {
		if strings.Contains(prompt, "[工作室提醒]") {
			h.call(session, "studio_report", reportArguments)
		}
		return nil
	}, nil)
	_, window := h.assign("整理 TODO")

	ended := h.waitEnded(window.ID)

	prompts := h.backend.session(1).promptTexts()
	if len(prompts) != 2 || !strings.Contains(prompts[1], "studio_report") || ended.Status != studiodomain.SessionDone || slices.Contains(h.kinds(window.ID), studiodomain.EventFailed) {
		t.Fatalf("prompts %q, status %s, events %v", prompts, ended.Status, h.kinds(window.ID))
	}
}

// Feature: 沒交回報的窗口
//
//	Scenario: 提醒後仍沒交回報：窗口 failed、事件「沒有交回報」要通知協調者；每個窗口只提醒一次
//	  Given 一個兩個回合都不交回報的窗口
//	  When 兩個回合結束
//	  Then 窗口 failed；有 failed 事件「沒有交回報」且要通知；提醒只送了一次；協調者收到通知；token 失效
//
// spectra-scenario: studios / Still no report after the reminder
func Test_Window_FailsAfterAnIgnoredReminder(t *testing.T) {
	h := newHarness(t)
	h.useScripts(func(*fakeSession, context.Context, string) error { return nil }, nil)
	studio, window := h.assign("整理 TODO")

	ended := h.waitEnded(window.ID)

	events := h.events(window.ID)
	last := events[len(events)-1]
	reminders := 0
	for _, prompt := range h.backend.session(1).promptTexts() {
		if strings.Contains(prompt, "[工作室提醒]") {
			reminders++
		}
	}
	if ended.Status != studiodomain.SessionFailed || last.Kind != studiodomain.EventFailed || last.Summary != "沒有交回報" || !last.Notify || reminders != 1 {
		t.Fatalf("status %s, last event %+v, reminders %d", ended.Status, last, reminders)
	}
	h.waitFor("the coordinator to be told", func() bool { return h.notifier.calls.Load() > 0 })
	pending, _ := h.notices.Pending(h.ctx)
	if len(pending) != 1 || pending[0].StudioName != "整理" || pending[0].Event.ID != last.ID || studio.ID != last.StudioID {
		t.Errorf("pending %+v", pending)
	}
	if h.runs.Known(h.backend.session(1).options.MCPServers[0].Token) {
		t.Error("the token of the failed window still works")
	}
}

// Feature: 沒交回報的窗口
//
//	Scenario: 有 worker 在跑時窗口回合結束不算沉默，不提醒
//	  Given 窗口開了一個不結束的 worker 後結束第一個回合
//	  When 窗口等待
//	  Then 窗口狀態是 idle、只收到開場 prompt，沒有提醒
//
// spectra-scenario: studios / Waiting on a worker is not silent
func Test_Window_WaitingOnAWorkerIsNotSilent(t *testing.T) {
	h := newHarness(t)
	h.useScripts(func(session *fakeSession, _ context.Context, prompt string) error {
		if strings.Contains(prompt, "你是工作室") {
			h.call(session, "studio_spawn", `{"task":"列出 TODO"}`)
		}
		return nil
	}, nil)
	_, window := h.assign("整理 TODO")

	h.waitFor("the window to wait", func() bool { return h.session(window.ID).Status == studiodomain.SessionIdle })

	if prompts := h.backend.session(1).promptTexts(); len(prompts) != 1 || !h.session(window.ID).Running() {
		t.Fatalf("prompts %q", prompts)
	}
}

var _ = agent.RunStudioWindow
