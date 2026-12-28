package studio_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	studiodomain "telebrain/domain/studio"
	"telebrain/services/mcp"
)

// stopFor is studio_stop of the coordinator.
func (h *harness) stopFor(taskID int64, homeIDs ...int64) string {
	h.t.Helper()
	return h.manager.StudioStop(h.ctx, mcp.StudioStopArguments{TaskID: taskID, OwnerMessageIDs: homeIDs})
}

// Feature: 停止任務
//
//	Scenario: worker 已經做完、等 PM 回報的任務停不了；之後 PM 交的回報照常收下
//	  Given 任務 #1 的 worker 交了 done，PM 還在收到 done 事件的回合裡
//	  When 擁有者停止 #1，協調者也停一次，之後 PM 交回報
//	  Then 擁有者那次回 ErrAwaitingReport；協調者的回答說 worker 已做完、在等回報，次數還回去，工作室對話沒有多一則；任務仍在等；回報收下，任務是可以標完成
//
// spectra-scenario: studios / Stop after the worker is done
// spectra-scenario: studios / Worker finished first
func Test_StopTask_LeavesATaskThatWaitsForItsReport(t *testing.T) {
	stage := newReportStage(t)
	stage.awaitingReport()
	homeID := stage.homeSaid("900", "一號停掉", time.Minute)
	before := len(stage.messages(stage.studio.ID))

	stopped, err := stage.manager.StopTask(stage.ctx, 1)
	answer := stage.stopFor(1, homeID)

	if stopped || !errors.Is(err, studiodomain.ErrAwaitingReport) {
		t.Fatalf("stop %v %v", stopped, err)
	}
	if !strings.Contains(answer, "沒有停止") || !strings.Contains(answer, "worker 已經做完，在等 PM 交回報") || stage.givenBack.Load() != 1 {
		t.Errorf("answer %q, given back %d", answer, stage.givenBack.Load())
	}
	if after := len(stage.messages(stage.studio.ID)); after != before || stage.statusOf(1) != studiodomain.TaskRunning {
		t.Errorf("messages %d -> %d, task %+v", before, after, stage.task(1))
	}
	pms := stage.withRole(rolePM)
	if report := stage.call(pms[len(pms)-1], "studio_report", reportOf(1)); !strings.Contains(report, "回報已收到") || !stage.task(1).Reviewing() {
		t.Errorf("report %q, task %+v", report, stage.task(1))
	}
}

// Feature: 停止任務
//
//	Scenario: 停止與 worker 做完同時發生：先結束 worker session 的算數，任務不會又是已停止又有等回報的 worker
//	  Given 任務 #1 的 worker 在回合裡，放手後就交 done；PM 收到 done 後一直在回合裡，還沒交回報
//	  When 同時放手與停止
//	  Then 停成時任務 stopped、worker session 是 stopped；沒停成時回 ErrAwaitingReport、任務 running、worker session 是 done
//
// spectra-scenario: studios / Stop after the worker is done
func Test_StopTask_MeetsTheEndOfTheWorker(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	openTask := once("開一件", func(session *fakeSession) { h.call(session, "studio_task_new", `{"task":"任務一"}`) })
	h.useScripts(func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.Contains(prompt, "worker 已結束") {
			return session.hold(ctx, nil)
		}
		return openTask(session, ctx, prompt)
	}, func(session *fakeSession, ctx context.Context, _ string) error { return session.hold(ctx, release) }, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開一件")
	h.waitWorker("任務一")
	row := h.sessionByText(created.ID, "任務一")

	var group sync.WaitGroup
	group.Go(func() { close(release) })
	stopped, err := h.manager.StopTask(h.ctx, 1)
	group.Wait()
	session := h.waitEnded(row.ID)

	switch {
	case stopped && err == nil:
		if h.statusOf(1) != studiodomain.TaskStopped || session.Status != studiodomain.SessionStopped {
			t.Errorf("stopped: task %s, session %s", h.statusOf(1), session.Status)
		}
	case !stopped && errors.Is(err, studiodomain.ErrAwaitingReport):
		if h.statusOf(1) != studiodomain.TaskRunning || session.Status != studiodomain.SessionDone {
			t.Errorf("done first: task %s, session %s", h.statusOf(1), session.Status)
		}
	default:
		t.Errorf("stop %v %v", stopped, err)
	}
}

// Feature: 協調者停止任務
//
//	Scenario: 協調者照擁有者的話停一件在跑的：worker 結束、工作室對話有擁有者的原話與協調者訊息、回答寫停在第幾步、空出位子開始了哪件、可以按接續；PM 收到帶步驟與原話的通知；再停一次說已經停止
//	  Given 任務 #1（三步做完一步）與 #2 在跑，#3 排隊；擁有者說 H-1「一號停掉」
//	  When 協調者停 #1，再停一次
//	  Then 如上；第二次把次數還回去
//
// spectra-scenario: studios / Owner asks for one running task to be stopped
// spectra-scenario: studios / Freed slot is reported
// spectra-scenario: studios / PM learns where the task stopped
func Test_Coordinator_StopsATask(t *testing.T) {
	h := newHarness(t)
	h.useScripts(once("開三件", func(session *fakeSession) {
		for _, task := range []string{"整理圖片", "任務二", "任務三"} {
			h.call(session, "studio_task_new", fmt.Sprintf(`{"task":%q,"title":%q}`, task, task))
		}
	}), func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "整理圖片") {
			h.call(session, "studio_steps", `{"steps":[{"text":"讀清單","mark":"done"},{"text":"換掉路徑<b>","mark":"doing"},{"text":"檢查","mark":"todo"}]}`)
		}
		return session.hold(ctx, nil)
	}, nil)
	created := h.newStudio("部落格改版")
	h.say(created.ID, "開三件")
	worker := h.waitWorker("整理圖片")
	h.waitFor("the steps and the queue", func() bool { return len(h.task(1).Steps) == 3 && h.statusOf(3) == studiodomain.TaskQueued })
	homeID := h.homeSaid("901", "圖片整理那件停掉", time.Minute)

	answer := h.stopFor(1, homeID)
	claims := h.givenBack.Load()
	again := h.stopFor(1, homeID)
	notice := h.waitPrompt(h.waitRole(rolePM, 1), "擁有者停止了任務 #1")

	for _, want := range []string{"已停止任務 #1「整理圖片」（工作室 W-1「部落格改版」）", "做到第 2 步（共 3 步）", "停在：換掉路徑b", "開始了任務 #3「任務三」", "按「接續」"} {
		if !strings.Contains(answer, want) {
			t.Errorf("the answer lacks %q:\n%s", want, answer)
		}
	}
	if !worker.closed.Load() || h.statusOf(1) != studiodomain.TaskStopped || h.statusOf(3) != studiodomain.TaskRunning || claims != 0 {
		t.Errorf("worker closed %v, task 1 %s, task 3 %s, given back %d", worker.closed.Load(), h.statusOf(1), h.statusOf(3), claims)
	}
	if !strings.Contains(again, "沒有停止") || !strings.Contains(again, "已經停止了") || h.givenBack.Load() != 1 {
		t.Errorf("again %q, given back %d", again, h.givenBack.Load())
	}
	if !strings.Contains(notice, "做到第 2 步（共 3 步）") || !strings.Contains(notice, "｜主場 H-1｜") || !strings.Contains(notice, "圖片整理那件停掉") {
		t.Errorf("notice %q", notice)
	}
	messages := h.messages(created.ID)
	last := messages[len(messages)-2:]
	if last[0].Role != studiodomain.MessageOwner || last[0].Body != "圖片整理那件停掉" || last[1].Role != studiodomain.MessageCoordinator || last[1].Body != "停止任務 #1「整理圖片」" ||
		len(last[1].Quoted) != 1 || last[1].Quoted[0] != last[0].ID {
		t.Errorf("messages %+v", last)
	}
}

// Feature: 協調者停止任務
//
//	Scenario: 沒附原話、編號不存在、原話太舊、沒有這件任務、系統通知的回合、超過次數都停不了，任務照跑，工作室對話沒有多一則
//	  Given 任務 #1 在跑，兩天前的 H-1 與剛剛的 H-2
//	  When 各種不合規定的停止
//	  Then 每次都回錯誤並說明原因，任務 #1 仍在跑
//
// spectra-scenario: studios / Stop without the owner's words of this turn is refused
// spectra-scenario: studios / A studio notice turn cannot stop a task
// spectra-scenario: studios / Sixth stop of one owner turn is refused
func Test_Coordinator_RefusesAStop(t *testing.T) {
	h := newHarness(t)
	h.useScripts(once("開一件", func(session *fakeSession) { h.call(session, "studio_task_new", `{"task":"任務一"}`) }), holdTurn, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開一件")
	h.waitWorker("任務一")
	old, fresh := h.homeSaid("902", "很久以前", 48*time.Hour), h.homeSaid("903", "停掉", time.Minute)
	before := len(h.messages(created.ID))

	answers := map[string]string{
		"要附 1 到 3 則":      h.stopFor(1),
		"沒有擁有者在主場的訊息 H-9": h.stopFor(1, 9),
		"H-1 是 24 小時以前":   h.stopFor(1, old),
		"沒有任務 #99":        h.stopFor(99, fresh),
		"編號必須是正整數":        h.stopFor(0, fresh),
	}
	for _, refusal := range []error{studiodomain.ErrStopNoOwnerTurn, studiodomain.ErrStopNotThisTurn, studiodomain.ErrStopTurnLimit} {
		h.stopClaim.Store(&refusal)
		answers[refusal.Error()] = h.stopFor(1, fresh)
	}

	for want, answer := range answers {
		if !strings.HasPrefix(answer, "錯誤：") || !strings.Contains(answer, want) {
			t.Errorf("want %q, got %q", want, answer)
		}
	}
	if after := len(h.messages(created.ID)); after != before || h.statusOf(1) != studiodomain.TaskRunning {
		t.Errorf("messages %d -> %d, task %s", before, after, h.statusOf(1))
	}
}
