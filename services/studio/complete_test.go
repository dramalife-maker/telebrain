package studio_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	studiodomain "telebrain/domain/studio"
)

const (
	reopenedMark  = "擁有者看過你上次做完的結果"
	reopenedFresh = "這件任務之前做完並交了結果"
	reopenNotice  = "還沒標完成，要 worker 接著做"
	completedNote = "標為完成"
)

// completeStage is a harness whose PM opens 整理 TODO on "開任務" and reports every task whose worker ended; every
// worker turn lists a step and ends done.
type completeStage struct {
	*harness
	studio  studiodomain.Studio
	reports *answers
}

func newCompleteStage(t *testing.T) *completeStage {
	t.Helper()
	h := newHarness(t)
	stage := &completeStage{harness: h, reports: &answers{}}
	h.useScripts(func(session *fakeSession, _ context.Context, prompt string) error {
		switch {
		case strings.Contains(prompt, "開任務"):
			h.call(session, "studio_task_new", `{"task":"整理 TODO"}`)
		case strings.Contains(prompt, "請用 studio_report"):
			stage.reports.add(h.call(session, "studio_report", reportOf(1)))
		}
		return nil
	}, func(session *fakeSession, _ context.Context, _ string) error {
		h.call(session, "studio_steps", `{"steps":[{"text":"讀清單","mark":"done"}]}`)
		h.call(session, "studio_event", `{"kind":"done","summary":"整理完了"}`)
		return nil
	}, nil)
	stage.studio = h.newStudio("整理")
	return stage
}

// reported opens task 1 and waits until its report waits for the owner; it returns the worker that did it.
func (stage *completeStage) reported() *fakeSession {
	stage.t.Helper()
	stage.say(stage.studio.ID, "開任務")
	stage.waitFor("the first report", func() bool { return len(stage.reports.all()) == 1 && stage.task(1).Reviewing() })
	return stage.withRole(roleWorker)[0]
}

// pmPromptsWith counts the prompts with text across every PM.
func (stage *completeStage) pmPromptsWith(text string) int {
	count := 0
	for _, pm := range stage.withRole(rolePM) {
		count += promptsWith(pm, text)
	}
	return count
}

// Feature: 擁有者標完成
//
//	Scenario: PM 交了回報任務只是可以標完成；標完成後才是 done、回報變已讀；PM 不會因此多一個回合，下一個回合才看到；再標一次不變；執行中的任務不能標
//	  Given 任務 #1 的 worker 做完、PM 交了回報
//	  When 擁有者標完成兩次，之後跟 PM 說話
//	  Then 標之前是 review、回報未讀；標完成後 done、有完成時間、沒有未讀，PM 回合數不變；第二次回同一件任務；PM 下一個回合的提示寫著標為完成
//
// spectra-scenario: studios / Report waits for the owner
// spectra-scenario: studios / Owner marks the task complete
func Test_CompleteTask_OwnerMarksTheTaskComplete(t *testing.T) {
	stage := newCompleteStage(t)
	stage.reported()
	before := stage.task(1)
	unreadBefore, _ := stage.repo.Unread(stage.ctx)
	pm := stage.waitRole(rolePM, 1)
	turns := len(pm.promptTexts())

	completed, err := stage.manager.CompleteTask(stage.ctx, 1)
	again, againErr := stage.manager.CompleteTask(stage.ctx, 1)
	turnsAfter := len(pm.promptTexts())
	unreadAfter, _ := stage.repo.Unread(stage.ctx)

	if before.Shown() != studiodomain.TaskReview || len(unreadBefore) != 1 || !strings.Contains(stage.reports.all()[0], "等擁有者看過後標完成") {
		t.Fatalf("before %+v, unread %v, report answer %q", before, unreadBefore, stage.reports.all())
	}
	if err != nil || completed.Shown() != studiodomain.TaskDone || completed.CompletedAt == nil || againErr != nil || again.CompletedAt == nil || !again.CompletedAt.Equal(*completed.CompletedAt) {
		t.Fatalf("completed %+v %v, again %+v %v", completed, err, again, againErr)
	}
	if len(unreadAfter) != 0 || turnsAfter != turns || stage.pmPromptsWith(completedNote) != 0 {
		t.Fatalf("unread %v, PM turns %d then %d", unreadAfter, turns, turnsAfter)
	}
	stage.say(stage.studio.ID, "還在嗎")
	stage.waitFor("the PM to read the notice", func() bool { return stage.pmPromptsWith(completedNote) == 1 })
	if stage.pmPromptsWith("還在嗎") != 1 {
		t.Errorf("PM prompts %q", pm.promptTexts())
	}
}

// Feature: 擁有者要 worker 接著做
//
//	Scenario: 在可以標完成的任務頁說話：任務回到佇列再開始，接回上次 worker 的 agent session，提示寫明擁有者要接著做並附他的話；PM 收到通知；做完 PM 再交一次回報，任務又可以標完成
//	  Given 任務 #1 交了回報，agent session 可以接回
//	  When 擁有者在任務頁說「再補上預設值」
//	  Then Resume 收到上次的 agent session id；第一個 prompt 以接著做開頭並含他的話；輸出有他的話；有「擁有者要接著做」事件；PM 收到通知；之後第二份回報收到，任務 review
//
// spectra-scenario: studios / Owner asks for more
func Test_CompleteTask_OwnerAsksForMore(t *testing.T) {
	stage := newCompleteStage(t)
	first := stage.reported()
	stage.backend.resumable = true

	if _, err := stage.manager.OwnerToTask(stage.ctx, 1, "再補上預設值"); err != nil {
		t.Fatal(err)
	}

	stage.waitFor("the second report", func() bool { return len(stage.reports.all()) == 2 && stage.task(1).Reviewing() })
	sessions := stage.backend.resumedIDs()
	workers := stage.withRole(roleWorker)
	prompt := workers[len(workers)-1].promptTexts()[0]
	if !slices.Equal(sessions, []string{first.ID()}) || !strings.HasPrefix(prompt, reopenedMark) || !strings.Contains(prompt, "[擁有者直接跟你說]\n再補上預設值") || !strings.Contains(prompt, "工作室資料夾：") {
		t.Fatalf("resumed %v, first %s, prompt %q", sessions, first.ID(), prompt)
	}
	if !strings.Contains(stage.reports.all()[1], "回報已收到") || stage.pmPromptsWith(reopenNotice) != 1 {
		t.Fatalf("reports %q, notices %d", stage.reports.all(), stage.pmPromptsWith(reopenNotice))
	}
	if !slices.ContainsFunc(stage.taskEvents(1), func(event studiodomain.Event) bool {
		return event.Kind == studiodomain.EventQueued && event.Summary == "擁有者要接著做：再補上預設值"
	}) {
		t.Errorf("events %+v", stage.taskEvents(1))
	}
	logs, _ := stage.repo.Logs(stage.ctx, 1, 0, 100)
	if !slices.ContainsFunc(logs, func(entry studiodomain.LogEntry) bool {
		return entry.Kind == studiodomain.LogOwner && entry.Body == "再補上預設值"
	}) {
		t.Errorf("logs %+v", logs)
	}
}

// Feature: 擁有者要 worker 接著做
//
//	Scenario: 上次的 agent session 接不回來時開新的，第一個 prompt 是任務、上次的步驟與紀錄、接著做的說明與擁有者的話
//	  Given 任務 #1 交了回報，Resume 會失敗
//	  When 擁有者在任務頁說「再補上預設值」
//	  Then 新 session 的第一個 prompt 以任務開頭，含接著做說明、上次的步驟、最後紀錄與他的話
//
// spectra-scenario: studios / Owner asks for more
func Test_CompleteTask_OwnerAsksForMore_NewSession(t *testing.T) {
	stage := newCompleteStage(t)
	first := stage.reported()

	if _, err := stage.manager.OwnerToTask(stage.ctx, 1, "再補上預設值"); err != nil {
		t.Fatal(err)
	}

	stage.waitFor("the second report", func() bool { return len(stage.reports.all()) == 2 })
	workers := stage.withRole(roleWorker)
	latest := workers[len(workers)-1]
	prompt := latest.promptTexts()[0]
	for _, want := range []string{reopenedFresh, "done：讀清單", "最後一筆紀錄：整理完了", "[擁有者直接跟你說]\n再補上預設值"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, prompt)
		}
	}
	if latest.ID() == first.ID() || !strings.HasPrefix(prompt, "整理 TODO") {
		t.Errorf("worker %s (first %s), prompt %q", latest.ID(), first.ID(), prompt)
	}
}

// Feature: 擁有者標完成
//
//	Scenario: 還在跑的任務不能標完成，也不會被接著做打亂
//	  Given 任務 #1 的 worker 在回合裡
//	  When 擁有者標完成
//	  Then 回狀態錯誤 running
//
// spectra-scenario: studios / Completing a running task is refused
func Test_CompleteTask_RunningTaskIsRefused(t *testing.T) {
	h := newHarness(t)
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO"}`, &answers{}), holdTurn, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開任務")
	h.waitRole(roleWorker, 1)

	_, err := h.manager.CompleteTask(h.ctx, 1)

	var refused *studiodomain.TaskStatusError
	if !errors.As(err, &refused) || refused.Status != studiodomain.TaskRunning {
		t.Fatalf("complete a running task: %v", err)
	}
}
