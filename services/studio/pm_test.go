package studio_test

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/domain/agent"
	studiodomain "telebrain/domain/studio"
)

// Feature: 工作室 PM
//
//	Scenario: 擁有者第一句話開 PM：在工作室資料夾、用工作室的 PM 模型與強度；開場 prompt 帶工作室名稱、筆記與第一句話；寫 started；回合記為 studio_window 並帶工作室；第二句話原文送給同一個 PM
//	  Given 工作室「整理」（PM 模型 opus、強度 high），沒有 PM
//	  When 擁有者傳「你好」，再傳「再一句」
//	  Then 只開一個 session；第一個 prompt 含開場與「你好」，第二個 prompt 是「[擁有者訊息 #2]」加「再一句」；兩句都存成擁有者訊息；PM 有 started 事件「PM 開始」
//
// spectra-scenario: studios / First message opens the PM
func Test_PM_FirstMessageOpensThePM(t *testing.T) {
	h := newHarness(t)
	created := h.newStudio("整理")

	h.say(created.ID, "你好")
	pm := h.waitRole(rolePM, 1)
	h.say(created.ID, "再一句")
	h.waitFor("the second prompt", func() bool { return len(pm.promptTexts()) == 2 })

	prompts := pm.promptTexts()
	notes := filepath.Join(h.dataDir, "studios", "1", "pm-notes.md")
	if !strings.Contains(prompts[0], "你是工作室「整理」的 PM") || !strings.Contains(prompts[0], notes) || !strings.HasSuffix(prompts[0], "你好") || prompts[1] != "[擁有者訊息 #2]\n再一句" {
		t.Fatalf("prompts %q", prompts)
	}
	if h.backend.count() != 1 || *pm.options.Model != "opus" || *pm.options.Effort != "high" || pm.options.Cwd != filepath.Join(h.dataDir, "studios", "1") {
		t.Errorf("sessions %d, model %v, effort %v, cwd %q", h.backend.count(), *pm.options.Model, *pm.options.Effort, pm.options.Cwd)
	}
	pm.mutex.Lock()
	kind, ref := pm.kinds[0], pm.studios[0]
	pm.mutex.Unlock()
	if kind != agent.RunStudioWindow || ref.ID != created.ID || ref.Name != "整理" {
		t.Errorf("PM turn %q, studio %+v", kind, ref)
	}
	messages := h.messages(created.ID)
	if len(messages) != 2 || messages[0].Role != studiodomain.MessageOwner || messages[0].Body != "你好" || messages[1].Body != "再一句" {
		t.Errorf("messages %+v", messages)
	}
	rows := h.sessionsOf(created.ID)
	if len(rows) != 1 || rows[0].Role != studiodomain.RolePM || h.events(rows[0].ID)[0].Summary != "PM 開始" {
		t.Errorf("sessions %+v", rows)
	}
}

// Feature: 工作室 PM
//
//	Scenario: PM 回合進行中擁有者再傳的話排隊，等這個回合結束才送，照順序
//	  Given PM 的第一個回合還沒結束
//	  When 擁有者再傳「第二句」與「第三句」
//	  Then 兩句都已存成訊息，但 PM 還只收到一個 prompt；回合結束後依序收到「第二句」、「第三句」
//
// spectra-scenario: studios / Message waits for the PM's turn
func Test_PM_MessageWaitsForThePMsTurn(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	h.useScripts(func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.Contains(prompt, "第一句") {
			return session.hold(ctx, release)
		}
		return nil
	}, nil, nil)
	created := h.newStudio("整理")

	h.say(created.ID, "第一句")
	pm := h.waitRole(rolePM, 1)
	h.say(created.ID, "第二句")
	h.say(created.ID, "第三句")
	waiting := len(pm.promptTexts())
	stored := len(h.messages(created.ID))
	close(release)
	h.waitFor("the queued messages", func() bool { return len(pm.promptTexts()) == 3 })

	if waiting != 1 || stored != 3 || !slices.Equal(pm.promptTexts()[1:], []string{"[擁有者訊息 #2]\n第二句", "[擁有者訊息 #3]\n第三句"}) {
		t.Fatalf("prompts while busy %d, stored %d, prompts %q", waiting, stored, pm.promptTexts())
	}
}

// Feature: 工作室 PM
//
//	Scenario: PM 只有用 studio_say 說的話會顯示給擁有者，回合裡其他文字不存
//	  Given PM 在「請回覆」的回合呼叫 studio_say「收到」，在「不用回」的回合什麼都不說
//	  When 擁有者傳這兩句
//	  Then PM 對話是擁有者兩句與 PM 一句「收到」，studio_say 回「已顯示給擁有者」
//
// spectra-scenario: studios / PM text outside studio_say is hidden
// spectra-scenario: studios / Owner and PM messages
func Test_PM_TextOutsideSayIsHidden(t *testing.T) {
	h := newHarness(t)
	said := &answers{}
	h.useScripts(func(session *fakeSession, _ context.Context, prompt string) error {
		if strings.Contains(prompt, "請回覆") {
			said.add(h.call(session, "studio_say", `{"body":"收到"}`))
		}
		session.emit(agent.Event{Kind: agent.EventText, Text: "這段不該給擁有者看"})
		return nil
	}, nil, nil)
	created := h.newStudio("整理")

	h.say(created.ID, "請回覆")
	pm := h.waitRole(rolePM, 1)
	h.waitFor("the PM line", func() bool { return len(said.all()) == 1 })
	h.say(created.ID, "不用回")
	h.waitFor("both turns", func() bool { return len(pm.promptTexts()) == 2 && len(h.sessionsOf(created.ID)) == 1 })
	h.waitFor("the PM to be idle", func() bool { return h.sessionsOf(created.ID)[0].Status == studiodomain.SessionIdle })

	var got []string
	for _, message := range h.messages(created.ID) {
		got = append(got, string(message.Role)+":"+message.Body)
	}
	want := []string{string(studiodomain.MessageOwner) + ":請回覆", string(studiodomain.MessagePM) + ":收到", string(studiodomain.MessageOwner) + ":不用回"}
	if !slices.Equal(got, want) || len(said.all()) != 1 || !strings.Contains(said.all()[0], "已顯示給擁有者") {
		t.Fatalf("messages %q, say %q", got, said.all())
	}
}

// Feature: 工作室 PM
//
//	Scenario: PM 開滿 24 小時且閒著時先寫筆記再換新；新的 PM 開場帶筆記路徑與進行中的任務
//	  Given PM 開了一件任務，worker 還在跑
//	  When 時間過 24 小時並檢查換新，之後擁有者再傳一句
//	  Then 舊 PM 收到寫筆記的 prompt 後以 renewed 結束；新 PM 的開場帶筆記路徑與任務 #1；worker 仍在跑
//
// spectra-scenario: studios / PM renews after a day
// spectra-scenario: studios / New PM starts from notes
func Test_PM_RenewsAfterADay(t *testing.T) {
	h := newHarness(t)
	h.useScripts(once("開任務", func(session *fakeSession) {
		h.call(session, "studio_task_new", `{"task":"整理 TODO","title":"TODO"}`)
	}), holdTurn, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開任務")
	old := h.waitRole(rolePM, 1)
	h.waitRole(roleWorker, 1)
	h.waitFor("the PM to be idle", func() bool { return h.sessionsOf(created.ID)[0].Status == studiodomain.SessionIdle })

	h.clock.Advance(23 * time.Hour)
	h.manager.CheckRenewals()
	early := promptsWith(old, "[工作室換新]")
	h.clock.Advance(time.Hour)
	h.manager.CheckRenewals()
	notes := filepath.Join(h.dataDir, "studios", "1", "pm-notes.md")
	h.waitPrompt(old, "[工作室換新]")
	ended := h.waitEnded(h.sessionsOf(created.ID)[0].ID)
	h.say(created.ID, "繼續")
	fresh := h.waitRole(rolePM, 2)
	opening := h.waitPrompt(fresh, "繼續")

	if early != 0 || ended.Status != studiodomain.SessionDone || !slices.Contains(h.kinds(ended.ID), studiodomain.EventRenewed) {
		t.Fatalf("renewed early %d, old PM %+v %v", early, ended, h.kinds(ended.ID))
	}
	if !strings.Contains(opening, notes) || !strings.Contains(opening, "#1「TODO」running") {
		t.Errorf("opening of the new PM %q", opening)
	}
	if task := h.task(1); task.Status != studiodomain.TaskRunning || len(h.running()) != 2 {
		t.Errorf("task %+v, running %d", task, len(h.running()))
	}
}

// Feature: 工作室 PM
//
//	Scenario: PM 上一個回合讀超過 150k token 時，回合結束就換新
//	  Given PM 的回合回報讀了 160000 token
//	  When 擁有者傳一句話
//	  Then PM 收到寫筆記的 prompt 並以 renewed 結束，不用等 24 小時
//
// spectra-scenario: studios / PM renews after a day
func Test_PM_RenewsAfterALongTurn(t *testing.T) {
	h := newHarness(t)
	h.useScripts(func(session *fakeSession, _ context.Context, _ string) error {
		session.setUsage(160_000)
		return nil
	}, nil, nil)
	created := h.newStudio("整理")

	h.say(created.ID, "你好")
	pm := h.waitRole(rolePM, 1)
	h.waitPrompt(pm, "[工作室換新]")
	ended := h.waitEnded(h.sessionsOf(created.ID)[0].ID)

	if ended.Status != studiodomain.SessionDone || !slices.Contains(h.kinds(ended.ID), studiodomain.EventRenewed) {
		t.Fatalf("PM %+v, events %v", ended, h.kinds(ended.ID))
	}
}

// Feature: 工作室 PM
//
//	Scenario: 到期的 PM 正在跑回合時不換新，等它的回合與排隊的訊息都處理完才寫筆記
//	  Given PM 的回合還沒結束，時間過了 24 小時
//	  When 檢查換新，擁有者再傳一句，回合結束
//	  Then 檢查時沒有寫筆記的 prompt；回合結束後先收到排隊的話，再收到寫筆記的 prompt
//
// spectra-scenario: studios / Renewal waits for a busy PM
func Test_PM_RenewalWaitsForABusyPM(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	h.useScripts(func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.Contains(prompt, "忙") {
			return session.hold(ctx, release)
		}
		return nil
	}, nil, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "忙")
	pm := h.waitRole(rolePM, 1)

	h.clock.Advance(25 * time.Hour)
	h.manager.CheckRenewals()
	h.say(created.ID, "排隊的話")
	busy := len(pm.promptTexts())
	close(release)
	h.waitPrompt(pm, "[工作室換新]")

	prompts := pm.promptTexts()
	if busy != 1 || len(prompts) != 3 || prompts[1] != "[擁有者訊息 #2]\n排隊的話" {
		t.Fatalf("prompts while busy %d, then %q", busy, prompts)
	}
}

// Feature: 工作室 PM
//
//	Scenario: 重開 PM 只停 PM，worker 繼續跑；下一句話開新的 PM
//	  Given PM 開了一件任務，worker 在跑
//	  When 擁有者重開 PM，再傳一句話；沒有 PM 時再重開一次
//	  Then 舊 PM stopped、事件「擁有者重開 PM」；worker 仍在跑；新 PM 收到那句話；沒 PM 時重開回 false
//
// spectra-scenario: studios / Restart the PM
func Test_PM_RestartKeepsTheWorkers(t *testing.T) {
	h := newHarness(t)
	h.useScripts(once("開任務", func(session *fakeSession) {
		h.call(session, "studio_task_new", `{"task":"整理 TODO"}`)
	}), holdTurn, nil)
	created := h.newStudio("整理")
	h.say(created.ID, "開任務")
	worker := h.waitRole(roleWorker, 1)
	pmRow := h.sessionsOf(created.ID)[0]

	restarted, err := h.manager.RestartPM(h.ctx, created.ID)
	h.say(created.ID, "還在嗎")
	fresh := h.waitRole(rolePM, 2)
	h.waitPrompt(fresh, "還在嗎")
	h.waitFor("the new PM to be idle", func() bool { return h.session(3).Status == studiodomain.SessionIdle })
	if _, err := h.manager.RestartPM(h.ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	again, againErr := h.manager.RestartPM(h.ctx, created.ID)

	old := h.session(pmRow.ID)
	events := h.events(pmRow.ID)
	if !restarted || err != nil || old.Status != studiodomain.SessionStopped || events[len(events)-1].Summary != "擁有者重開 PM" {
		t.Fatalf("restarted %v %v, old PM %+v, events %+v", restarted, err, old, events)
	}
	if worker.closed.Load() || h.task(1).Status != studiodomain.TaskRunning || again || againErr != nil {
		t.Errorf("worker closed %v, task %+v, restart without a PM %v %v", worker.closed.Load(), h.task(1), again, againErr)
	}
}

// Feature: 工作室 PM
//
//	Scenario: PM 開不起來時 PM 對話加一行系統訊息，排隊的話丟掉
//	  Given agent 開不起來
//	  When 擁有者傳一句話
//	  Then PM 對話有擁有者那句與「PM 開不起來：…」；PM session failed
//
// spectra-scenario: studios / Owner and PM messages
func Test_PM_OpenFailureIsASystemLine(t *testing.T) {
	h := newHarness(t)
	h.backend.openErr = context.DeadlineExceeded
	created := h.newStudio("整理")

	h.say(created.ID, "你好")
	h.waitFor("the system line", func() bool { return len(h.messages(created.ID)) == 2 })

	messages := h.messages(created.ID)
	rows := h.sessionsOf(created.ID)
	if messages[1].Role != studiodomain.MessageSystem || !strings.HasPrefix(messages[1].Body, "PM 開不起來：") || len(rows) != 1 || rows[0].Status != studiodomain.SessionFailed {
		t.Fatalf("messages %+v, sessions %+v", messages, rows)
	}
}
