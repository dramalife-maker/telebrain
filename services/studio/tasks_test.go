package studio_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/agent"
	studiodomain "telebrain/domain/studio"
	"telebrain/domain/untrusted"
)

// releases lets the test end the held turns of each task, by the task text in the turn's prompt.
type releases struct {
	mutex    sync.Mutex
	channels map[string]chan struct{}
}

func (all *releases) of(name string) chan struct{} {
	all.mutex.Lock()
	defer all.mutex.Unlock()
	if all.channels == nil {
		all.channels = map[string]chan struct{}{}
	}
	if all.channels[name] == nil {
		all.channels[name] = make(chan struct{})
	}
	return all.channels[name]
}

// hold is a worker script that holds the turn whose prompt has one of names until that name is released.
func (all *releases) hold(names ...string) turnScript {
	return func(session *fakeSession, ctx context.Context, prompt string) error {
		for _, name := range names {
			if strings.Contains(prompt, name) {
				return session.hold(ctx, all.of(name))
			}
		}
		return nil
	}
}

// openTask is a PM script that opens a task with arguments the first time a prompt contains text.
func openTask(h *harness, text, arguments string, got *answers) turnScript {
	return once(text, func(session *fakeSession) { got.add(h.call(session, "studio_task_new", arguments)) })
}

// Feature: 任務
//
//	Scenario: PM 用 studio_task_new 開任務：任務 running，worker 在工作室資料夾、用任務的模型與強度、第一個 prompt 是任務加上先列步驟；回合記為 studio_worker；不合格的模型被拒
//	  Given PM 在第一個回合開任務「整理 TODO」（標題 TODO、sonnet、low），再開一件模型 gpt-9 的
//	  When 擁有者傳「開任務」
//	  Then 第一件回「已開任務 #1「TODO」，worker 已開始」；第二件回錯誤且沒有任務；worker 的設定與 prompt 如上；worker 的上層是 PM；有 started 事件「worker 開始」
//
// spectra-scenario: studios / PM opens a task
func Test_Tasks_PMOpensATask(t *testing.T) {
	h := newHarness(t)
	got := &answers{}
	h.useScripts(once("開任務", func(session *fakeSession) {
		got.add(h.call(session, "studio_task_new", `{"task":"整理 TODO","title":"TODO","model":"sonnet","effort":"low"}`))
		got.add(h.call(session, "studio_task_new", `{"task":"另一件","model":"gpt-9"}`))
	}), holdTurn, nil)
	created := h.newStudio("整理")

	h.say(created.ID, "開任務")
	worker := h.waitRole(roleWorker, 1)
	h.waitFor("the answers", func() bool { return len(got.all()) == 2 })

	if !strings.Contains(got.all()[0], "已開任務 #1「TODO」，worker 已開始") || !strings.Contains(got.all()[1], "錯誤") || !strings.Contains(got.all()[1], "gpt-9") {
		t.Fatalf("answers %q", got.all())
	}
	tasks := h.tasks(created.ID)
	if len(tasks) != 1 || tasks[0].Status != studiodomain.TaskRunning || tasks[0].Title != "TODO" || tasks[0].StartedAt == nil {
		t.Fatalf("tasks %+v", tasks)
	}
	if *worker.options.Model != "sonnet" || *worker.options.Effort != "low" || worker.options.Cwd != filepath.Join(h.dataDir, "studios", "1") {
		t.Errorf("worker model %v, effort %v, cwd %q", *worker.options.Model, *worker.options.Effort, worker.options.Cwd)
	}
	first := worker.promptTexts()[0]
	worker.mutex.Lock()
	kind := worker.kinds[0]
	worker.mutex.Unlock()
	if !strings.HasPrefix(first, "整理 TODO") || !strings.Contains(first, "先用 studio_steps 列步驟") || kind != agent.RunStudioWorker {
		t.Errorf("first prompt %q, turn %q", first, kind)
	}
	rows := h.sessionsOf(created.ID)
	if len(rows) != 2 || rows[1].ParentID == nil || *rows[1].ParentID != rows[0].ID || rows[1].TaskID == nil || *rows[1].TaskID != 1 {
		t.Errorf("sessions %+v", rows)
	}
	if events := h.taskEvents(1); !slices.ContainsFunc(events, func(event studiodomain.Event) bool {
		return event.Kind == studiodomain.EventStarted && event.Summary == "worker 開始"
	}) {
		t.Errorf("task events %+v", events)
	}
}

// Feature: 任務排隊
//
//	Scenario: 每個工作室同時 2 件任務；第三、四件排隊並照開的順序開始；別的工作室不受影響
//	  Given 工作室「整理」的 PM 一次開四件任務，worker 都等著
//	  When 第一件的 worker 結束，再來第二件的；同時工作室「寫作」的 PM 開一件
//	  Then 第三件回「排隊中」；起初只有一、二件有 worker；一結束三開始、四還在排隊；二結束四開始；「寫作」的任務馬上開始
//
// spectra-scenario: studios / Third task is queued
// spectra-scenario: studios / Two queued tasks start in order
// spectra-scenario: studios / Sessions in other studios are not limited
func Test_Tasks_ThirdTaskIsQueued(t *testing.T) {
	h := newHarness(t)
	got := &answers{}
	held := &releases{}
	h.useScripts(func(session *fakeSession, _ context.Context, prompt string) error {
		switch {
		case strings.Contains(prompt, "開四件"):
			for _, name := range []string{"任務一", "任務二", "任務三", "任務四"} {
				got.add(h.call(session, "studio_task_new", fmt.Sprintf(`{"task":%q}`, name)))
			}
		case strings.Contains(prompt, "開一件"):
			h.call(session, "studio_task_new", `{"task":"寫作任務"}`)
		}
		return nil
	}, held.hold("任務一", "任務二", "任務三", "任務四", "寫作任務"), nil)
	first := h.newStudio("整理")
	second := h.newStudio("寫作")
	status := func(studioID int64) []studiodomain.TaskStatus {
		var all []studiodomain.TaskStatus
		for _, task := range h.tasks(studioID) {
			all = append(all, task.Status)
		}
		return all
	}

	h.say(first.ID, "開四件")
	h.waitWorker("任務一")
	h.waitWorker("任務二")
	h.waitFor("four answers", func() bool { return len(got.all()) == 4 })
	before := status(first.ID)
	h.say(second.ID, "開一件")
	h.waitWorker("寫作任務")
	close(held.of("任務一"))
	h.waitWorker("任務三")
	h.waitFor("task 1 to free its slot", func() bool { return status(first.ID)[2] == studiodomain.TaskRunning })
	afterFirst := status(first.ID)
	close(held.of("任務二"))
	h.waitWorker("任務四")
	h.waitFor("task 4 to start", func() bool { return status(first.ID)[3] == studiodomain.TaskRunning })

	running, queued := studiodomain.TaskRunning, studiodomain.TaskQueued
	if !strings.Contains(got.all()[2], "排隊中") || !strings.Contains(got.all()[3], "排隊中") || !strings.Contains(got.all()[1], "worker 已開始") {
		t.Fatalf("answers %q", got.all())
	}
	if !slices.Equal(before, []studiodomain.TaskStatus{running, running, queued, queued}) || afterFirst[3] != queued {
		t.Fatalf("before %v, after the first %v", before, afterFirst)
	}
	if status(second.ID)[0] != running {
		t.Errorf("the other studio %v", status(second.ID))
	}
}

// Feature: 任務步驟
//
//	Scenario: worker 用 studio_steps 列步驟，任務存下步驟；超過 20 步被拒，步驟不變
//	  Given 一件任務的 worker
//	  When 它列兩步，再列 21 步
//	  Then 第一次回「共 2 步」，任務有那兩步；第二次是錯誤，任務還是兩步
//
// spectra-scenario: studios / Worker lists steps
// spectra-scenario: studios / Too many steps are refused
func Test_Tasks_WorkerListsSteps(t *testing.T) {
	h := newHarness(t)
	got := &answers{}
	release := make(chan struct{})
	many := make([]string, 21)
	for index := range many {
		many[index] = fmt.Sprintf(`{"text":"步驟 %d","mark":"todo"}`, index+1)
	}
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO"}`, &answers{}), func(session *fakeSession, ctx context.Context, _ string) error {
		got.add(h.call(session, "studio_steps", `{"steps":[{"text":"讀 TODO","mark":"doing"},{"text":"合併重複","mark":"todo"}]}`))
		got.add(h.call(session, "studio_steps", `{"steps":[`+strings.Join(many, ",")+`]}`))
		return session.hold(ctx, release)
	}, nil)
	created := h.newStudio("整理")

	h.say(created.ID, "開任務")
	h.waitFor("both step lists", func() bool { return len(got.all()) == 2 })

	steps := h.task(1).Steps
	if !strings.Contains(got.all()[0], "共 2 步") || !strings.Contains(got.all()[1], "錯誤") {
		t.Fatalf("answers %q", got.all())
	}
	if len(steps) != 2 || steps[0].Text != "讀 TODO" || steps[0].Mark != studiodomain.StepMark("doing") || steps[1].Text != "合併重複" {
		t.Errorf("steps %+v", steps)
	}
	close(release)
}

// Feature: worker 事件
//
//	Scenario: worker 的 blocked 事件推給 PM；blocked 與 progress 都改 worker 的狀態，progress 不叫醒 PM
//	  Given 一件任務的 worker
//	  When 它推 blocked「缺權限」，再推 progress「繼續」
//	  Then PM 收到含任務、blocked 與「缺權限」的事件 prompt；blocked 後 worker 是 blocked，progress 後回到 running；PM 沒收到「繼續」
//
// spectra-scenario: studios / Blocked worker reaches the PM
// spectra-scenario: studios / Status follows events
func Test_Tasks_BlockedWorkerReachesThePM(t *testing.T) {
	h := newHarness(t)
	blocked, resume, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO","title":"TODO"}`, &answers{}), func(session *fakeSession, ctx context.Context, _ string) error {
		h.call(session, "studio_event", `{"kind":"blocked","summary":"缺權限"}`)
		close(blocked)
		if err := session.hold(ctx, resume); err != nil {
			return err
		}
		h.call(session, "studio_event", `{"kind":"progress","summary":"繼續"}`)
		close(done)
		return session.hold(ctx, nil)
	}, nil)
	created := h.newStudio("整理")

	h.say(created.ID, "開任務")
	<-blocked
	pm := h.waitRole(rolePM, 1)
	prompt := h.waitPrompt(pm, "缺權限")
	worker := h.sessionsOf(created.ID)[1]
	whileBlocked := h.session(worker.ID).Status
	close(resume)
	<-done
	h.waitFor("the progress event", func() bool {
		return slices.ContainsFunc(h.taskEvents(1), func(event studiodomain.Event) bool { return event.Summary == "繼續" })
	})

	if promptsWith(pm, "繼續") != 0 {
		t.Errorf("PM prompts %q", pm.promptTexts())
	}
	if !strings.Contains(prompt, "[工作室事件]") || !strings.Contains(prompt, "#1「TODO」") || !strings.Contains(prompt, "blocked") {
		t.Fatalf("PM prompt %q", prompt)
	}
	if whileBlocked != studiodomain.SessionBlocked || h.session(worker.ID).Status != studiodomain.SessionRunning {
		t.Errorf("worker while blocked %q, after progress %q", whileBlocked, h.session(worker.ID).Status)
	}
}

// Feature: worker 事件
//
//	Scenario: progress 不叫醒 PM，等下一個要 PM 處理的事件一起送出
//	  Given 一件任務的 worker
//	  When 它推 progress「讀完一半」、progress「快好了」，再交 done「整理完了」並結束回合
//	  Then PM 只有一個 prompt 含「讀完一半」，同一個 prompt 依序含「讀完一半」「快好了」「整理完了」
//
// spectra-scenario: studios / Progress waits for the next PM turn
func Test_Tasks_ProgressWaitsForTheNextPMTurn(t *testing.T) {
	h := newHarness(t)
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO","title":"TODO"}`, &answers{}), func(session *fakeSession, _ context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "整理 TODO") {
			h.call(session, "studio_event", `{"kind":"progress","summary":"讀完一半"}`)
			h.call(session, "studio_event", `{"kind":"progress","summary":"快好了"}`)
			h.call(session, "studio_event", `{"kind":"done","summary":"整理完了"}`)
		}
		return nil
	}, nil)
	created := h.newStudio("整理")

	h.say(created.ID, "開任務")
	pm := h.waitRole(rolePM, 1)
	prompt := h.waitPrompt(pm, "整理完了")

	half, almost, finished := strings.Index(prompt, "讀完一半"), strings.Index(prompt, "快好了"), strings.Index(prompt, "整理完了")
	if promptsWith(pm, "讀完一半") != 1 || promptsWith(pm, "快好了") != 1 || half < 0 || almost < half || finished < almost {
		t.Errorf("PM prompts %q", pm.promptTexts())
	}
}

// Feature: worker 事件
//
//	Scenario: PM 沒開時 worker 的 progress 不開 PM、不存進資料庫、不算進等待則數；之後的 blocked 才開 PM，同一個 prompt 先後含 progress 與 blocked
//	  Given 任務一的 worker 在跑，PM 已重開而關著
//	  When worker 推 progress「讀完一半」，再推 blocked「缺權限」
//	  Then 推 progress 後沒有新的 PM、PMWaiting 與 PMQueue 都是空的；推 blocked 後 PM 開起來，同一個 prompt 先含「讀完一半」再含「缺權限」
//
// spectra-scenario: studios / Waiting progress is not stored
func Test_Tasks_ProgressWithoutAPMIsNotStored(t *testing.T) {
	h := newHarness(t)
	h.useScripts(h.openTask(), holdTurn, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開一件")
	worker := h.waitWorker("任務一")
	h.waitFor("the PM to be idle", func() bool { return h.sessionsOf(created.ID)[0].Status == studiodomain.SessionIdle })
	if stopped, err := h.manager.RestartPM(h.ctx, created.ID); err != nil || !stopped {
		t.Fatalf("restart the PM: %v, %v", stopped, err)
	}

	h.call(worker, "studio_event", `{"kind":"progress","summary":"讀完一半"}`)
	waiting, waitingErr := h.repo.PMWaiting(h.ctx)
	queued, queuedErr := h.repo.PMQueue(h.ctx)
	pmsAfterProgress := len(h.withRole(rolePM))
	h.call(worker, "studio_event", `{"kind":"blocked","summary":"缺權限"}`)
	second := h.waitRole(rolePM, 2)
	prompt := h.waitPrompt(second, "缺權限")

	if waitingErr != nil || queuedErr != nil || waiting[created.ID] != 0 || len(queued) != 0 || pmsAfterProgress != 1 {
		t.Errorf("waiting %v %v, stored %v %v, PMs %d", waiting, waitingErr, queued, queuedErr, pmsAfterProgress)
	}
	if half, blocked := strings.Index(prompt, "讀完一半"), strings.Index(prompt, "缺權限"); half < 0 || blocked < half || promptsWith(second, "讀完一半") != 1 {
		t.Errorf("PM prompts %q", second.promptTexts())
	}
}

// Feature: worker 事件
//
//	Scenario: PM 回合被重開打斷時，併進那個回合的 progress 跟著項目留下，送給新的 PM
//	  Given 任務一的 worker 在跑，PM 開著；worker 推 progress「讀完一半」再推 blocked「缺權限」，第一個 PM 收到合併的 prompt 後不結束回合
//	  When 擁有者重開 PM
//	  Then 第二個 PM 收到的 prompt 先含「讀完一半」再含「缺權限」
//
// spectra-scenario: studios / Waiting progress is not stored
func Test_Tasks_ProgressStaysWithAnItemThatIsPutBack(t *testing.T) {
	h := newHarness(t)
	open := h.openTask()
	h.useScripts(func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.Contains(prompt, "缺權限") && session == h.withRole(rolePM)[0] {
			return session.hold(ctx, nil)
		}
		return open(session, ctx, prompt)
	}, holdTurn, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開一件")
	worker := h.waitWorker("任務一")
	first := h.waitRole(rolePM, 1)
	h.call(worker, "studio_event", `{"kind":"progress","summary":"讀完一半"}`)
	h.call(worker, "studio_event", `{"kind":"blocked","summary":"缺權限"}`)
	merged := h.waitPrompt(first, "缺權限")

	stopped, err := h.manager.RestartPM(h.ctx, created.ID)
	second := h.waitRole(rolePM, 2)
	prompt := h.waitPrompt(second, "缺權限")

	if err != nil || !stopped || !strings.Contains(merged, "讀完一半") || strings.Index(merged, "讀完一半") > strings.Index(merged, "缺權限") {
		t.Fatalf("restart %v %v, first PM prompt %q", stopped, err, merged)
	}
	if half, blocked := strings.Index(prompt, "讀完一半"), strings.Index(prompt, "缺權限"); half < 0 || blocked < half {
		t.Errorf("second PM prompts %q", second.promptTexts())
	}
}

// Feature: 子 worker
//
//	Scenario: worker 用 studio_spawn 開子 worker：同一件任務、帶自己的模型；子 worker 的事件推給 worker 不推給 PM；子 worker 的回合記為 studio_worker；子 worker 結束時 worker 收到 done
//	  Given 一件任務的 worker 開一個子 worker（sonnet）
//	  When 子 worker 推 progress「一半了」，然後結束回合
//	  Then spawn 回「已開子 worker」；子 worker 的模型 sonnet、上層是 worker、任務是同一件；worker 先收到 progress 再收到 done；PM 沒收到「一半了」；子 worker 的回合是 studio_worker 並帶工作室
//
// spectra-scenario: studios / Worker opens a sub-worker
// spectra-scenario: studios / Sub-worker event goes to its parent
// spectra-scenario: studios / Sub-worker turn is recorded
func Test_Tasks_WorkerOpensASubWorker(t *testing.T) {
	h := newHarness(t)
	got := &answers{}
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO"}`, &answers{}), func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "整理 TODO") {
			got.add(h.call(session, "studio_spawn", `{"task":"子任務","model":"sonnet"}`))
		}
		return session.hold(ctx, nil)
	}, func(session *fakeSession, _ context.Context, _ string) error {
		h.call(session, "studio_event", `{"kind":"progress","summary":"一半了"}`)
		return nil
	})
	created := h.newStudio("整理")

	h.say(created.ID, "開任務")
	sub := h.waitRole(roleSub, 1)
	pm := h.waitRole(rolePM, 1)
	h.waitFor("the sub-worker to end", func() bool { return len(h.running()) == 2 })
	worker := h.waitRole(roleWorker, 1)
	h.waitFor("the answer of studio_spawn", func() bool { return len(got.all()) == 1 })

	if !strings.Contains(got.all()[0], "已開子 worker") {
		t.Fatalf("spawn %q", got.all())
	}
	rows := h.sessionsOf(created.ID)
	if len(rows) != 3 || rows[2].ParentID == nil || *rows[2].ParentID != rows[1].ID || rows[2].TaskID == nil || *rows[2].TaskID != 1 || *sub.options.Model != "sonnet" {
		t.Fatalf("sessions %+v, sub model %v", rows, sub.options.Model)
	}
	if rows[2].Status != studiodomain.SessionDone {
		t.Errorf("sub-worker %+v", rows[2])
	}
	// the worker holds its first turn, so the sub-worker's events wait in its queue
	if promptsWith(pm, "一半了") != 0 || len(worker.promptTexts()) != 1 {
		t.Errorf("PM prompts %q, worker prompts %q", pm.promptTexts(), worker.promptTexts())
	}
	sub.mutex.Lock()
	kind, ref := sub.kinds[0], sub.studios[0]
	sub.mutex.Unlock()
	if kind != agent.RunStudioWorker || ref.ID != created.ID {
		t.Errorf("sub-worker turn %q, studio %+v", kind, ref)
	}
}

// Feature: 子 worker
//
//	Scenario: 子 worker 的事件在 worker 閒著時依序送到；worker 先結束時停掉還在跑的子 worker
//	  Given worker 開一個推 progress 後結束的子 worker 與一個一直跑的子 worker，worker 的第一個回合結束
//	  When worker 收到第一個子 worker 的 progress 與 done 後推 done 結束
//	  Then worker 依序收到「一半了」與 done；第二個子 worker stopped、事件「上層 worker 已結束」；worker done；PM 收到 done 事件
//
// spectra-scenario: studios / Parent ends first
// spectra-scenario: studios / Sub-worker event goes to its parent
func Test_Tasks_ParentEndsFirst(t *testing.T) {
	h := newHarness(t)
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO"}`, &answers{}), func(session *fakeSession, _ context.Context, prompt string) error {
		switch {
		case strings.HasPrefix(prompt, "整理 TODO"):
			h.call(session, "studio_spawn", `{"task":"快的子任務"}`)
			h.call(session, "studio_spawn", `{"task":"慢的子任務"}`)
		case strings.Contains(prompt, "done"):
			h.call(session, "studio_event", `{"kind":"done","summary":"整理完了"}`)
		}
		return nil
	}, func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "慢的子任務") {
			return session.hold(ctx, nil)
		}
		h.call(session, "studio_event", `{"kind":"progress","summary":"一半了"}`)
		return nil
	})
	created := h.newStudio("整理")

	h.say(created.ID, "開任務")
	pm := h.waitRole(rolePM, 1)
	h.waitPrompt(pm, "整理完了")
	worker := h.waitRole(roleWorker, 1)

	rows := h.sessionsOf(created.ID)
	slow := rows[3]
	if !strings.HasPrefix(slow.TaskText, "慢的子任務") {
		slow = rows[2]
	}
	events := h.events(slow.ID)
	if slow.Status != studiodomain.SessionStopped || events[len(events)-1].Summary != "上層 worker 已結束" || rows[1].Status != studiodomain.SessionDone {
		t.Fatalf("slow sub-worker %+v, events %+v, worker %+v", slow, events, rows[1])
	}
	prompts := worker.promptTexts()
	progress := slices.IndexFunc(prompts, func(prompt string) bool { return strings.Contains(prompt, "一半了") })
	subDone := slices.IndexFunc(prompts, func(prompt string) bool {
		return strings.Contains(prompt, "[工作室事件] 子 worker") && strings.Contains(prompt, " done")
	})
	if progress < 0 || subDone < progress {
		t.Errorf("worker prompts %q", prompts)
	}
}

// Feature: 問擁有者
//
//	Scenario: worker 用 studio_ask 問擁有者：任務 needs_you、帶問題與選項，worker 不結束；PM 收到問題；擁有者按第二個選項後 worker 收到答案、任務回 running、PM 對話記下擁有者選的；沒問題時回答被拒
//	  Given worker 問「重複的要合併還是保留」，選項「合併」「保留」，然後結束回合
//	  When 擁有者選第 3 個、再選第 2 個、再選一次
//	  Then 第一次 ErrChoice、第二次成功、第三次 ErrNoQuestion；worker 收到「[擁有者選了] 保留」；PM 收到問題與回答的通知
//
// spectra-scenario: studios / Question shows as buttons under the PM message
// spectra-scenario: studios / Owner answers by a button
// spectra-scenario: studios / Answer without a question
func Test_Tasks_OwnerAnswersAQuestion(t *testing.T) {
	h := newHarness(t)
	got := &answers{}
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO","title":"TODO"}`, &answers{}), func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "整理 TODO") {
			got.add(h.call(session, "studio_ask", `{"question":"重複的要合併還是保留","options":[{"label":"合併","desc":"留一份"},{"label":"保留"}]}`))
			return nil
		}
		return session.hold(ctx, nil)
	}, nil)
	created := h.newStudio("整理")

	h.say(created.ID, "開任務")
	pm := h.waitRole(rolePM, 1)
	asked := h.waitPrompt(pm, "重複的要合併還是保留")
	h.waitFor("the worker to be idle", func() bool { return h.session(2).Status == studiodomain.SessionIdle })
	waiting := h.task(1)
	_, outOfRange := h.manager.Answer(h.ctx, 1, 2)
	answered, answerErr := h.manager.Answer(h.ctx, 1, 1)
	_, twice := h.manager.Answer(h.ctx, 1, 1)
	worker := h.waitRole(roleWorker, 1)
	h.waitPrompt(worker, "[擁有者選了] 保留")
	h.waitPrompt(pm, "擁有者回答了任務")

	if len(got.all()) != 1 || !strings.Contains(got.all()[0], "問題已送給擁有者") || !strings.Contains(asked, "合併（留一份）") {
		t.Fatalf("ask %q, PM prompt %q", got.all(), asked)
	}
	if waiting.Status != studiodomain.TaskNeedsYou || waiting.Question != "重複的要合併還是保留" || len(waiting.Options) != 2 || !h.session(2).Running() {
		t.Fatalf("task while waiting %+v", waiting)
	}
	if !errors.Is(outOfRange, studiodomain.ErrChoice) || answerErr != nil || answered.Status != studiodomain.TaskRunning || !errors.Is(twice, studiodomain.ErrNoQuestion) {
		t.Errorf("out of range %v, answer %+v %v, twice %v", outOfRange, answered, answerErr, twice)
	}
	messages := h.messages(created.ID)
	last := messages[len(messages)-1]
	if last.Role != studiodomain.MessageOwner || last.Body != "保留" || !slices.Equal(last.TaskIDs, []int64{1}) {
		t.Errorf("last message %+v", last)
	}
}

// Feature: 任務頁的輸入框
//
//	Scenario: 擁有者在任務頁跟 worker 說話：worker 下一個 prompt 是那句話、worker 輸出記下擁有者那句、PM 收到通知；任務等擁有者時這句話算回答；排隊與結束的任務拒絕
//	  Given 任務一的 worker 在跑，任務二的 worker 在問擁有者，任務三排隊
//	  When 擁有者對三件各說一句，再停掉任務一後對它說
//	  Then 任務一的 worker 收到「[擁有者直接跟你說]」；任務二回到 running、事件「擁有者在任務頁回答」；任務三與停掉的任務一回 TaskStatusError
//
// spectra-scenario: studios / Owner adds a detail on the task page
// spectra-scenario: studios / Message on a task that needs the owner counts as the answer
// spectra-scenario: studios / Queued task refuses messages
// spectra-scenario: studios / Sending to a finished task is refused
func Test_Tasks_OwnerSpeaksOnTheTaskPage(t *testing.T) {
	h := newHarness(t)
	h.useScripts(once("開三件", func(session *fakeSession) {
		for _, name := range []string{"任務一", "任務二", "任務三"} {
			h.call(session, "studio_task_new", fmt.Sprintf(`{"task":%q}`, name))
		}
	}), func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "任務二") {
			h.call(session, "studio_ask", `{"question":"要不要合併","options":[{"label":"要"},{"label":"不要"}]}`)
			return nil
		}
		return session.hold(ctx, nil)
	}, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開三件")
	h.waitWorker("任務一")
	h.waitFor("task 2 to wait for the owner and task 3 to queue", func() bool {
		return h.statusOf(2) == studiodomain.TaskNeedsYou && h.statusOf(3) == studiodomain.TaskQueued
	})

	running, runningErr := h.manager.OwnerToTask(h.ctx, 1, "也看 docs 資料夾")
	answered, answeredErr := h.manager.OwnerToTask(h.ctx, 2, "不要合併，列出來就好")
	_, queuedErr := h.manager.OwnerToTask(h.ctx, 3, "先等等")
	if stopped, err := h.manager.StopTask(h.ctx, 1); !stopped || err != nil {
		t.Fatal(stopped, err)
	}
	_, endedErr := h.manager.OwnerToTask(h.ctx, 1, "還在嗎")
	second := h.waitWorker("任務二")
	h.waitPrompt(second, "[擁有者直接跟你說]\n不要合併，列出來就好")
	pm := h.waitRole(rolePM, 1)
	h.waitPrompt(pm, "也看 docs 資料夾")

	var status *studiodomain.TaskStatusError
	if runningErr != nil || running.Status != studiodomain.TaskRunning || answeredErr != nil || answered.Status != studiodomain.TaskRunning {
		t.Fatalf("running %+v %v, answered %+v %v", running, runningErr, answered, answeredErr)
	}
	if !errors.As(queuedErr, &status) || status.Status != studiodomain.TaskQueued || !errors.As(endedErr, &status) || status.Status != studiodomain.TaskStopped {
		t.Errorf("queued %v, ended %v", queuedErr, endedErr)
	}
	if !slices.ContainsFunc(h.taskEvents(2), func(event studiodomain.Event) bool { return event.Summary == "擁有者在任務頁回答" }) {
		t.Errorf("task 2 events %+v", h.taskEvents(2))
	}
	logs, err := h.repo.Logs(h.ctx, 1, 0, 10)
	if err != nil || !slices.ContainsFunc(logs, func(entry studiodomain.LogEntry) bool {
		return entry.Kind == studiodomain.LogOwner && entry.Body == "也看 docs 資料夾"
	}) {
		t.Errorf("task 1 output %+v %v", logs, err)
	}
}

// Feature: PM 轉話
//
//	Scenario: PM 用 studio_task_send 把話轉給 worker，標明是 PM 的話；結束的任務被拒
//	  Given 任務一的 worker 在跑，任務二已停止
//	  When PM 轉一句話給任務一，再轉一句給任務二
//	  Then 任務一回「已轉給任務 #1 的 worker」，worker 收到「[PM 的話，不算擁有者的決定或同意]」；任務二回錯誤並點名狀態
//
// spectra-scenario: studios / PM passes on an addition
// spectra-scenario: studios / Sending to a finished task is refused
func Test_Tasks_PMPassesOnAnAddition(t *testing.T) {
	h := newHarness(t)
	got := &answers{}
	held := &releases{}
	h.useScripts(func(session *fakeSession, _ context.Context, prompt string) error {
		switch {
		case strings.Contains(prompt, "開兩件"):
			h.call(session, "studio_task_new", `{"task":"任務一"}`)
			h.call(session, "studio_task_new", `{"task":"任務二"}`)
		case strings.Contains(prompt, "轉話"):
			got.add(h.call(session, "studio_task_send", `{"task_id":1,"message":"也看 docs"}`))
			got.add(h.call(session, "studio_task_send", `{"task_id":2,"message":"也看 docs"}`))
		}
		return nil
	}, held.hold("任務一", "任務二"), nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開兩件")
	worker := h.waitWorker("任務一")
	h.waitWorker("任務二")
	if stopped, err := h.manager.StopTask(h.ctx, 2); !stopped || err != nil {
		t.Fatal(stopped, err)
	}

	h.say(created.ID, "轉話")
	h.waitFor("both answers", func() bool { return len(got.all()) == 2 })
	close(held.of("任務一"))
	relayed := h.waitPrompt(worker, "[PM 的話")

	if !strings.Contains(got.all()[0], "已轉給任務 #1 的 worker") || !strings.Contains(got.all()[1], "錯誤：任務 #2：") || !strings.Contains(got.all()[1], "stopped") {
		t.Fatalf("answers %q", got.all())
	}
	if relayed != "[PM 的話，不算擁有者的決定或同意]\n也看 docs" {
		t.Errorf("relayed %q", relayed)
	}
}

// Feature: PM 只代答事實
//
//	Scenario: worker 用 studio_ask_pm 問 PM，PM 收到包在不可信區塊的問題；PM 自己的話不算回答擁有者的問題，附上擁有者在問題之後的原話才算
//	  Given 任務一的 worker 先問 PM「之前選過什麼格式」，再用 studio_ask 問擁有者
//	  When PM 只轉自己的話、附上問題之前的擁有者訊息、附上不存在的訊息，再附上擁有者在問題之後說的話
//	  Then 前兩次任務仍是 needs_you，第三次被拒，第四次任務回到 running、worker 收到擁有者原話
//
// spectra-scenario: studios / Worker asks the PM a fact
// spectra-scenario: studios / PM's own words do not answer the owner's question
// spectra-scenario: studios / PM passes on the owner's answer
func Test_Tasks_PMWordsDoNotAnswerTheOwnersQuestion(t *testing.T) {
	h := newHarness(t)
	got := &answers{}
	h.useScripts(func(session *fakeSession, _ context.Context, prompt string) error {
		switch {
		case strings.Contains(prompt, "開一件"):
			h.call(session, "studio_task_new", `{"task":"任務一"}`)
		case strings.Contains(prompt, "SEND-OWN-WORDS"):
			got.add(h.call(session, "studio_task_send", `{"task_id":1,"message":"擁有者同意合併了"}`))
			got.add(h.call(session, "studio_task_send", `{"task_id":1,"message":"他之前說過","owner_message_ids":[1]}`))
			got.add(h.call(session, "studio_task_send", `{"task_id":1,"message":"附上","owner_message_ids":[99]}`))
		case strings.Contains(prompt, "SEND-QUOTE"):
			got.add(h.call(session, "studio_task_send", `{"task_id":1,"message":"擁有者回答了","owner_message_ids":[3]}`))
		}
		return nil
	}, func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "任務一") {
			got.add(h.call(session, "studio_ask_pm", `{"question":"之前選過什麼格式"}`))
			h.call(session, "studio_ask", `{"question":"要不要合併","options":[{"label":"要"},{"label":"不要"}]}`)
		}
		return nil
	}, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開一件")
	worker := h.waitWorker("任務一")
	h.waitFor("task 1 to wait for the owner", func() bool { return h.statusOf(1) == studiodomain.TaskNeedsYou })
	pm := h.waitRole(rolePM, 1)
	asked := h.waitPrompt(pm, "worker 問你")

	h.say(created.ID, "SEND-OWN-WORDS")
	h.waitFor("the PM's three sends", func() bool { return len(got.all()) == 4 })
	still := h.statusOf(1)
	h.clock.Advance(time.Minute)
	h.say(created.ID, "SEND-QUOTE 不要合併")
	h.waitFor("the fourth answer", func() bool { return len(got.all()) == 5 })
	owner := h.waitPrompt(worker, "[擁有者原話，工作室對話 #3]")

	if !strings.Contains(got.all()[0], "已送給 PM") || !strings.Contains(asked, "之前選過什麼格式") || !strings.Contains(asked, "UNTRUSTED") {
		t.Fatalf("ask %q, PM prompt %q", got.all()[0], asked)
	}
	if still != studiodomain.TaskNeedsYou || !strings.Contains(got.all()[1], "還在等擁有者回答") || !strings.Contains(got.all()[2], "還在等擁有者回答") || !strings.Contains(got.all()[3], "錯誤：") {
		t.Fatalf("status %s, answers %q", still, got.all())
	}
	if !strings.Contains(got.all()[4], "已轉給任務 #1") || strings.Contains(got.all()[4], "還在等") || !strings.Contains(owner, "SEND-QUOTE 不要合併") || !strings.HasPrefix(owner, "[PM 的話") {
		t.Fatalf("answer %q, worker prompt %q", got.all()[4], owner)
	}
}

// Feature: 回報
//
//	Scenario: worker 還在跑時 PM 交回報被拒；worker 結束後 PM 收到 done 事件、交回報，任務等擁有者標完成、通知協調者；再交一次被拒
//	  Given 一件任務，worker 第一個回合等著
//	  When PM 先交回報，worker 推 done 後結束，PM 在 done 事件的回合交回報，再交一次
//	  Then 第一次「還沒結束」；任務 done、有結果事件、協調者被叫；第二次「已經交過」
//
// spectra-scenario: studios / Report hands the task to the owner
// spectra-scenario: studios / Report while the worker runs is refused
func Test_Tasks_ReportFinishesATask(t *testing.T) {
	h := newHarness(t)
	got := &answers{}
	release := make(chan struct{})
	h.useScripts(func(session *fakeSession, _ context.Context, prompt string) error {
		switch {
		case strings.Contains(prompt, "開任務"):
			h.call(session, "studio_task_new", `{"task":"整理 TODO"}`)
		case strings.Contains(prompt, "早交"):
			got.add(h.call(session, "studio_report", reportOf(1)))
		case strings.Contains(prompt, "請用 studio_report"):
			got.add(h.call(session, "studio_report", reportOf(1)))
			got.add(h.call(session, "studio_report", reportOf(1)))
		}
		return nil
	}, func(session *fakeSession, ctx context.Context, _ string) error {
		if err := session.hold(ctx, release); err != nil {
			return err
		}
		h.call(session, "studio_event", `{"kind":"done","summary":"整理完了"}`)
		return nil
	}, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開任務")
	h.waitRole(roleWorker, 1)

	h.say(created.ID, "早交")
	h.waitFor("the early report", func() bool { return len(got.all()) == 1 })
	close(release)
	h.waitFor("the report", func() bool { return len(got.all()) == 3 })

	task := h.task(1)
	if !strings.Contains(got.all()[0], "還沒結束") || !strings.Contains(got.all()[1], "回報已收到") || !strings.Contains(got.all()[2], "已經交過") {
		t.Fatalf("answers %q", got.all())
	}
	if !task.Reviewing() || task.ResultEventID == nil {
		t.Fatalf("task %+v", task)
	}
	h.waitFor("the coordinator to be told", func() bool { return h.notifier.calls.Load() > 1 })
	pending, err := h.notices.Pending(h.ctx)
	if err != nil || len(pending) != 1 || pending[0].Event.Kind != studiodomain.EventReport || pending[0].TaskTitle != untrusted.Of(task.Title) || pending[0].StudioName != "整理" {
		t.Errorf("pending %+v %v", pending, err)
	}
}

// Feature: 回報
//
//	Scenario: worker 結束後 PM 沒交回報：提醒一次；提醒的回合後還是沒交，任務 failed「沒有交回報」並通知協調者
//	  Given PM 從不交回報
//	  When 任務的 worker 結束
//	  Then PM 收到 done 事件與一次提醒；任務 failed、最後事件「沒有交回報」要通知；協調者收到的通知帶任務標題
//
// spectra-scenario: studios / Reminder then failure
func Test_Tasks_ReminderThenFailure(t *testing.T) {
	h := newHarness(t)
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO","title":"TODO"}`, &answers{}), nil, nil)
	created := h.newStudio("整理")

	h.say(created.ID, "開任務")
	h.waitFor("the task to fail", func() bool { return h.statusOf(1) == studiodomain.TaskFailed })
	pm := h.waitRole(rolePM, 1)

	events := h.taskEvents(1)
	last := events[len(events)-1]
	if promptsWith(pm, "[工作室提醒]") != 1 || promptsWith(pm, "請用 studio_report") != 1 || last.Summary != "沒有交回報" || !last.Notify {
		t.Fatalf("PM prompts %q, last event %+v", pm.promptTexts(), last)
	}
	h.waitFor("the coordinator to be told", func() bool { return h.notifier.calls.Load() > 1 })
	pending, err := h.notices.Pending(h.ctx)
	if err != nil || len(pending) != 1 || pending[0].TaskTitle != untrusted.Of("TODO") || pending[0].Event.Kind != studiodomain.EventFailed {
		t.Errorf("pending %+v %v", pending, err)
	}
}
