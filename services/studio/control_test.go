package studio_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/database/repository"
	studiodomain "telebrain/domain/studio"
	studioservice "telebrain/services/studio"
)

// withWorker assigns a task whose window opens one worker and then waits; both turns stay open until cancelled. It
// returns the studio, the window and the worker once the worker runs.
func withWorker(h *harness) (studiodomain.Studio, studiodomain.Session, studiodomain.Session) {
	h.t.Helper()
	spawn := spawnThenWait(h, `{"task":"列出 TODO"}`)
	var first sync.Once
	h.useScripts(func(session *fakeSession, ctx context.Context, prompt string) error {
		opening := false
		first.Do(func() { opening = true })
		if opening {
			return spawn(session, ctx, prompt)
		}
		return session.hold(ctx, nil)
	}, nil)
	created, window := h.assign("整理 TODO")
	h.waitFor("the worker", func() bool { return len(h.workers(created.ID)) == 1 && h.backend.count() == 2 })
	h.waitFor("the worker's first turn", func() bool { return len(h.backend.session(2).promptTexts()) == 1 })
	return created, window, h.workers(created.ID)[0]
}

// Feature: 停止
//
//	Scenario: 停掉 worker：取消回合、關閉 session、撤銷 token、狀態 stopped、寫 stopped 事件；窗口收到「被擁有者停止」的通知；不經過任何 AI
//	  Given 一個窗口與它的 worker，worker 的回合還在跑
//	  When 擁有者停止 worker
//	  Then worker 的回合被取消、session 已關、token 失效、狀態 stopped、只有一個 stopped 事件；窗口收到一則提到停止的 prompt，窗口仍在執行
//
// spectra-scenario: studios / Stop a worker
func Test_Stop_AWorker(t *testing.T) {
	h := newHarness(t)
	_, window, worker := withWorker(h)
	workerSession := h.backend.session(2)
	token := workerSession.options.MCPServers[0].Token

	stopped, err := h.manager.Stop(h.ctx, worker.ID)

	if err != nil || !stopped {
		t.Fatalf("stop %v %v", stopped, err)
	}
	row := h.session(worker.ID)
	stoppedEvents := 0
	for _, kind := range h.kinds(worker.ID) {
		if kind == studiodomain.EventStopped {
			stoppedEvents++
		}
	}
	select {
	case <-workerSession.cancelled:
	default:
		t.Error("the turn was not cancelled")
	}
	if row.Status != studiodomain.SessionStopped || row.Running() || stoppedEvents != 1 || !workerSession.closed.Load() || h.runs.Known(token) {
		t.Fatalf("worker %+v, stopped events %d, closed %v", row, stoppedEvents, workerSession.closed.Load())
	}
	h.waitFor("the window to be told", func() bool { return len(h.backend.session(1).promptTexts()) >= 2 })
	if told := h.backend.session(1).promptTexts()[1]; !strings.Contains(told, "停止") || !h.session(window.ID).Running() {
		t.Errorf("window prompt %q, running %v", told, h.session(window.ID).Running())
	}
}

// Feature: 停止
//
//	Scenario: 同一個 worker 的兩次停止交錯：只有一個 stopped 事件
//	  Given 一個 worker，它的 agent 取消動作卡住
//	  When 第一次停止卡在取消，第二次停止進來，之後取消完成
//	  Then worker 只有一個 stopped 事件，狀態 stopped
//
// spectra-scenario: studios / Stop a worker
func Test_Stop_TwoStopsOfOneWorkerWriteOneEvent(t *testing.T) {
	h := newHarness(t)
	_, _, worker := withWorker(h)
	workerSession := h.backend.session(2)
	workerSession.holdCancel = make(chan struct{})
	first := make(chan bool, 1)
	go func() {
		stopped, _ := h.manager.Stop(h.ctx, worker.ID)
		first <- stopped
	}()
	select {
	case <-workerSession.cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("the first stop did not reach the cancel")
	}

	second, err := h.manager.Stop(h.ctx, worker.ID)
	close(workerSession.holdCancel)
	firstStopped := <-first

	if err != nil {
		t.Fatalf("second stop: %v", err)
	}
	count := 0
	for _, kind := range h.kinds(worker.ID) {
		if kind == studiodomain.EventStopped {
			count++
		}
	}
	if row := h.session(worker.ID); row.Status != studiodomain.SessionStopped || count != 1 || firstStopped == second {
		t.Fatalf("status %v, stopped events %d, first %v, second %v", row.Status, count, firstStopped, second)
	}
}

// Feature: 停止
//
//	Scenario: 停掉窗口先停它的 worker：兩個都 stopped，兩把 token 都失效；對已結束的 session 與不存在的 session
//	  Given 一個窗口與它的 worker
//	  When 擁有者停止窗口，再停一次，再停一個不存在的
//	  Then 兩個 session 都是 stopped、token 都失效、各一個 stopped 事件；第二次回 false 沒有錯誤；不存在的回 ErrNotFound；之後同一個工作室可以再指派
//
// spectra-scenario: studios / Stop a window
func Test_Stop_AWindowStopsItsWorkersFirst(t *testing.T) {
	h := newHarness(t)
	studio, window, worker := withWorker(h)
	windowToken := h.backend.session(1).options.MCPServers[0].Token
	workerToken := h.backend.session(2).options.MCPServers[0].Token

	first, firstErr := h.manager.Stop(h.ctx, window.ID)
	again, againErr := h.manager.Stop(h.ctx, window.ID)
	_, missing := h.manager.Stop(h.ctx, 999)

	if !first || firstErr != nil || again || againErr != nil || !errors.Is(missing, studiodomain.ErrNotFound) {
		t.Fatalf("stop %v %v, again %v %v, missing %v", first, firstErr, again, againErr, missing)
	}
	for _, id := range []int64{window.ID, worker.ID} {
		row := h.session(id)
		count := 0
		for _, kind := range h.kinds(id) {
			if kind == studiodomain.EventStopped {
				count++
			}
		}
		if row.Status != studiodomain.SessionStopped || row.Running() || count != 1 {
			t.Errorf("session %d: %+v, stopped events %d", id, row, count)
		}
	}
	if h.runs.Known(windowToken) || h.runs.Known(workerToken) || len(h.running()) != 0 {
		t.Error("a token or a session is still alive")
	}
	if _, err := h.manager.Assign(h.ctx, studio.ID, "下一個任務"); err != nil {
		t.Errorf("assignment after the stop: %v", err)
	}
}

// recoverGate is a repository whose recovery of the last run waits until release is closed.
type recoverGate struct {
	*repository.StudioRepository
	entered chan struct{}
	release chan struct{}
}

func (gate recoverGate) InterruptRunning(ctx context.Context, now time.Time) (int, error) {
	close(gate.entered)
	<-gate.release
	return gate.StudioRepository.InterruptRunning(ctx, now)
}

// Feature: 重啟
//
//	Scenario: 收尾上次執行的 session 之前不收指派
//	  Given 啟動時收尾上次 session 的步驟還沒完成
//	  When 這時指派任務，之後收尾完成再指派
//	  Then 前一次回 ErrNotRunning，之後一次成功
//
// spectra-scenario: studios / Window interrupted by a restart
func Test_Restart_NoAssignmentBeforeRecoveryEnds(t *testing.T) {
	gate := recoverGate{entered: make(chan struct{}), release: make(chan struct{})}
	h := newHarness(t, func(options *harnessOptions) {
		options.unstarted = true
		options.repo = func(repo *repository.StudioRepository) studiodomain.Repository {
			gate.StudioRepository = repo
			return gate
		}
	})
	created := h.newStudio("整理")
	stopped := make(chan func(), 1)
	go func() { stopped <- h.manager.Start(h.ctx) }()
	select {
	case <-gate.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the start did not reach the recovery of the last run")
	}

	_, during := h.manager.Assign(h.ctx, created.ID, "太早")
	close(gate.release)
	var stop func()
	select {
	case stop = <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the start did not return after the recovery was released")
	}
	t.Cleanup(stop)
	_, after := h.manager.Assign(h.ctx, created.ID, "之後")

	if !errors.Is(during, studioservice.ErrNotRunning) || after != nil {
		t.Fatalf("during recovery %v, after %v", during, after)
	}
}

// Feature: 上限
//
//	Scenario: 全部工作室同時最多 3 個 session：窗口加兩個 worker 後，另一個工作室的指派被拒並點名 session 上限；沒有開 session，也沒有排隊
//	  Given 工作室 W-1 的窗口與兩個 worker 在跑
//	  When 對工作室 W-2 指派
//	  Then 回 ErrSessionLimit；W-2 沒有 session；結束一個 worker 後指派成功
//
// spectra-scenario: studios / Fourth session is refused
func Test_Limits_FourthSessionIsRefused(t *testing.T) {
	h := newHarness(t)
	var once bool
	h.useScripts(func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.Contains(prompt, "你是工作室「整理」") && !once {
			once = true
			h.call(session, "studio_spawn", `{"task":"一"}`)
			h.call(session, "studio_spawn", `{"task":"二"}`)
		}
		if strings.Contains(prompt, "你是工作室") || strings.Contains(prompt, "[工作室") {
			return session.hold(ctx, nil)
		}
		return session.hold(ctx, nil)
	}, nil)
	first, _ := h.assign("整理 TODO")
	h.waitFor("two workers", func() bool { return len(h.workers(first.ID)) == 2 })
	other := h.newStudio("另一個")

	_, refused := h.manager.Assign(h.ctx, other.ID, "任務")

	if !errors.Is(refused, studiodomain.ErrSessionLimit) || !strings.Contains(refused.Error(), "上限") {
		t.Fatalf("assignment: %v", refused)
	}
	if sessions, _ := h.repo.Sessions(h.ctx, other.ID); len(sessions) != 0 {
		t.Errorf("sessions of the refused studio: %+v", sessions)
	}
	if _, err := h.manager.Stop(h.ctx, h.workers(first.ID)[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := h.manager.Assign(h.ctx, other.ID, "任務"); err != nil {
		t.Errorf("assignment after a slot was freed: %v", err)
	}
}

// Feature: 逾時
//
//	Scenario: worker 跑滿 60 分鐘被停：failed、事件「逾時」、token 失效，窗口收到通知；59 分鐘時不動
//	  Given 一個窗口與一個 worker，worker 開始的時間可以移動
//	  When 時間前進 59 分鐘檢查，再前進 1 分鐘檢查
//	  Then 59 分鐘時兩個都在跑；60 分鐘時 worker failed、事件 failed「逾時」、session 被取消與關閉、token 失效，窗口收到提到逾時的 prompt、仍在跑
//
// spectra-scenario: studios / Session times out
func Test_Timeout_AWorkerAfterSixtyMinutes(t *testing.T) {
	h := newHarness(t)
	_, window, worker := withWorker(h)
	workerSession := h.backend.session(2)

	h.clock.Advance(59 * time.Minute)
	h.manager.CheckTimeouts(h.ctx)
	early := h.session(worker.ID).Running()
	h.clock.Advance(time.Minute)
	h.manager.CheckTimeouts(h.ctx)

	row := h.session(worker.ID)
	events := h.events(worker.ID)
	last := events[len(events)-1]
	if !early || row.Status != studiodomain.SessionFailed || row.Running() || last.Kind != studiodomain.EventFailed || last.Summary != "逾時" ||
		!workerSession.closed.Load() || h.runs.Known(workerSession.options.MCPServers[0].Token) {
		t.Fatalf("early running %v, worker %+v, last %+v", early, row, last)
	}
	h.waitFor("the window to be told", func() bool { return len(h.backend.session(1).promptTexts()) >= 2 })
	if told := h.backend.session(1).promptTexts()[1]; !strings.Contains(told, "逾時") || !h.session(window.ID).Running() {
		t.Errorf("window prompt %q", told)
	}
}

// Feature: 逾時
//
//	Scenario: 窗口 70 分鐘、worker 30 分鐘時兩個都不停；窗口跑滿 120 分鐘先停 worker、自己 failed「逾時」並通知協調者
//	  Given 窗口 t0 開始，t0+40 分鐘開的 worker
//	  When 到 t0+70 分鐘檢查，再到 t0+120 分鐘檢查
//	  Then t0+70 時兩個都在跑；t0+120 時 worker 先 stopped、窗口 failed 事件「逾時」要通知、協調者收到通知、兩把 token 失效
//
// spectra-scenario: studios / Window may outlast a late worker
// spectra-scenario: studios / Session times out
func Test_Timeout_AWindowAfterTwoHoursStopsItsWorkersFirst(t *testing.T) {
	h := newHarness(t)
	var spawn string
	var once bool
	h.useScripts(func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.Contains(prompt, "你是工作室") && !once {
			once = true
			return session.hold(ctx, nil)
		}
		_ = spawn
		return session.hold(ctx, nil)
	}, nil)
	studio, window := h.assign("整理 TODO")
	windowSession := h.waitSession(1)
	h.clock.Advance(40 * time.Minute)
	h.call(windowSession, "studio_spawn", `{"task":"晚開的 worker"}`)
	h.waitFor("the worker", func() bool { return len(h.workers(studio.ID)) == 1 })
	worker := h.workers(studio.ID)[0]

	h.clock.Advance(30 * time.Minute)
	h.manager.CheckTimeouts(h.ctx)
	midway := h.session(window.ID).Running() && h.session(worker.ID).Running()
	h.clock.Advance(50 * time.Minute)
	h.manager.CheckTimeouts(h.ctx)

	windowRow, workerRow := h.session(window.ID), h.session(worker.ID)
	events := h.events(window.ID)
	last := events[len(events)-1]
	if !midway || windowRow.Status != studiodomain.SessionFailed || workerRow.Status != studiodomain.SessionStopped || last.Kind != studiodomain.EventFailed || last.Summary != "逾時" || !last.Notify {
		t.Fatalf("midway %v, window %+v, worker %+v, last %+v", midway, windowRow, workerRow, last)
	}
	if h.runs.Known(windowSession.options.MCPServers[0].Token) || h.runs.Known(h.backend.session(2).options.MCPServers[0].Token) || h.notifier.calls.Load() == 0 {
		t.Error("a token still works or the coordinator was not told")
	}
	if !workerRow.EndedAt.Before(*windowRow.EndedAt) && !workerRow.EndedAt.Equal(*windowRow.EndedAt) {
		t.Errorf("the worker ended at %v, after the window at %v", workerRow.EndedAt, windowRow.EndedAt)
	}
}

// Feature: 重啟
//
//	Scenario: 啟動時沒結束的 session 都標 failed 並寫 interrupted「程式重啟」，窗口的那筆要通知協調者；沒送達的回報重送；重跑第二次不再寫事件
//	  Given 資料庫裡有執行中的窗口與 worker，和一筆沒送達的回報
//	  When 啟動 manager（再啟動一次）
//	  Then 兩個 session failed、各有一個 interrupted 事件，只有窗口的要通知；協調者被叫去送出沒送達的事件；第二次啟動沒有新事件
//
// spectra-scenario: studios / Window interrupted by a restart
// spectra-scenario: studios / Undelivered report is sent after a restart
func Test_Restart_InterruptsRunningSessions(t *testing.T) {
	h := newHarness(t, func(options *harnessOptions) { options.unstarted = true })
	created, err := h.repo.CreateStudio(h.ctx, studiodomain.Draft{Name: "整理"}, h.clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	limits := studiodomain.Limits{Sessions: 10, WorkersPerStudio: 10}
	window, _ := h.repo.OpenSession(h.ctx, studiodomain.NewSession{StudioID: created.ID, Role: studiodomain.RoleWindow, TaskText: "任務"}, limits, h.clock.Now())
	worker, _ := h.repo.OpenSession(h.ctx, studiodomain.NewSession{StudioID: created.ID, Role: studiodomain.RoleWorker, ParentID: &window.ID, TaskText: "子任務"}, limits, h.clock.Now())
	report := `{"conclusion":"舊回報","summary":"x","blocker":"","needs_decision":false,"evidence":[]}`
	if _, err := h.repo.AppendEvent(h.ctx, studiodomain.Event{StudioID: created.ID, SessionID: window.ID, Kind: studiodomain.EventReport, Summary: "舊回報", ReportJSON: &report, Notify: true, CreatedAt: h.clock.Now()}); err != nil {
		t.Fatal(err)
	}

	stop := h.manager.Start(h.ctx)
	again := h.manager.Recover(h.ctx)
	t.Cleanup(stop)

	if again != nil {
		t.Fatal(again)
	}
	for id, notify := range map[int64]bool{window.ID: true, worker.ID: false} {
		row := h.session(id)
		var interrupted []studiodomain.Event
		for _, event := range h.events(id) {
			if event.Kind == studiodomain.EventInterrupted {
				interrupted = append(interrupted, event)
			}
		}
		if row.Status != studiodomain.SessionFailed || row.Running() || len(interrupted) != 1 || interrupted[0].Summary != "程式重啟" || interrupted[0].Notify != notify {
			t.Errorf("session %d: %+v, interrupted %+v", id, row, interrupted)
		}
	}
	h.waitFor("the coordinator to be asked", func() bool { return h.notifier.calls.Load() > 0 })
	pending, _ := h.notices.Pending(h.ctx)
	kinds := []studiodomain.EventKind{}
	for _, notice := range pending {
		kinds = append(kinds, notice.Event.Kind)
	}
	if !slices.Equal(kinds, []studiodomain.EventKind{studiodomain.EventReport, studiodomain.EventInterrupted}) {
		t.Errorf("pending notices %v, oldest first", kinds)
	}
}

// Feature: 清理
//
//	Scenario: 每天清理刪 90 天前的事件與結束超過 90 天的 session；窗口要等 worker 刪掉才刪；工作室不刪
//	  Given 一個 91 天前結束的窗口與它的 worker、一個 10 天前結束的 session
//	  When 清理
//	  Then 91 天前的事件、worker 與窗口都刪掉，10 天前的留著，工作室還在
//
// spectra-scenario: studios / Old events are removed
func Test_Prune_RemovesWhatIsOlderThanNinetyDays(t *testing.T) {
	h := newHarness(t)
	created := h.newStudio("整理")
	limits := studiodomain.Limits{Sessions: 10, WorkersPerStudio: 10}
	old := h.clock.Now().AddDate(0, 0, -91)
	recent := h.clock.Now().AddDate(0, 0, -10)
	window, _ := h.repo.OpenSession(h.ctx, studiodomain.NewSession{StudioID: created.ID, Role: studiodomain.RoleWindow, TaskText: "舊任務"}, limits, old)
	worker, _ := h.repo.OpenSession(h.ctx, studiodomain.NewSession{StudioID: created.ID, Role: studiodomain.RoleWorker, ParentID: &window.ID, TaskText: "舊子任務"}, limits, old)
	for _, id := range []int64{worker.ID, window.ID} {
		if _, err := h.repo.SetStatus(h.ctx, id, studiodomain.SessionDone, old.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		if _, err := h.repo.AppendEvent(h.ctx, studiodomain.Event{StudioID: created.ID, SessionID: id, Kind: studiodomain.EventDone, Summary: "舊", CreatedAt: old}); err != nil {
			t.Fatal(err)
		}
	}
	young, _ := h.repo.OpenSession(h.ctx, studiodomain.NewSession{StudioID: created.ID, Role: studiodomain.RoleWindow, TaskText: "新任務"}, limits, recent)
	if _, err := h.repo.AppendEvent(h.ctx, studiodomain.Event{StudioID: created.ID, SessionID: young.ID, Kind: studiodomain.EventProgress, Summary: "新", CreatedAt: recent}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.repo.SetStatus(h.ctx, young.ID, studiodomain.SessionDone, recent.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	h.manager.Prune(h.ctx)

	sessions, _ := h.repo.Sessions(h.ctx, created.ID)
	if len(sessions) != 1 || sessions[0].ID != young.ID || len(h.events(young.ID)) != 1 {
		t.Fatalf("sessions after the cleanup: %+v", sessions)
	}
	if _, err := h.repo.Studio(h.ctx, created.ID); err != nil {
		t.Errorf("the studio was deleted: %v", err)
	}
}
