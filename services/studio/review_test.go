package studio_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"telebrain/database/repository"
	studiodomain "telebrain/domain/studio"
)

// entered reports whether ch is closed.
func entered(ch chan struct{}) func() bool {
	return func() bool {
		select {
		case <-ch:
			return true
		default:
			return false
		}
	}
}

// openTask is a PM script that opens one task named "任務一" when the owner says "開一件".
func (h *harness) openTask() turnScript {
	return once("開一件", func(session *fakeSession) { h.call(session, "studio_task_new", `{"task":"任務一"}`) })
}

// Feature: 啟動中的 worker
//
//	Scenario: worker 的 agent 還在開的時候，停止、刪除或逾時都找得到它；agent 開好後立刻關掉，一個 prompt 都沒收到，token 也不能用
//	  Given 任務一的 worker 在 Open 時卡住
//	  When 擁有者停止任務、刪除任務，或 worker 逾時，然後 Open 回來
//	  Then 停止與逾時回報有停到；開好的 agent 已關閉且沒有 prompt；任務是 stopped、被刪掉或 failed；worker 那列沒有「沒能開起來」
//
// spectra-scenario: studios / Stop a task while its worker opens
func Test_Tasks_StopWhileTheWorkerOpens(t *testing.T) {
	for _, how := range []string{"stop", "delete", "timeout"} {
		t.Run(how, func(t *testing.T) {
			h := newHarness(t)
			opening, release := h.backend.blockOpen(2)
			h.useScripts(h.openTask(), holdTurn, nil)
			created := h.newStudio("整理")
			h.say(created.ID, "開一件")
			h.waitFor("the worker to start opening", entered(opening))

			switch how {
			case "stop":
				if stopped, err := h.manager.StopTask(h.ctx, 1); !stopped || err != nil {
					t.Fatal(stopped, err)
				}
			case "delete":
				if err := h.manager.DeleteTask(h.ctx, 1); err != nil {
					t.Fatal(err)
				}
			case "timeout":
				h.clock.Advance(studiodomain.WorkerTimeout + time.Minute)
				h.manager.CheckTimeouts(h.ctx)
			}
			close(release)
			h.waitFor("the opened agent to close", func() bool { s := h.backend.session(2); return s != nil && s.closed.Load() })

			worker := h.backend.session(2)
			if prompts := worker.promptTexts(); len(prompts) != 0 {
				t.Fatalf("the stopped worker got prompts %q", prompts)
			}
			if answer := h.call(worker, "studio_steps", `{"steps":[{"text":"讀清單","mark":"doing"}]}`); strings.Contains(answer, "步驟") && !strings.Contains(answer, "錯誤") {
				t.Errorf("the token still works: %s", answer)
			}
			want := map[string]studiodomain.TaskStatus{"stop": studiodomain.TaskStopped, "delete": "", "timeout": studiodomain.TaskFailed}[how]
			if got := h.statusOf(1); got != want {
				t.Errorf("task status %q, want %q", got, want)
			}
			if how != "delete" {
				for _, row := range h.sessionsOf(created.ID) {
					if row.Role != studiodomain.RoleWorker {
						continue
					}
					if row.Running() {
						t.Errorf("worker row still runs: %+v", row)
					}
					for _, event := range h.events(row.ID) {
						if strings.Contains(event.Summary, "沒能開起來") {
							t.Errorf("worker row has %q", event.Summary)
						}
					}
				}
			}
		})
	}
}

// Feature: 子 worker 與停止
//
//	Scenario: worker 開子 worker 時子 worker 的 Open 卡住，這時擁有者停止任務；子 worker 開好後立刻關掉、沒有 prompt，worker 收到開不了的回覆
//	  Given 任務一的 worker 呼叫 studio_spawn，子 worker 在 Open 時卡住
//	  When 擁有者停止任務，然後 Open 回來
//	  Then 子 worker 的 agent 已關閉且沒有 prompt；任務是 stopped
//
// spectra-scenario: studios / Parent ends first
func Test_Tasks_SubWorkerOpeningWhenItsParentStops(t *testing.T) {
	h := newHarness(t)
	opening, release := h.backend.blockOpen(3)
	got := &answers{}
	h.useScripts(h.openTask(), func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "任務一") {
			got.add(h.call(session, "studio_spawn", `{"task":"子任務"}`))
		}
		return session.hold(ctx, nil)
	}, holdTurn)
	created := h.newStudio("整理")
	h.say(created.ID, "開一件")
	h.waitFor("the sub-worker to start opening", entered(opening))

	stopped, err := h.manager.StopTask(h.ctx, 1)
	close(release)
	h.waitFor("the sub-worker's agent to close", func() bool { s := h.backend.session(3); return s != nil && s.closed.Load() })
	h.waitFor("the spawn answer", func() bool { return len(got.all()) == 1 })

	if !stopped || err != nil || h.statusOf(1) != studiodomain.TaskStopped {
		t.Fatalf("stopped %v %v, status %s", stopped, err, h.statusOf(1))
	}
	if prompts := h.backend.session(3).promptTexts(); len(prompts) != 0 {
		t.Errorf("the sub-worker got prompts %q", prompts)
	}
	if !strings.Contains(got.all()[0], "錯誤") {
		t.Errorf("spawn answer %s", got.all()[0])
	}
	for _, row := range h.sessionsOf(created.ID) {
		if row.Role != studiodomain.RolePM && row.Running() {
			t.Errorf("a worker or sub-worker still runs: %+v", row)
		}
	}
}

// countingRepo counts the PM sessions the database refused to open because another PM still runs, and fails answers
// while failAnswer is set.
type countingRepo struct {
	studiodomain.Repository
	pmRunning  atomic.Int64
	failAnswer atomic.Bool
}

func (repo *countingRepo) OpenSession(ctx context.Context, draft studiodomain.NewSession, now time.Time) (studiodomain.Session, error) {
	row, err := repo.Repository.OpenSession(ctx, draft, now)
	if errors.Is(err, studiodomain.ErrPMRunning) {
		repo.pmRunning.Add(1)
	}
	return row, err
}

func (repo *countingRepo) Answer(ctx context.Context, taskID int64, choice *int, summary string, now time.Time) (studiodomain.Task, error) {
	if repo.failAnswer.Load() {
		return studiodomain.Task{}, errors.New("database is locked")
	}
	return repo.Repository.Answer(ctx, taskID, choice, summary, now)
}

func withCountingRepo(counting **countingRepo) func(*harnessOptions) {
	return func(options *harnessOptions) {
		options.repo = func(repo *repository.StudioRepository) studiodomain.Repository {
			*counting = &countingRepo{Repository: repo}
			return *counting
		}
	}
}

// Feature: 重開 PM
//
//	Scenario: PM 回合中被重開，舊 PM 還在結束時新 PM 先被資料庫拒絕、稍後重試成功；進行中的那則訊息交給新的 PM，之後的訊息也到新的 PM
//	  Given 第一個 PM 收到「第一句」後一直不結束回合，它的 Cancel 卡住
//	  When 擁有者重開 PM；等新 PM 至少被拒一次後放開 Cancel；再說「第二句」
//	  Then 第一個 PM 已關閉；第二個 PM 收到「第一句」與「第二句」
//
// spectra-scenario: studios / Restart the PM
func Test_PM_RestartMidTurnKeepsTheMessage(t *testing.T) {
	var counting *countingRepo
	h := newHarness(t, withCountingRepo(&counting))
	h.useScripts(func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.Contains(prompt, "第一句") && len(h.withRole(rolePM)) > 0 && h.withRole(rolePM)[0] == session {
			return session.hold(ctx, nil)
		}
		return nil
	}, nil, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "第一句")
	first := h.waitRole(rolePM, 1)
	h.waitPrompt(first, "第一句")
	release := make(chan struct{})
	first.holdCancel = release

	restarted := make(chan bool, 1)
	go func() {
		stopped, err := h.manager.RestartPM(h.ctx, created.ID)
		restarted <- stopped && err == nil
	}()
	h.waitFor("the new PM to be refused while the old one ends", func() bool { return counting.pmRunning.Load() >= 1 })
	close(release)
	second := h.waitRole(rolePM, 2)
	h.waitPrompt(second, "第一句")
	h.say(created.ID, "第二句")
	h.waitPrompt(second, "第二句")

	if !<-restarted || !first.closed.Load() || promptsWith(first, "第二句") != 0 {
		t.Errorf("first PM closed %v, prompts %q", first.closed.Load(), first.promptTexts())
	}
}

// Feature: 回答與送給 worker
//
//	Scenario: 回答寫不進資料庫時 worker 什麼都沒收到，任務仍等擁有者；再回答一次成功後 worker 收到選項
//	  Given 任務一的 worker 問了擁有者，資料庫暫時寫不進回答
//	  When 擁有者回答，資料庫恢復後再回答
//	  Then 第一次回答失敗、worker 沒有收到選項、任務仍是 needs_you；第二次成功、worker 收到「[擁有者選了] 要」
//
// spectra-scenario: studios / Owner answers by a button
func Test_Tasks_AnswerThatIsNotStoredSendsNothing(t *testing.T) {
	var counting *countingRepo
	h := newHarness(t, withCountingRepo(&counting))
	h.useScripts(h.openTask(), func(session *fakeSession, _ context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "任務一") {
			h.call(session, "studio_ask", `{"question":"要不要合併","options":[{"label":"要"},{"label":"不要"}]}`)
		}
		return nil
	}, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開一件")
	worker := h.waitWorker("任務一")
	h.waitFor("the question", func() bool { return h.statusOf(1) == studiodomain.TaskNeedsYou })

	counting.failAnswer.Store(true)
	_, failed := h.manager.Answer(h.ctx, 1, 0)
	prompts, status := len(worker.promptTexts()), h.statusOf(1)
	counting.failAnswer.Store(false)
	if _, err := h.manager.Answer(h.ctx, 1, 0); err != nil {
		t.Fatal(err)
	}
	h.waitPrompt(worker, "[擁有者選了] 要")

	if failed == nil || prompts != 1 || status != studiodomain.TaskNeedsYou || promptsWith(worker, "[擁有者選了] 要") != 1 {
		t.Errorf("failed answer %v, prompts then %d, status then %s, prompts now %q", failed, prompts, status, worker.promptTexts())
	}
	if created.ID == 0 {
		t.Fatal("no studio")
	}
}

// Feature: PM 開不起來
//
//	Scenario: PM 開不起來時佇列留著，只寫一行系統訊息；擁有者再說話會馬上再試，tick 要等 5 分鐘才再試；Provider 恢復後 PM 依序收到 worker 的完成通知與擁有者的話
//	  Given 任務一的 worker 在跑，PM 已重開而沒有 PM 在跑，AI Provider 開不了新的 session
//	  When worker 交 done 並結束；擁有者說一句；Provider 恢復；tick；5 分鐘後再 tick
//	  Then 對話只有一行「PM 開不起來」；第一次 tick 沒開 PM；5 分鐘後的 tick 開了 PM，它依序收到 done 通知與擁有者那句
//
// spectra-scenario: studios / Task that ends without a report
func Test_PM_OpenFailureKeepsTheQueue(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	h.useScripts(h.openTask(), func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "任務一") {
			if err := session.hold(ctx, release); err != nil {
				return err
			}
			h.call(session, "studio_event", `{"kind":"done","summary":"做完了"}`)
		}
		return nil
	}, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開一件")
	h.waitWorker("任務一")
	if restarted, err := h.manager.RestartPM(h.ctx, created.ID); !restarted || err != nil {
		t.Fatal(restarted, err)
	}
	h.backend.setOpenErr(errors.New("provider down"))
	systemLines := func() int {
		count := 0
		for _, message := range h.messages(created.ID) {
			if message.Role == studiodomain.MessageSystem && strings.Contains(message.Body, "PM 開不起來") {
				count++
			}
		}
		return count
	}

	close(release)
	h.waitFor("the system line", func() bool { return systemLines() == 1 })
	opens := h.backend.opens.Load()
	h.say(created.ID, "還在嗎")
	h.waitFor("the owner's message to try again", func() bool { return h.backend.opens.Load() > opens })
	h.backend.setOpenErr(nil)
	h.manager.CheckRenewals()
	early := len(h.withRole(rolePM))
	h.waitFor("a tick after the wait to open the PM", func() bool {
		h.clock.Advance(6 * time.Minute)
		h.manager.CheckRenewals()
		return len(h.withRole(rolePM)) >= 2
	})

	pm := h.waitRole(rolePM, 2)
	h.waitPrompt(pm, "還在嗎")
	prompts := pm.promptTexts()
	if early != 1 || systemLines() != 1 || len(prompts) < 2 || !strings.Contains(prompts[0], "worker 已結束") || !strings.Contains(prompts[1], "還在嗎") {
		t.Errorf("PMs before the wait %d, system lines %d, prompts %q", early, systemLines(), prompts)
	}
}

// Feature: 暫停工作室
//
//	Scenario: 暫停中擁有者的話與 worker 的事件存進資料庫；telebrain 重啟後再繼續，PM 依序收到它們
//	  Given 任務一的 worker 在跑，擁有者暫停工作室
//	  When 擁有者說一句、worker 回報 blocked，然後 telebrain 重啟，擁有者按繼續
//	  Then 重啟後繼續前沒開新的 session；繼續後新的 PM 依序收到擁有者那句與 worker 的 blocked
//
// spectra-scenario: studios / Pausing a studio keeps what waits
// spectra-scenario: studios / Resuming a studio continues in order
func Test_Studio_PausedQueueSurvivesARestart(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	h.useScripts(h.openTask(), func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "任務一") {
			if err := session.hold(ctx, release); err != nil {
				return err
			}
			h.call(session, "studio_event", `{"kind":"blocked","summary":"缺權限"}`)
			return session.hold(ctx, nil)
		}
		return nil
	}, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開一件")
	h.waitWorker("任務一")
	if _, err := h.manager.SetPaused(h.ctx, created.ID, true); err != nil {
		t.Fatal(err)
	}
	h.say(created.ID, "暫停時說的")
	close(release)
	h.waitFor("the blocked event", func() bool {
		for _, event := range h.taskEvents(1) {
			if event.Summary == "缺權限" {
				return true
			}
		}
		return false
	})

	h.restart()
	opened := h.backend.count()
	if _, err := h.manager.SetPaused(h.ctx, created.ID, false); err != nil {
		t.Fatal(err)
	}
	h.waitFor("a new PM", func() bool { return len(h.withRole(rolePM)) == 2 })
	pm := h.withRole(rolePM)[1]
	h.waitPrompt(pm, "缺權限")

	prompts := strings.Join(pm.promptTexts(), "\n")
	if h.backend.count() <= opened || !strings.Contains(prompts, "暫停時說的") || strings.Index(prompts, "暫停時說的") > strings.Index(prompts, "缺權限") {
		t.Errorf("opened before resuming %d, prompts %q", opened, pm.promptTexts())
	}
}

// Feature: 問擁有者與 done
//
//	Scenario: worker 問了擁有者還沒得到答案時不能交 done；交了 done 之後不能再問；回答後 worker 收到選項並能交 done
//	  Given 任務一的 worker 先問再交 done，任務二的 worker 先交 done 再問
//	  When 兩個 worker 的第一個回合結束，擁有者回答任務一的問題
//	  Then 任務一的 done 被拒、仍是 needs_you、worker 沒關；任務二的問題被拒；回答後任務一的 worker 收到選項，交 done 後等 PM 回報
//
// spectra-scenario: studios / Owner answers by a button
func Test_Tasks_DoneWaitsForTheOwnersAnswer(t *testing.T) {
	h := newHarness(t)
	got := map[string]*answers{"任務一": {}, "任務二": {}}
	h.useScripts(once("開兩件", func(session *fakeSession) {
		h.call(session, "studio_task_new", `{"task":"任務一"}`)
		h.call(session, "studio_task_new", `{"task":"任務二"}`)
	}), func(session *fakeSession, _ context.Context, prompt string) error {
		switch {
		case strings.HasPrefix(prompt, "任務一"):
			got["任務一"].add(h.call(session, "studio_ask", `{"question":"要不要合併","options":[{"label":"要"},{"label":"不要"}]}`))
			got["任務一"].add(h.call(session, "studio_event", `{"kind":"done","summary":"做完了"}`))
		case strings.HasPrefix(prompt, "任務二"):
			got["任務二"].add(h.call(session, "studio_event", `{"kind":"done","summary":"做完了"}`))
			got["任務二"].add(h.call(session, "studio_ask", `{"question":"要不要合併","options":[{"label":"要"},{"label":"不要"}]}`))
		case strings.HasPrefix(prompt, "[擁有者選了]"):
			got["任務一"].add(h.call(session, "studio_event", `{"kind":"done","summary":"照選的做完了"}`))
		}
		return nil
	}, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開兩件")
	first := h.waitWorker("任務一")
	h.waitFor("both first turns", func() bool { return len(got["任務一"].all()) == 2 && len(got["任務二"].all()) == 2 })

	if !strings.Contains(got["任務一"].all()[1], "還在等擁有者回答") || h.statusOf(1) != studiodomain.TaskNeedsYou || first.closed.Load() {
		t.Fatalf("task 1 answers %q, status %s, closed %v", got["任務一"].all(), h.statusOf(1), first.closed.Load())
	}
	if !strings.Contains(got["任務二"].all()[1], "已經交了 done") || h.task(2).Question != "" {
		t.Fatalf("task 2 answers %q, question %q", got["任務二"].all(), h.task(2).Question)
	}

	if _, err := h.manager.Answer(h.ctx, 1, 1); err != nil {
		t.Fatal(err)
	}
	h.waitPrompt(first, "[擁有者選了] 不要")
	h.waitFor("task 1's worker to end", func() bool { return first.closed.Load() })
	if done := got["任務一"].all(); len(done) != 3 || strings.Contains(done[2], "錯誤") {
		t.Errorf("task 1 answers %q", done)
	}
}

// Feature: 暫停工作室
//
//	Scenario: 暫停時擁有者的訊息存著但不叫醒 PM，停掉一件任務也不開排隊的任務；繼續後 PM 依序收到訊息、排隊的任務開始
//	  Given 工作室已有兩件在跑、一件排隊的任務，擁有者暫停工作室
//	  When 擁有者說兩句、停止任務一，再按繼續
//	  Then 暫停時兩句都已存、PM 沒收到、任務三仍排隊；繼續後 PM 依序收到兩句、任務三開始
//
// spectra-scenario: studios / Pausing a studio keeps what waits
// spectra-scenario: studios / Resuming a studio continues in order
// spectra-scenario: studios / Paused studio starts no task
func Test_Studio_PauseKeepsWhatWaits(t *testing.T) {
	h := newHarness(t)
	h.useScripts(once("開三件", func(session *fakeSession) {
		for _, name := range []string{"任務一", "任務二", "任務三"} {
			h.call(session, "studio_task_new", `{"task":"`+name+`"}`)
		}
	}), holdTurn, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開三件")
	pm := h.waitRole(rolePM, 1)
	h.waitFor("two running and one queued", func() bool {
		return h.statusOf(1) == studiodomain.TaskRunning && h.statusOf(2) == studiodomain.TaskRunning && h.statusOf(3) == studiodomain.TaskQueued
	})
	h.waitFor("the PM to be idle", func() bool {
		for _, row := range h.sessionsOf(created.ID) {
			if row.Role == studiodomain.RolePM {
				return row.Status == studiodomain.SessionIdle
			}
		}
		return false
	})
	before := len(pm.promptTexts())

	paused, err := h.manager.SetPaused(h.ctx, created.ID, true)
	if err != nil || paused.Status != studiodomain.StatusPaused {
		t.Fatal(paused, err)
	}
	h.say(created.ID, "暫停時第一句")
	h.say(created.ID, "暫停時第二句")
	if stopped, err := h.manager.StopTask(h.ctx, 1); !stopped || err != nil {
		t.Fatal(stopped, err)
	}
	h.manager.CheckRenewals()
	whilePaused, queued := len(pm.promptTexts()), h.statusOf(3)

	resumed, err := h.manager.SetPaused(h.ctx, created.ID, false)
	if err != nil || resumed.Status != studiodomain.StatusActive {
		t.Fatal(resumed, err)
	}
	h.waitWorker("任務三")
	h.waitPrompt(pm, "暫停時第二句")

	if whilePaused != before || queued != studiodomain.TaskQueued {
		t.Fatalf("while paused the PM got %d prompts (had %d), task 3 %s", whilePaused, before, queued)
	}
	prompts := pm.promptTexts()[before:]
	first, second := -1, -1
	for index, prompt := range prompts {
		if strings.Contains(prompt, "暫停時第一句") {
			first = index
		}
		if strings.Contains(prompt, "暫停時第二句") {
			second = index
		}
	}
	if first < 0 || second < first {
		t.Errorf("prompts after resuming %q", prompts)
	}
}

// Feature: 暫停工作室
//
//	Scenario: 重啟後暫停的工作室仍是暫停：擁有者的訊息不叫醒 PM，繼續後才開 PM
//	  Given 一個暫停的工作室，管理器還沒啟動
//	  When 管理器啟動，擁有者說一句，再按繼續
//	  Then 繼續前沒有開任何 session；繼續後 PM 收到那句
//
// spectra-scenario: studios / Pausing a studio keeps what waits
func Test_Studio_PausedStaysPausedAfterARestart(t *testing.T) {
	h := newHarness(t, func(options *harnessOptions) { options.unstarted = true })
	created := h.newStudio("整理")
	if _, err := h.repo.SetStudioStatus(h.ctx, created.ID, studiodomain.StatusPaused, h.clock.Now()); err != nil {
		t.Fatal(err)
	}
	h.stop = h.manager.Start(h.ctx)

	h.say(created.ID, "重啟後第一句")
	opened := h.backend.count()
	if _, err := h.manager.SetPaused(h.ctx, created.ID, false); err != nil {
		t.Fatal(err)
	}
	pm := h.waitRole(rolePM, 1)
	h.waitPrompt(pm, "重啟後第一句")

	if opened != 0 {
		t.Errorf("%d sessions opened while paused", opened)
	}
}
