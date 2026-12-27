package studio_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	studiodomain "telebrain/domain/studio"
)

const (
	continueMark = "你剛才被程式重啟中斷"
	stoppedMark  = "擁有者把這件任務停掉了，現在要你接著做"
	freshMark    = "接續被程式重啟中斷的任務"
	resumedMark  = "擁有者接續了被程式重啟打斷的任務"
)

// resumeStage is a harness whose PM opens a task per owner message "開 <name>". The first worker of the task 掃描 lists a
// step, reports progress, opens a sub-worker and stays in its turn, as every later worker does without reporting.
type resumeStage struct {
	*harness
	studio  studiodomain.Studio
	release map[string]chan struct{}
	// asks makes the first worker of 掃描 ask the owner and end its turn.
	asks bool
}

func newResumeStage(t *testing.T) *resumeStage {
	t.Helper()
	h := newHarness(t)
	stage := &resumeStage{harness: h, release: map[string]chan struct{}{}}
	stage.studio = h.newStudio("整理")
	var once sync.Once
	var mutex sync.Mutex
	h.useScripts(func(session *fakeSession, _ context.Context, prompt string) error {
		if _, name, ok := strings.Cut(prompt, "\n開 "); ok {
			name, _, _ = strings.Cut(name, "\n")
			h.call(session, "studio_task_new", `{"task":"`+name+`"}`)
		}
		return nil
	}, func(session *fakeSession, ctx context.Context, prompt string) error {
		first := false
		if strings.HasPrefix(prompt, "掃描") {
			once.Do(func() { first = true })
		}
		if first && stage.asks {
			h.call(session, "studio_event", `{"kind":"progress","summary":"讀到第 3 個檔"}`)
			h.call(session, "studio_ask", `{"question":"要合併嗎","options":[{"label":"合併重複的"},{"label":"全部保留"}]}`)
			return nil
		}
		if first {
			h.call(session, "studio_steps", `{"steps":[{"text":"讀清單","mark":"done"},{"text":"合併重複","mark":"doing"}]}`)
			h.call(session, "studio_event", `{"kind":"progress","summary":"讀到第 3 個檔"}`)
			h.call(session, "studio_spawn", `{"task":"列出檔案"}`)
		}
		mutex.Lock()
		task, _, _ := strings.Cut(prompt, "\n")
		release := stage.release[task]
		mutex.Unlock()
		return session.hold(ctx, release)
	}, func(session *fakeSession, ctx context.Context, _ string) error {
		return session.hold(ctx, nil)
	})
	return stage
}

// open asks the PM for a task named name and waits until it has the status.
func (stage *resumeStage) open(id int64, name string, status studiodomain.TaskStatus) {
	stage.t.Helper()
	stage.say(stage.studio.ID, "開 "+name)
	stage.waitFor(name+" "+string(status), func() bool {
		tasks := stage.tasks(stage.studio.ID)
		return slices.ContainsFunc(tasks, func(task studiodomain.Task) bool { return task.ID == id && task.Status == status })
	})
}

// interrupted opens task 1, waits for its worker to report progress and restarts the program; it returns the agent
// session id of the interrupted worker.
func (stage *resumeStage) interrupted() string {
	stage.t.Helper()
	stage.open(1, "掃描", studiodomain.TaskRunning)
	worker := stage.waitWorker("掃描")
	stage.waitFor("the progress", func() bool {
		return slices.ContainsFunc(stage.taskEvents(1), func(event studiodomain.Event) bool { return event.Summary == "讀到第 3 個檔" })
	})
	stage.waitWorker("列出檔案")
	stage.restart()
	if task := stage.task(1); task.Status != studiodomain.TaskFailed {
		stage.t.Fatalf("task after the restart: %+v", task)
	}
	return worker.ID()
}

// agentRecorded waits until the agent session of the worker of a task is stored, which its first turn does not wait for.
func (stage *resumeStage) agentRecorded(taskID int64) {
	stage.t.Helper()
	stage.waitFor("the agent session to be stored", func() bool {
		sessions, err := stage.repo.TaskSessions(stage.ctx, taskID)
		return err == nil && len(sessions) > 0 && sessions[0].ACPSessionID != nil
	})
}

// latest is the newest agent session that had a turn as a worker.
func (stage *resumeStage) latest() *fakeSession {
	workers := stage.withRole(roleWorker)
	return workers[len(workers)-1]
}

func (stage *resumeStage) resume(id int64) studiodomain.Task {
	stage.t.Helper()
	task, err := stage.manager.ResumeTask(stage.ctx, id)
	if err != nil {
		stage.t.Fatal(err)
	}
	return task
}

// resumeNotices are the PM prompts that say the owner resumed a task, across every PM.
func (stage *resumeStage) resumeNotices() []string {
	var found []string
	for _, pm := range stage.withRole(rolePM) {
		for _, prompt := range pm.promptTexts() {
			if strings.Contains(prompt, resumedMark) {
				found = append(found, prompt)
			}
		}
	}
	return found
}

// Feature: 接續被重啟打斷的任務
//
//	Scenario: 重啟打斷後按接續：任務回到執行中，新的 worker session 接回舊的 agent session，送接續提示與現在能碰的範圍；PM 收到一則通知
//	  Given 任務 #1 的 worker 列了步驟、回報了進度、開了一個子 worker，之後程式重啟
//	  When 擁有者接續 #1
//	  Then 任務 running、保留步驟與標題；Resume 收到舊的 agent session id、沒有開新的；第一個 prompt 是接續提示加工作室資料夾；新 token 有效；寫 started「接續」；PM 恰好一則通知
//
// spectra-scenario: studios / Resume after a restart
func Test_ResumeTask_GoesOnWithTheInterruptedAgentSession(t *testing.T) {
	stage := newResumeStage(t)
	old := stage.interrupted()
	stage.backend.resumable = true
	before := stage.task(1)
	opens := stage.backend.opens.Load()

	task := stage.resume(1)

	if task.Status != studiodomain.TaskRunning || task.EndedAt != nil || task.Title != before.Title || !slices.Equal(task.Steps, before.Steps) || len(task.Steps) != 2 {
		t.Fatalf("task %+v, was %+v", task, before)
	}
	stage.waitFor("the continue prompt", func() bool {
		worker := stage.latest()
		return worker.ID() == old && len(worker.promptTexts()) == 1 && strings.HasPrefix(worker.promptTexts()[0], continueMark)
	})
	worker := stage.latest()
	prompt := worker.promptTexts()[0]
	if !slices.Equal(stage.backend.resumedIDs(), []string{old}) || !strings.Contains(prompt, "工作室資料夾：") || !stage.runs.Known(worker.options.MCPServers[0].Token) {
		t.Fatalf("resumed %v, prompt %q", stage.backend.resumedIDs(), prompt)
	}
	if !slices.ContainsFunc(stage.taskEvents(1), func(event studiodomain.Event) bool {
		return event.Kind == studiodomain.EventStarted && event.Summary == "接續"
	}) {
		t.Errorf("events %+v", stage.taskEvents(1))
	}
	stage.waitFor("the PM to be told", func() bool { return len(stage.resumeNotices()) == 1 })
	if got := stage.backend.opens.Load() - opens; got != 1 {
		t.Errorf("%d agent sessions were opened anew, want only the PM's", got)
	}
}

// Feature: 接續被重啟打斷的任務
//
//	Scenario: 舊的 agent session 接不回來時開新的，第一個 prompt 是任務、步驟與最後一筆紀錄，寫明是接續
//	  Given 任務 #1 被重啟打斷，Resume 會失敗
//	  When 接續
//	  Then 新的 session 的第一個 prompt 以任務開頭，含接續說明、兩個步驟與最後的進度；任務 running
//
// spectra-scenario: studios / Agent session cannot be resumed
func Test_ResumeTask_OpensANewSessionWhenTheOldOneCannotBeResumed(t *testing.T) {
	stage := newResumeStage(t)
	old := stage.interrupted()

	task := stage.resume(1)

	stage.waitFor("the new worker", func() bool {
		worker := stage.latest()
		return worker.ID() != old && len(worker.promptTexts()) == 1
	})
	prompt := stage.latest().promptTexts()[0]
	for _, want := range []string{freshMark, "done：讀清單", "doing：合併重複", "最後一筆紀錄：讀到第 3 個檔", "工作室資料夾："} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, prompt)
		}
	}
	if !strings.HasPrefix(prompt, "掃描") || strings.Contains(prompt, continueMark) || task.Status != studiodomain.TaskRunning || !slices.Equal(stage.backend.resumedIDs(), []string{old}) {
		t.Errorf("task %+v, resumed %v, prompt %q", task, stage.backend.resumedIDs(), prompt)
	}
}

// Feature: 接續被重啟打斷的任務
//
//	Scenario: 工作室已有 2 件在跑時接續的任務排隊，有一件結束才開始
//	  Given 任務 #1 被打斷，之後開了 #2、#3 且都在跑
//	  When 接續 #1，之後停止 #2
//	  Then 接續時 #1 是 queued、沒有呼叫 Resume；#2 停掉後 #1 running 並接回舊 session
//
// spectra-scenario: studios / Resume waits for room
func Test_ResumeTask_WaitsForRoom(t *testing.T) {
	stage := newResumeStage(t)
	old := stage.interrupted()
	stage.backend.resumable = true
	stage.open(2, "整理甲", studiodomain.TaskRunning)
	stage.open(3, "整理乙", studiodomain.TaskRunning)

	queued := stage.resume(1)
	while := stage.backend.resumedIDs()
	if _, err := stage.manager.StopTask(stage.ctx, 2); err != nil {
		t.Fatal(err)
	}

	stage.waitFor("task 1 to run", func() bool { return stage.statusOf(1) == studiodomain.TaskRunning })
	if queued.Status != studiodomain.TaskQueued || queued.StartedAt != nil || len(while) != 0 || !slices.Equal(stage.backend.resumedIDs(), []string{old}) {
		t.Fatalf("queued %+v, resumed before %v, after %v", queued, while, stage.backend.resumedIDs())
	}
}

// Feature: 接續被重啟打斷的任務
//
//	Scenario: 暫停中接續只排隊；排著時再重啟一次，繼續後仍接回原本的 session
//	  Given 任務 #1 被打斷，工作室暫停
//	  When 接續，再重啟一次，之後繼續
//	  Then 暫停中 queued 且不呼叫 Resume；繼續後 running、接回舊 session
//
// spectra-scenario: studios / Resume after a restart
func Test_ResumeTask_WaitsWhilePaused(t *testing.T) {
	stage := newResumeStage(t)
	old := stage.interrupted()
	stage.backend.resumable = true
	if _, err := stage.manager.SetPaused(stage.ctx, stage.studio.ID, true); err != nil {
		t.Fatal(err)
	}

	queued := stage.resume(1)
	stage.restart()
	paused := stage.statusOf(1)
	while := stage.backend.resumedIDs()
	if _, err := stage.manager.SetPaused(stage.ctx, stage.studio.ID, false); err != nil {
		t.Fatal(err)
	}

	stage.waitFor("task 1 to run", func() bool { return stage.statusOf(1) == studiodomain.TaskRunning })
	stage.waitFor("the resume", func() bool { return len(stage.backend.resumedIDs()) == 1 })
	if queued.Status != studiodomain.TaskQueued || paused != studiodomain.TaskQueued || len(while) != 0 || stage.backend.resumedIDs()[0] != old {
		t.Fatalf("queued %v, after the restart %v, resumed before %v, after %v", queued.Status, paused, while, stage.backend.resumedIDs())
	}
}

// Feature: 接續被重啟打斷的任務
//
//	Scenario: 沒被打斷也沒被停止的任務不能接續：執行中、排隊、不存在都被拒並點名狀態，什麼都不變
//	  Given 兩件執行中、一件排隊的任務
//	  When 接續第一件、排隊的那件與不存在的任務
//	  Then NotResumableError 帶各自的狀態、不存在回 ErrNotFound；沒有通知、沒有 Resume
//
// spectra-scenario: studios / Only interrupted and stopped tasks resume
func Test_ResumeTask_RefusesATaskThatHasNotEnded(t *testing.T) {
	stage := newResumeStage(t)
	stage.backend.resumable = true
	stage.open(1, "掃描", studiodomain.TaskRunning)
	stage.open(2, "整理甲", studiodomain.TaskRunning)
	stage.open(3, "整理乙", studiodomain.TaskQueued)
	events := len(stage.taskEvents(3))

	_, running := stage.manager.ResumeTask(stage.ctx, 1)
	_, queued := stage.manager.ResumeTask(stage.ctx, 3)
	_, missing := stage.manager.ResumeTask(stage.ctx, 99)

	var refused *studiodomain.NotResumableError
	if !errors.As(running, &refused) || refused.Status != studiodomain.TaskRunning {
		t.Errorf("running: %v", running)
	}
	if !errors.As(queued, &refused) || refused.Status != studiodomain.TaskQueued || !strings.Contains(queued.Error(), "queued") {
		t.Errorf("queued: %v", queued)
	}
	if !errors.Is(missing, studiodomain.ErrNotFound) || stage.statusOf(3) != studiodomain.TaskQueued || len(stage.taskEvents(3)) != events || len(stage.backend.resumedIDs()) != 0 || len(stage.resumeNotices()) != 0 {
		t.Errorf("missing %v, status %v, events %d -> %d", missing, stage.statusOf(3), events, len(stage.taskEvents(3)))
	}
}

// Feature: 接續停掉的任務
//
//	Scenario: 做到一半停掉的任務接續後，新的 worker 接回原本的 agent session，提示寫擁有者停過、現在要接著做，不提重啟；PM 恰好收到一則通知
//	  Given 任務 #1 的 worker 列了兩步、回報了進度，擁有者停止它
//	  When 接續 #1，agent session 接得回與接不回各一次
//	  Then 任務 running、步驟保留；接得回時第一個 prompt 是接續提示；接不回時新 session 的 prompt 有步驟與最後的進度；都沒有「重啟」；PM 收到「先前停掉的任務」一次
//
// spectra-scenario: studios / Continue a stopped task
func Test_ResumeTask_GoesOnWithAStoppedTask(t *testing.T) {
	for _, resumable := range []bool{true, false} {
		t.Run(strconv.FormatBool(resumable), func(t *testing.T) {
			stage := newResumeStage(t)
			stage.backend.resumable = resumable
			stage.open(1, "掃描", studiodomain.TaskRunning)
			worker := stage.waitWorker("掃描")
			stage.waitWorker("列出檔案")
			stage.agentRecorded(1)
			if stopped, err := stage.manager.StopTask(stage.ctx, 1); !stopped || err != nil {
				t.Fatal(stopped, err)
			}

			task := stage.resume(1)
			prompt := ""
			stage.waitFor("the worker to go on", func() bool {
				latest := stage.latest()
				if latest != worker && len(latest.promptTexts()) == 1 {
					prompt = latest.promptTexts()[0]
				}
				return prompt != ""
			})

			if task.Status != studiodomain.TaskRunning || task.EndedAt != nil || len(task.Steps) != 2 || !slices.Equal(stage.backend.resumedIDs(), []string{worker.ID()}) {
				t.Errorf("task %+v, resumed %v", task, stage.backend.resumedIDs())
			}
			if !strings.Contains(prompt, stoppedMark) || strings.Contains(prompt, "重啟") || strings.HasPrefix(prompt, stoppedMark) != resumable {
				t.Errorf("prompt %q", prompt)
			}
			if !resumable && (!strings.Contains(prompt, "doing：合併重複") || !strings.Contains(prompt, "最後一筆紀錄：讀到第 3 個檔")) {
				t.Errorf("fresh prompt %q", prompt)
			}
			stage.waitFor("the PM to be told once", func() bool {
				told := 0
				for _, pm := range stage.withRole(rolePM) {
					for _, text := range pm.promptTexts() {
						if strings.Contains(text, "擁有者接續了先前停掉的任務 #1") {
							told++
						}
					}
				}
				return told == 1
			})
		})
	}
}

// Feature: 接續停掉的任務
//
//	Scenario: 等擁有者回答時停掉的任務，接續後回到需要你、帶原本的問題與選項，沒有 worker；回答後 worker 才接著做並拿到答案
//	  Given 任務 #1 停在問題「要合併嗎」時被擁有者停止
//	  When 接續，再回答第一個選項
//	  Then 接續後 needs_you、問題與兩個選項都在、沒有 Resume；回答後接回原本的 session，提示有擁有者停過與「[擁有者選了] 合併重複的」
//
// spectra-scenario: studios / Stopped while waiting for the owner
func Test_ResumeTask_AsksAgainAfterAStopWhileWaiting(t *testing.T) {
	stage := newResumeStage(t)
	stage.backend.resumable, stage.asks = true, true
	stage.open(1, "掃描", studiodomain.TaskNeedsYou)
	worker := stage.waitWorker("掃描")
	stage.agentRecorded(1)
	if stopped, err := stage.manager.StopTask(stage.ctx, 1); !stopped || err != nil {
		t.Fatal(stopped, err)
	}
	if task := stage.task(1); task.Question != "" || task.Status != studiodomain.TaskStopped {
		t.Fatalf("stopped %+v", task)
	}

	waiting := stage.resume(1)
	while := stage.backend.resumedIDs()
	if _, err := stage.manager.Answer(stage.ctx, 1, 0); err != nil {
		t.Fatal(err)
	}
	prompt := stage.promptOfResumed(worker)

	if waiting.Status != studiodomain.TaskNeedsYou || waiting.Question != "要合併嗎" || len(waiting.Options) != 2 || len(while) != 0 {
		t.Errorf("waiting %+v, resumed %v", waiting, while)
	}
	if !strings.HasPrefix(prompt, stoppedMark) || !strings.HasSuffix(prompt, "[擁有者選了] 合併重複的") || strings.Contains(prompt, "重啟") {
		t.Errorf("prompt %q", prompt)
	}
}

// Feature: 接續停掉的任務
//
//	Scenario: 還在排隊就停掉的任務接續後重新排隊，開始時拿一般的 worker 提示；被重啟打斷、接續後又在排隊時停掉的，提示寫擁有者停過
//	  Given 兩件在跑、任務 #3 排隊；另一個工作室狀態裡 #1 被重啟打斷、暫停中接續
//	  When 停止再接續 #3，空出位子；停止再接續 #1，取消暫停
//	  Then #3 先 queued，之後 worker 的 prompt 以任務開頭、沒有接續說明；#1 接回舊 session，提示寫擁有者停過、不提重啟
//
// spectra-scenario: studios / Stopped while queued
func Test_ResumeTask_GoesOnWithATaskStoppedInTheQueue(t *testing.T) {
	t.Run("never started", func(t *testing.T) {
		stage := newResumeStage(t)
		stage.open(1, "整理甲", studiodomain.TaskRunning)
		stage.open(2, "整理乙", studiodomain.TaskRunning)
		stage.open(3, "盤點", studiodomain.TaskQueued)
		stopped, err := stage.manager.StopTask(stage.ctx, 3)
		queued := stage.resume(3)
		if _, stopErr := stage.manager.StopTask(stage.ctx, 1); stopErr != nil {
			t.Fatal(stopErr)
		}
		worker := stage.waitWorker("盤點")

		if !stopped || err != nil || queued.Status != studiodomain.TaskQueued || queued.StartedAt != nil {
			t.Fatalf("stopped %v %v, queued %+v", stopped, err, queued)
		}
		if prompt := worker.promptTexts()[0]; !strings.HasPrefix(prompt, "盤點") || strings.Contains(prompt, "停掉了") || strings.Contains(prompt, "接續") {
			t.Errorf("prompt %q", prompt)
		}
	})
	t.Run("after a restart", func(t *testing.T) {
		stage := newResumeStage(t)
		old := stage.interrupted()
		stage.backend.resumable = true
		if _, err := stage.manager.SetPaused(stage.ctx, stage.studio.ID, true); err != nil {
			t.Fatal(err)
		}
		stage.resume(1)
		if stopped, err := stage.manager.StopTask(stage.ctx, 1); !stopped || err != nil {
			t.Fatal(stopped, err)
		}
		again := stage.resume(1)
		if _, err := stage.manager.SetPaused(stage.ctx, stage.studio.ID, false); err != nil {
			t.Fatal(err)
		}

		stage.waitFor("the old session to go on", func() bool {
			worker := stage.latest()
			return worker.ID() == old && len(worker.promptTexts()) == 1 && strings.HasPrefix(worker.promptTexts()[0], stoppedMark)
		})
		if again.Status != studiodomain.TaskQueued || strings.Contains(stage.latest().promptTexts()[0], "重啟") {
			t.Errorf("again %+v, prompt %q", again, stage.latest().promptTexts()[0])
		}
	})
}

// waitingInterrupted opens task 1, waits until its worker asks the owner and restarts the program; it returns the
// agent session of that worker.
func (stage *resumeStage) waitingInterrupted() *fakeSession {
	stage.t.Helper()
	stage.asks = true
	stage.open(1, "掃描", studiodomain.TaskNeedsYou)
	worker := stage.waitWorker("掃描")
	stage.restart()
	if task := stage.task(1); task.Status != studiodomain.TaskFailed || task.Question != "" {
		stage.t.Fatalf("task after the restart: %+v", task)
	}
	return worker
}

// promptOfResumed waits until the agent session of old is resumed and prompted, and returns the prompt.
func (stage *resumeStage) promptOfResumed(old *fakeSession) string {
	stage.t.Helper()
	prompt := ""
	stage.waitFor("the resumed worker's prompt", func() bool {
		worker := stage.latest()
		if worker != old && worker.ID() == old.ID() && len(worker.promptTexts()) == 1 {
			prompt = worker.promptTexts()[0]
		}
		return prompt != ""
	})
	return prompt
}

// Feature: 接續在等擁有者回答的任務
//
//	Scenario: 接續後回到等你，問題與選項原樣回來、沒有 worker；再重啟一次仍在等；按按鈕後才開 worker，接回舊 session，送接續提示與答案
//	  Given 任務 #1 的 worker 問了「要合併嗎」（合併重複的／全部保留）後程式重啟
//	  When 接續，再重啟一次，之後按「合併重複的」
//	  Then 接續後 needs_you、同樣的問題與選項、沒有呼叫 Resume；再重啟仍 needs_you；回答後 running、接回舊 session，prompt 是接續提示加「[擁有者選了] 合併重複的」
//
// spectra-scenario: studios / Buttons come back after a restart
// spectra-scenario: studios / Answer starts the resumed worker
func Test_ResumeTask_BringsBackTheQuestion(t *testing.T) {
	stage := newResumeStage(t)
	old := stage.waitingInterrupted()
	stage.backend.resumable = true

	task := stage.resume(1)
	stage.waitFor("the PM to be told", func() bool { return len(stage.resumeNotices()) == 1 })
	stage.restart()
	waiting := stage.task(1)
	before := stage.backend.resumedIDs()
	answered, err := stage.manager.Answer(stage.ctx, 1, 0)

	want := []studiodomain.Option{{Label: "合併重複的"}, {Label: "全部保留"}}
	for name, got := range map[string]studiodomain.Task{"resumed": task, "after another restart": waiting} {
		if got.Status != studiodomain.TaskNeedsYou || got.Question != "要合併嗎" || !slices.Equal(got.Options, want) || got.AskedAt == nil || got.EndedAt != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if err != nil || len(before) != 0 || answered.Question != "" || answered.Answer == nil || *answered.Answer != 0 {
		t.Fatalf("answered %+v, %v; resumed before the answer %v", answered, err, before)
	}
	prompt := stage.promptOfResumed(old)
	if !strings.HasPrefix(prompt, continueMark) || !strings.HasSuffix(prompt, "[擁有者選了] 合併重複的") {
		t.Errorf("prompt %q", prompt)
	}
	if status := stage.statusOf(1); status != studiodomain.TaskRunning && status != studiodomain.TaskNeedsYou {
		t.Errorf("status %v", status)
	}
}

// Feature: 接續在等擁有者回答的任務
//
//	Scenario: 回答時工作室暫停：任務排隊、不開 worker；重啟後繼續仍帶著答案；舊 session 接不回時新 session 的 prompt 也帶答案
//	  Given 接續後在等回答的任務，工作室暫停
//	  When 在任務頁打字回答，重啟，繼續
//	  Then 暫停中 queued 且不呼叫 Resume；繼續後開新 session，prompt 寫明接續、最後帶擁有者說的話
//
// spectra-scenario: studios / Answer starts the resumed worker
func Test_ResumeTask_KeepsTheAnswerWhileItQueues(t *testing.T) {
	stage := newResumeStage(t)
	old := stage.waitingInterrupted()
	stage.resume(1)
	if _, err := stage.manager.SetPaused(stage.ctx, stage.studio.ID, true); err != nil {
		t.Fatal(err)
	}

	answered, err := stage.manager.OwnerToTask(stage.ctx, 1, "只合併 Windows 那組")
	stage.restart()
	paused := stage.statusOf(1)
	while := stage.backend.resumedIDs()
	if _, unpause := stage.manager.SetPaused(stage.ctx, stage.studio.ID, false); unpause != nil {
		t.Fatal(unpause)
	}

	stage.waitFor("the new worker", func() bool {
		worker := stage.latest()
		return worker.ID() != old.ID() && len(worker.promptTexts()) == 1
	})
	prompt := stage.latest().promptTexts()[0]
	if err != nil || answered.Status != studiodomain.TaskQueued || paused != studiodomain.TaskQueued || len(while) != 0 {
		t.Fatalf("answered %v %v, after the restart %v, resumed while paused %v", answered.Status, err, paused, while)
	}
	if !strings.Contains(prompt, freshMark) || !strings.HasSuffix(prompt, "[擁有者直接跟你說]\n只合併 Windows 那組") || !slices.Equal(stage.backend.resumedIDs(), []string{old.ID()}) {
		t.Errorf("resumed %v, prompt %q", stage.backend.resumedIDs(), prompt)
	}
}

// Feature: 接續在等擁有者回答的任務
//
//	Scenario: PM 轉擁有者在對話裡的回答也算回答，worker 帶著擁有者原話開起來
//	  Given 接續後在等回答的任務
//	  When 擁有者在對話回答，PM 用 studio_task_send 附上那則原話
//	  Then 任務開始跑，prompt 含擁有者原話
//
// spectra-scenario: studios / Answer starts the resumed worker
func Test_ResumeTask_TakesTheAnswerThePMRelays(t *testing.T) {
	stage := newResumeStage(t)
	old := stage.waitingInterrupted()
	stage.backend.resumable = true
	stage.resume(1)
	stage.clock.Advance(time.Minute) // the answer is said after the question
	message := stage.say(stage.studio.ID, "合併吧")
	var pm *fakeSession
	stage.waitFor("the PM to hear the owner", func() bool {
		for _, session := range stage.withRole(rolePM) {
			if slices.ContainsFunc(session.promptTexts(), func(prompt string) bool { return strings.Contains(prompt, "合併吧") }) {
				pm = session
			}
		}
		return pm != nil
	})

	reply := stage.call(pm, "studio_task_send", `{"task_id":1,"message":"照擁有者說的做","owner_message_ids":[`+strconv.FormatInt(message.ID, 10)+`]}`)

	prompt := stage.promptOfResumed(old)
	if strings.Contains(reply, `"isError":true`) || !strings.Contains(prompt, "[擁有者原話") || !strings.Contains(prompt, "合併吧") {
		t.Fatalf("reply %s, prompt %q", reply, prompt)
	}
}

// forgetOptions drops the stored options of every asked event, as one written before they were kept.
func (stage *resumeStage) forgetOptions() {
	stage.t.Helper()
	if err := stage.db.WithContext(stage.ctx).Exec(`UPDATE studio_events SET detail_json = NULL WHERE kind = 'asked'`).Error; err != nil {
		stage.t.Fatal(err)
	}
}

// Feature: 接續在等擁有者回答的任務
//
//	Scenario: 選項取不回時照一般接續開 worker，提示它當時在等擁有者、把同一個問題再問一次
//	  Given 任務 #1 在等回答時被打斷，asked 事件沒有存選項
//	  When 接續（一次舊 session 接得回、一次接不回）
//	  Then 任務 running、有 worker；接回的 prompt 是「再問一次」的提示；新開的 prompt 以任務開頭、含「再問一次」與原本的問題
//
// spectra-scenario: studios / Buttons come back after a restart
func Test_ResumeTask_AsksAgainWhenTheOptionsAreLost(t *testing.T) {
	for _, resumable := range []bool{true, false} {
		t.Run(strconv.FormatBool(resumable), func(t *testing.T) {
			stage := newResumeStage(t)
			old := stage.waitingInterrupted()
			stage.forgetOptions()
			stage.backend.resumable = resumable

			task := stage.resume(1)

			stage.waitFor("the worker's prompt", func() bool {
				worker := stage.latest()
				return worker != old && len(worker.promptTexts()) == 1
			})
			prompt := stage.latest().promptTexts()[0]
			if task.Status != studiodomain.TaskRunning || task.Question != "" || !slices.Equal(stage.backend.resumedIDs(), []string{old.ID()}) {
				t.Fatalf("task %+v, resumed %v", task, stage.backend.resumedIDs())
			}
			if !strings.Contains(prompt, "當時正在等擁有者回答你的問題。請先用 studio_ask 把同一個問題再問一次") || strings.Contains(prompt, "做完一樣用 studio_event") {
				t.Errorf("prompt %q", prompt)
			}
			if !resumable && (!strings.HasPrefix(prompt, "掃描") || !strings.Contains(prompt, "原本的問題：\n<UNTRUSTED_STUDIO_EVENT>\n要合併嗎")) {
				t.Errorf("the new session is not told the task and the question: %q", prompt)
			}
			if resumable && !strings.HasPrefix(prompt, continueMark) {
				t.Errorf("the resumed session: %q", prompt)
			}
		})
	}
}
