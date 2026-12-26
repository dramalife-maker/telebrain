package studio_test

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	studiodomain "telebrain/domain/studio"
)

// reportStage is a harness whose PM opens 整理 TODO and 整理 CHANGELOG on "開任務" and hands in the report of task 1 on "替一號交" and of task 2 on "替二號交", collecting the
// answers. Its worker ends done at once unless asks is set, then it asks the owner and ends its turn.
type reportStage struct {
	*harness
	studio  studiodomain.Studio
	reports *answers
	// holdDone keeps the PM in the turn that gives it the done event of the worker, until the program stops.
	holdDone atomic.Bool
	// holding is set once the PM holds that turn.
	holding atomic.Bool
	// reportOnDone makes the PM hand in the report in the turn of the done event or of the reminder.
	reportOnDone atomic.Bool
	asks         atomic.Bool
	// holdWorker keeps the first worker of 整理 TODO in its turn until the program stops.
	holdWorker atomic.Bool
}

func newReportStage(t *testing.T) *reportStage {
	t.Helper()
	h := newHarness(t)
	stage := &reportStage{harness: h, reports: &answers{}}
	h.useScripts(func(session *fakeSession, ctx context.Context, prompt string) error {
		switch {
		case strings.HasSuffix(prompt, "開任務"):
			h.call(session, "studio_task_new", `{"task":"整理 TODO"}`)
			h.call(session, "studio_task_new", `{"task":"整理 CHANGELOG"}`)
		case strings.HasSuffix(prompt, "替二號交"):
			stage.reports.add(h.call(session, "studio_report", reportOf(2)))
		case strings.HasSuffix(prompt, "替一號交"):
			stage.reports.add(h.call(session, "studio_report", reportOf(1)))
		case strings.HasSuffix(prompt, "請用 studio_report 替這件任務交回報。") || strings.Contains(prompt, "[工作室提醒]"):
			if stage.holdDone.Load() {
				stage.holding.Store(true)
				return session.hold(ctx, nil)
			}
			if stage.reportOnDone.Load() {
				stage.reports.add(h.call(session, "studio_report", reportOf(1)))
			}
		}
		return nil
	}, func(session *fakeSession, ctx context.Context, prompt string) error {
		switch {
		case strings.HasPrefix(prompt, "整理 CHANGELOG"):
			return session.hold(ctx, nil)
		case stage.holdWorker.Load() && strings.HasPrefix(prompt, "整理 TODO"):
			return session.hold(ctx, nil)
		case stage.asks.Load() && strings.HasPrefix(prompt, "整理 TODO"):
			h.call(session, "studio_ask", `{"question":"要合併嗎","options":[{"label":"合併重複的"},{"label":"全部保留"}]}`)
			return nil
		}
		h.call(session, "studio_event", `{"kind":"done","summary":"整理完了"}`)
		return nil
	}, func(session *fakeSession, ctx context.Context, _ string) error { return session.hold(ctx, nil) })
	stage.studio = h.newStudio("整理")
	return stage
}

// awaitingReport opens the tasks and waits until the worker of task 1 has ended and the PM holds the turn of its done
// event.
func (stage *reportStage) awaitingReport() {
	stage.t.Helper()
	stage.holdDone.Store(true)
	stage.say(stage.studio.ID, "開任務")
	stage.waitFor("the PM to hold the turn of the done event", stage.holding.Load)
	if task := stage.task(1); task.Status != studiodomain.TaskRunning {
		stage.t.Fatalf("task 1 before the restart: %+v", task)
	}
}

// pmPrompts counts the prompts with text across every PM.
func (stage *reportStage) pmPrompts(text string) int {
	count := 0
	for _, pm := range stage.withRole(rolePM) {
		count += promptsWith(pm, text)
	}
	return count
}

// hasReportEvent tells whether the task has a report event.
func (stage *reportStage) hasReportEvent(taskID int64) bool {
	return slices.ContainsFunc(stage.taskEvents(taskID), func(event studiodomain.Event) bool { return event.Kind == studiodomain.EventReport })
}

// Feature: 工作室任務狀態表對得上程式
//
//	Scenario: worker 做完、只差 PM 回報時程式重啟：任務不算失敗，PM 重開後照樣交回報，任務可以標完成
//	  Given 任務 #1 的 worker 交了 done，PM 還在收到 done 事件的回合裡
//	  When 程式重啟，PM 再收到 done 事件後交回報
//	  Then 重啟後任務仍是進行中、沒有失敗事件；回報收下，任務是可以標完成
//
// spectra-scenario: studios / Restart while a task waits for its report
func Test_Restart_KeepsATaskThatWaitsForItsReport(t *testing.T) {
	stage := newReportStage(t)
	stage.awaitingReport()
	doneBefore := stage.pmPrompts("請用 studio_report")

	stage.restart()
	stage.waitFor("the done event again", func() bool { return stage.pmPrompts("請用 studio_report") > doneBefore })
	if task := stage.task(1); task.Status != studiodomain.TaskRunning || slices.ContainsFunc(stage.taskEvents(1), func(event studiodomain.Event) bool { return event.Kind == studiodomain.EventFailed }) {
		t.Fatalf("task 1 after the restart: %+v, events %+v", task, stage.taskEvents(1))
	}
	pms := stage.withRole(rolePM)
	answer := stage.call(pms[len(pms)-1], "studio_report", reportOf(1))

	if !strings.Contains(answer, "回報已收到") {
		t.Fatalf("report answer %q", answer)
	}
	if task := stage.task(1); !task.Reviewing() || task.ResultEventID == nil {
		t.Errorf("task 1 after the report: %+v", task)
	}
}

// Feature: 工作室任務狀態表對得上程式
//
//	Scenario: 重啟前排給 PM 的 done 事件不見了：重啟後 PM 再收到一次那件任務的 done 事件，交回報後可以標完成
//	  Given 任務 #1 的 worker 交了 done，PM 還在收到 done 事件的回合裡，程式停下時 PM 的待辦已清空
//	  When 程式重新開始
//	  Then 新的 PM 收到一次任務 #1 的 done 事件；交回報後任務是可以標完成
//
// spectra-scenario: studios / Restart while a task waits for its report
func Test_Restart_GivesThePMTheDoneEventAgain(t *testing.T) {
	stage := newReportStage(t)
	stage.awaitingReport()

	stage.holdDone.Store(false)
	stage.reportOnDone.Store(true)
	stage.stop()
	stage.stop = nil
	if err := stage.db.Exec(`DELETE FROM studio_pm_queue`).Error; err != nil {
		t.Fatal(err)
	}
	doneBefore := stage.pmPrompts("請用 studio_report")
	stage.manager = stage.build()
	stage.stop = stage.manager.Start(stage.ctx)
	stage.waitFor("the report", func() bool { return len(stage.reports.all()) == 1 })

	if got := stage.pmPrompts("請用 studio_report") - doneBefore; got != 1 {
		t.Errorf("the PM got the done event %d more times after the restart", got)
	}
	if task := stage.task(1); !task.Reviewing() {
		t.Errorf("task 1 after the report: %+v", task)
	}
}

// Feature: 工作室任務狀態表對得上程式
//
//	Scenario: 被重啟中斷、被擁有者停止的任務，PM 交回報被拒，不存回報
//	  Given 任務 #1 的 worker 問了擁有者、任務 #2 的 worker 在跑；擁有者停止任務 #2，之後程式重啟
//	  When PM 替兩件任務交回報
//	  Then 兩次都被拒、說任務已經結束；兩件任務都沒有回報事件，狀態不變
//
// spectra-scenario: studios / Report on an ended task is refused
func Test_Report_RefusesAnEndedTask(t *testing.T) {
	stage := newReportStage(t)
	stage.asks.Store(true)
	stage.say(stage.studio.ID, "開任務")
	stage.waitFor("both workers", func() bool {
		return stage.statusOf(1) == studiodomain.TaskNeedsYou && stage.statusOf(2) == studiodomain.TaskRunning
	})
	if stopped, err := stage.manager.StopTask(stage.ctx, 2); err != nil || !stopped {
		t.Fatalf("stop task 2: %v %v", stopped, err)
	}
	stage.restart()
	if task := stage.task(1); task.Status != studiodomain.TaskFailed {
		t.Fatalf("task 1 after the restart: %+v", task)
	}

	stage.say(stage.studio.ID, "替一號交")
	stage.waitFor("the first answer", func() bool { return len(stage.reports.all()) == 1 })
	stage.say(stage.studio.ID, "替二號交")
	stage.waitFor("the second answer", func() bool { return len(stage.reports.all()) == 2 })

	for index, answer := range stage.reports.all() {
		if !strings.Contains(answer, "已經結束") {
			t.Errorf("answer %d %q", index+1, answer)
		}
	}
	if stage.hasReportEvent(1) || stage.hasReportEvent(2) || stage.statusOf(1) != studiodomain.TaskFailed || stage.statusOf(2) != studiodomain.TaskStopped {
		t.Errorf("task 1 %+v, task 2 %+v", stage.task(1), stage.task(2))
	}
}

// Feature: 工作室任務狀態表對得上程式
//
//	Scenario: 接續後在等擁有者回答、沒有 worker 的任務，PM 交回報被拒，任務仍等擁有者回答
//	  Given 任務 #1 的 worker 問了擁有者，程式重啟，擁有者按接續
//	  When PM 替任務 #1 交回報
//	  Then 被拒、說在等擁有者回答；沒有回報事件，任務仍是 needs_you
//
// spectra-scenario: studios / Report while the owner is asked is refused
func Test_Report_RefusesAResumedTaskThatWaitsForTheOwner(t *testing.T) {
	stage := newReportStage(t)
	stage.asks.Store(true)
	stage.say(stage.studio.ID, "開任務")
	stage.waitFor("the question", func() bool { return stage.statusOf(1) == studiodomain.TaskNeedsYou })
	stage.restart()
	if _, err := stage.manager.ResumeTask(stage.ctx, 1); err != nil {
		t.Fatal(err)
	}
	if task := stage.task(1); task.Status != studiodomain.TaskNeedsYou {
		t.Fatalf("task 1 after resuming: %+v", task)
	}

	stage.say(stage.studio.ID, "替一號交")
	stage.waitFor("the answer", func() bool { return len(stage.reports.all()) == 1 })

	if answer := stage.reports.all()[0]; !strings.Contains(answer, "等擁有者回答") {
		t.Errorf("answer %q", answer)
	}
	if task := stage.task(1); task.Status != studiodomain.TaskNeedsYou || task.ResultEventID != nil || stage.hasReportEvent(1) {
		t.Errorf("task 1 %+v", task)
	}
}

// Feature: 工作室任務狀態表對得上程式
//
//	Scenario: 被重啟中斷、之前已記了回報的任務，接續後舊回報清掉；新的 worker 做完，PM 交的回報收下，任務可以標完成
//	  Given 任務 #1 的 worker 在跑時程式重啟，任務記著一則舊回報（舊版程式在中斷後也會收）
//	  When 擁有者接續，新的 worker 交 done，PM 交回報
//	  Then 接續後任務沒有回報；回報收下，任務是可以標完成
//
// spectra-scenario: studios / Resume clears the old report
func Test_ResumeTask_ClearsTheOldReport(t *testing.T) {
	stage := newReportStage(t)
	stage.holdWorker.Store(true)
	stage.say(stage.studio.ID, "開任務")
	stage.waitWorker("整理 TODO")
	stage.holdWorker.Store(false)
	stage.restart()
	if err := stage.db.Exec(`UPDATE studio_tasks SET result_event_id = (SELECT max(id) FROM studio_events WHERE task_id = 1) WHERE id = 1`).Error; err != nil {
		t.Fatal(err)
	}
	stage.reportOnDone.Store(true)
	old := *stage.task(1).ResultEventID

	resumed, err := stage.manager.ResumeTask(stage.ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	// the new worker can be done and reported before ResumeTask reads the task again
	if resumed.ResultEventID != nil && *resumed.ResultEventID == old {
		t.Errorf("resumed task keeps the old report: %+v", resumed)
	}
	stage.waitFor("the report", func() bool { return len(stage.reports.all()) == 1 })

	if answer := stage.reports.all()[0]; !strings.Contains(answer, "回報已收到") {
		t.Fatalf("report answer %q", answer)
	}
	if task := stage.task(1); !task.Reviewing() {
		t.Errorf("task 1 after the report: %+v", task)
	}
}
