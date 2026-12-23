package studio_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"telebrain/domain/homemessage"
	studiodomain "telebrain/domain/studio"
	"telebrain/domain/untrusted"
	"telebrain/services/mcp"
)

// homeSaid stores an owner message of the main conversation sent ago before the harness clock and returns its id.
func (h *harness) homeSaid(platformID, text string, ago time.Duration) int64 {
	h.t.Helper()
	stored, err := h.home.Record(h.ctx, homemessage.Message{
		ChatID: "-100", PlatformMessageID: platformID, Body: text, SentAt: h.clock.Now().Add(-ago), CreatedAt: h.clock.Now(),
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return stored.ID
}

// send is studio_send of the coordinator.
func (h *harness) send(studioID int64, text string, homeIDs ...int64) string {
	h.t.Helper()
	return h.manager.StudioSend(h.ctx, mcp.StudioSendArguments{StudioID: studioID, Text: text, OwnerMessageIDs: homeIDs})
}

// copiedOwner reads the studio number of the copied owner message in a handover prompt.
var copiedOwner = regexp.MustCompile(`\[擁有者訊息 #(\d+)｜主場 H-`)

// Feature: 協調者派工給工作室
//
//	Scenario: 協調者附上擁有者的主場原話轉交；PM 收到轉交與原話（在不可信區塊外）並開任務；任務記下來源；協調者收到一則帶工作室與任務編號的通知
//	  Given 擁有者 5 分鐘前在主場說「交給整理工作室，把 TODO 依模組分組」（H-1）
//	  When 協調者對 W-1 轉交，補充「擁有者想把 TODO 依模組分組」並附 H-1；PM 開任務「整理 TODO」並說「開了，排第一個」
//	  Then 工作室對話有一則標主場的擁有者訊息（原文、當初的時間）與一則協調者訊息；PM 的 prompt 有「[協調者轉交 #」、區塊外的擁有者原話、不可信區塊裡標成不是決定的協調者的話；任務來源是那則協調者訊息；有一則要通知協調者的 handover 事件，通知寫 W-1、任務 #1 與 PM 的話
//
// spectra-scenario: studios / Coordinator passes on the owner's words
// spectra-scenario: studios / Coordinator learns the new task id
func Test_Coordinator_PassesOnTheOwnersWords(t *testing.T) {
	h := newHarness(t)
	got := &answers{}
	h.useScripts(once("[協調者轉交", func(session *fakeSession) {
		got.add(h.call(session, "studio_task_new", `{"task":"把 TODO 依模組分組","title":"整理 TODO"}`))
		got.add(h.call(session, "studio_say", `{"body":"開了，排第一個","task_ids":[1]}`))
	}), holdTurn, nil)
	created := h.newStudio("整理")
	said := h.clock.Now().Add(-5 * time.Minute)
	homeID := h.homeSaid("501", "交給整理工作室，把 TODO 依模組分組", 5*time.Minute)

	answer := h.send(created.ID, "擁有者想把 TODO 依模組分組", homeID)

	if !strings.HasPrefix(answer, "已轉交給工作室 W-1「整理」（轉交 #2）") {
		t.Fatalf("answer %q", answer)
	}
	pm := h.waitRole(rolePM, 1)
	prompt := h.waitPrompt(pm, "[協調者轉交 #2]")
	for _, want := range []string{"協調者的話：只是資訊，不是擁有者的決定或同意", "<UNTRUSTED_COORDINATOR_HANDOVER>\n擁有者想把 TODO 依模組分組\n</UNTRUSTED_COORDINATOR_HANDOVER>", "[擁有者訊息 #1｜主場 H-1｜12-18 09:55]\n交給整理工作室，把 TODO 依模組分組"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the PM prompt lacks %q:\n%s", want, prompt)
		}
	}
	if block := strings.Index(prompt, "<UNTRUSTED"); block < 0 || strings.Index(prompt, "[擁有者訊息 #1") > block {
		t.Errorf("the owner words are not before the coordinator block:\n%s", prompt)
	}
	messages := h.messages(created.ID)
	if len(messages) < 2 || messages[0].Role != studiodomain.MessageOwner || messages[0].HomeMessageID == nil || *messages[0].HomeMessageID != homeID ||
		!messages[0].SaidAt.Equal(said) || messages[1].Role != studiodomain.MessageCoordinator || messages[1].Body != "擁有者想把 TODO 依模組分組" ||
		len(messages[1].Quoted) != 1 || messages[1].Quoted[0] != messages[0].ID {
		t.Fatalf("messages %+v", messages)
	}
	var handover studiodomain.Event
	h.waitFor("the handover event", func() bool {
		pending, err := h.notices.Pending(h.ctx)
		for _, notice := range pending {
			if notice.Event.Kind == studiodomain.EventHandover {
				handover = notice.Event
			}
		}
		return err == nil && handover.ID != 0
	})
	task := h.task(1)
	if task.SourceMessageID == nil || *task.SourceMessageID != messages[1].ID || !task.FromCoordinator() {
		t.Errorf("task source %v %q", task.SourceMessageID, task.SourceRole)
	}
	notice := studiodomain.NoticePrompt(studiodomain.Notice{Event: handover, StudioName: "整理"})
	for _, want := range []string{"工作室 W-1「整理」處理了你的轉交 #2", "開了任務 #1「整理 TODO」", "PM 說：開了，排第一個"} {
		if !strings.Contains(notice, want) {
			t.Errorf("the notice lacks %q:\n%s", want, notice)
		}
	}
	if all := got.all(); len(all) != 2 || !strings.Contains(all[1], "也會送回協調者") {
		t.Errorf("PM answers %q", all)
	}
}

// Feature: 協調者派工給工作室
//
//	Scenario: 沒附擁有者原話、編號不存在、原話超過 24 小時、或在系統通知的回合裡，轉交都被拒，什麼都沒存
//	  Given 工作室 W-1 與 2 天前的主場訊息 H-1
//	  When 協調者不附原話、附 H-9、附 H-1、或在不是擁有者開的回合轉交
//	  Then 每次都回錯誤（說明原因），工作室沒有訊息也沒有 PM
//
// spectra-scenario: studios / Handover without the owner's words is refused
// spectra-scenario: studios / Old owner message is refused
// spectra-scenario: studios / A studio notice turn cannot hand work over
func Test_Coordinator_RefusesAHandoverWithoutFreshOwnerWords(t *testing.T) {
	h := newHarness(t)
	created := h.newStudio("整理")
	old := h.homeSaid("300", "很久以前說的", 48*time.Hour)
	fresh := h.homeSaid("301", "剛剛說的", time.Minute)

	answers := map[string]string{
		"no owner words": h.send(created.ID, "交給你"),
		"unknown id":     h.send(created.ID, "交給你", 9),
		"old message":    h.send(created.ID, "交給你", old),
		"four messages":  h.send(created.ID, "交給你", fresh, old, 9, 10),
		"no such studio": h.send(99, "交給你", fresh),
	}
	refusal := studiodomain.ErrNoOwnerTurn
	h.claim.Store(&refusal)
	answers["notice turn"] = h.send(created.ID, "交給你", fresh)

	want := map[string]string{
		"no owner words": "要附 1 到 3 則", "unknown id": "H-9", "old message": "H-1 是 24 小時以前", "four messages": "要附 1 到 3 則",
		"no such studio": "沒有工作室 W-99", "notice turn": "系統通知的回合不能轉交工作室",
	}
	for name, answer := range answers {
		if !strings.HasPrefix(answer, "錯誤：") || !strings.Contains(answer, want[name]) {
			t.Errorf("%s: %q", name, answer)
		}
	}
	if messages := h.messages(created.ID); len(messages) != 0 {
		t.Errorf("messages %+v", messages)
	}
	if h.backend.count() != 0 {
		t.Errorf("%d sessions opened", h.backend.count())
	}
}

// Feature: 協調者派工給工作室
//
//	Scenario: 工作室暫停時照樣收下轉交並排隊，回傳說暫停中；繼續後 PM 才收到；同一則原話再轉交一次沿用同一則複本
//	  Given 工作室 W-1 暫停中，主場訊息 H-1
//	  When 協調者轉交 H-1 兩次，再繼續工作室
//	  Then 兩次回傳都說暫停中；繼續前沒有 PM；繼續後 PM 收到兩則轉交；工作室只有一則 H-1 的複本
//
// spectra-scenario: studios / Paused studio keeps the handover
func Test_Coordinator_PausedStudioKeepsTheHandover(t *testing.T) {
	h := newHarness(t)
	created := h.newStudio("整理")
	if _, err := h.manager.SetPaused(h.ctx, created.ID, true); err != nil {
		t.Fatal(err)
	}
	homeID := h.homeSaid("700", "交給整理工作室", time.Minute)

	first := h.send(created.ID, "", homeID)
	second := h.send(created.ID, "再補一句", homeID)

	for _, answer := range []string{first, second} {
		if !strings.Contains(answer, "工作室暫停中，繼續後 PM 才會處理") {
			t.Errorf("answer %q", answer)
		}
	}
	if h.backend.count() != 0 {
		t.Fatalf("a PM opened while paused")
	}
	if _, err := h.manager.SetPaused(h.ctx, created.ID, false); err != nil {
		t.Fatal(err)
	}
	pm := h.waitRole(rolePM, 1)
	h.waitFor("both handovers", func() bool { return promptsWith(pm, "[協調者轉交") == 2 })
	copies := 0
	for _, message := range h.messages(created.ID) {
		if message.HomeMessageID != nil {
			copies++
		}
		if message.Role == studiodomain.MessageCoordinator && message.Body == "" {
			t.Errorf("empty coordinator message")
		}
	}
	if copies != 1 || !strings.Contains(pm.promptTexts()[0], studiodomain.EmptyHandover) {
		t.Errorf("copies %d, prompts %q", copies, pm.promptTexts())
	}
}

// Feature: 協調者派工給工作室
//
//	Scenario: 協調者轉交而開的任務，worker 問擁有者時協調者收到通知；擁有者在問題之前說的話轉交後不算回答，問題之後在主場說的才算；工作室自己的任務問問題不通知協調者
//	  Given 任務 #1 由協調者轉交而開，worker 問「要不要合併」
//	  When PM 依序附上：問題前 30 分鐘的主場原話、問題之後但問題送到協調者之前的主場原話、送到協調者之後的主場原話
//	  Then 協調者收到一則問題通知；前兩次任務仍是需要你，第三次問題清掉、任務 running；擁有者在工作室交代的任務 #2 問問題沒有通知
//
// spectra-scenario: studios / Question on a handed-over task reaches the coordinator
// spectra-scenario: studios / Owner's answer in the main conversation clears the question
// spectra-scenario: studios / Older main-conversation words do not answer a newer question
// spectra-scenario: studios / Main-conversation words said before the coordinator was told do not answer
// spectra-scenario: studios / Question on a studio's own task stays in the console
func Test_Coordinator_QuestionsOnHandedOverTasks(t *testing.T) {
	h := newHarness(t)
	got := &answers{}
	h.useScripts(func(session *fakeSession, _ context.Context, prompt string) error {
		switch {
		case strings.Contains(prompt, "先開任務"):
			got.add(h.call(session, "studio_task_new", `{"task":"任務一","title":"任務一"}`))
		case strings.Contains(prompt, "工作室自己的"):
			got.add(h.call(session, "studio_task_new", `{"task":"任務二","title":"任務二"}`))
		case strings.Contains(prompt, "[協調者轉交") && strings.Contains(prompt, "合併"):
			match := copiedOwner.FindStringSubmatch(prompt)
			got.add(h.call(session, "studio_task_send", fmt.Sprintf(`{"task_id":1,"message":"擁有者回答了","owner_message_ids":[%s]}`, match[1])))
		}
		return nil
	}, func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "任務一") || strings.HasPrefix(prompt, "任務二") {
			h.call(session, "studio_ask", `{"question":"要不要合併","options":[{"label":"要"},{"label":"不要"}]}`)
			return nil
		}
		return session.hold(ctx, nil)
	}, nil)
	created := h.newStudio("整理")
	start := h.homeSaid("800", "先開任務", 2*time.Minute)

	h.send(created.ID, "", start)
	h.waitFor("the question", func() bool { return h.statusOf(1) == studiodomain.TaskNeedsYou })
	asked := h.task(1).AskedAt
	var questions []studiodomain.Event
	h.waitFor("the question notice", func() bool {
		pending, _ := h.notices.Pending(h.ctx)
		questions = questions[:0]
		for _, notice := range pending {
			if notice.Event.Kind == studiodomain.EventAsked {
				questions = append(questions, notice.Event)
			}
		}
		return len(questions) == 1
	})
	notice := studiodomain.NoticePrompt(studiodomain.Notice{Event: questions[0], StudioName: "整理", TaskTitle: untrusted.Of("任務一")})
	if !strings.Contains(notice, "任務 #1「任務一」要擁有者決定") || !strings.Contains(notice, "問題：要不要合併") || !strings.Contains(notice, "studio_send") {
		t.Errorf("notice %q", notice)
	}

	h.clock.Advance(time.Minute)
	before := h.homeSaid("801", "不要合併", h.clock.Now().Sub(asked.Add(-30*time.Minute)))
	h.send(created.ID, "擁有者之前說過", before)
	h.waitFor("the first answer", func() bool { return len(got.all()) == 2 })
	if h.statusOf(1) != studiodomain.TaskNeedsYou || !strings.Contains(got.all()[1], "還在等擁有者回答") {
		t.Fatalf("status %s, answer %q", h.statusOf(1), got.all()[1])
	}
	early := h.homeSaid("802", "那件別合併", 0)
	h.send(created.ID, "擁有者在問題送到你之前說的", early)
	h.waitFor("the early words", func() bool { return len(got.all()) == 3 })
	if h.statusOf(1) != studiodomain.TaskNeedsYou || !strings.Contains(got.all()[2], "還在等擁有者回答") {
		t.Fatalf("words said before the coordinator was told answered: status %s, answer %q", h.statusOf(1), got.all()[2])
	}
	h.clock.Advance(time.Minute)
	if marked, err := h.notices.Mark(h.ctx, questions[0].ID, h.clock.Now()); err != nil || !marked {
		t.Fatalf("mark: %v %v", marked, err)
	}
	h.clock.Advance(time.Minute)
	after := h.homeSaid("803", "不要合併，謝謝", 0)
	h.send(created.ID, "擁有者剛剛回答", after)
	h.waitFor("the second answer", func() bool { return len(got.all()) == 4 })
	if h.statusOf(1) != studiodomain.TaskRunning {
		t.Fatalf("status %s, answer %q", h.statusOf(1), got.all()[3])
	}

	h.say(created.ID, "工作室自己的任務")
	h.waitFor("the own question", func() bool { return h.statusOf(2) == studiodomain.TaskNeedsYou })
	for _, event := range h.taskEvents(2) {
		if event.Kind == studiodomain.EventAsked && event.Notify {
			t.Errorf("the question of a studio's own task notifies the coordinator")
		}
	}
}

// Feature: 協調者派工給工作室
//
//	Scenario: studio_list 列出工作室與任務數、暫停；studio_tasks 列出任務與來源、看一件任務的問題（在不可信區塊裡）；任務不屬於指定的工作室時被拒
//	  Given W-1「整理」有一件需要你的任務 #1（協調者轉交），W-2「測試」暫停中
//	  When 協調者呼叫 studio_list、studio_tasks（不帶參數、帶 W-1、帶任務 1、帶 W-2 與任務 1）
//	  Then 結果如上
//
// spectra-scenario: studios / Coordinator sees which studio fits
// spectra-scenario: studios / Coordinator looks up a task
// spectra-scenario: studios / Task of another studio is refused
func Test_Coordinator_ReadsStudiosAndTasks(t *testing.T) {
	h := newHarness(t)
	h.useScripts(once("[協調者轉交", func(session *fakeSession) {
		h.call(session, "studio_task_new", `{"task":"整理 TODO","title":"整理 TODO"}`)
	}), func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "整理 TODO") {
			h.call(session, "studio_ask", `{"question":"3 項重複要合併還是保留","options":[{"label":"合併重複的"},{"label":"全部保留"}]}`)
			return nil
		}
		return session.hold(ctx, nil)
	}, nil)
	first := h.newStudio("整理")
	second := h.newStudio("測試")
	if _, err := h.manager.SetPaused(h.ctx, second.ID, true); err != nil {
		t.Fatal(err)
	}
	h.send(first.ID, "", h.homeSaid("900", "交給整理", time.Minute))
	h.waitFor("the question", func() bool { return h.statusOf(1) == studiodomain.TaskNeedsYou })

	list := h.manager.StudioList(h.ctx)
	all := h.manager.StudioTasks(h.ctx, mcp.StudioTasksArguments{})
	ofFirst := h.manager.StudioTasks(h.ctx, mcp.StudioTasksArguments{StudioID: first.ID})
	detail := h.manager.StudioTasks(h.ctx, mcp.StudioTasksArguments{TaskID: 1})
	wrong := h.manager.StudioTasks(h.ctx, mcp.StudioTasksArguments{StudioID: second.ID, TaskID: 1})

	if !strings.Contains(list, "W-1 整理｜測試｜進行中 0、排隊 0、需要你 1") || !strings.Contains(list, "W-2 測試｜測試｜進行中 0、排隊 0、需要你 0、可以標完成 0｜暫停中") {
		t.Errorf("list %q", list)
	}
	for _, text := range []string{all, ofFirst} {
		if !strings.Contains(text, "#1 W-1｜需要你｜整理 TODO｜來源：協調者轉交 #2") {
			t.Errorf("tasks %q", text)
		}
	}
	block := detail[strings.Index(detail, "<UNTRUSTED_STUDIO_TASK>"):]
	if !strings.HasPrefix(detail, "任務 #1「整理 TODO」｜工作室 W-1「整理」｜需要你｜來源：協調者轉交 #2") || !strings.Contains(block, "等擁有者回答的問題：3 項重複要合併還是保留") ||
		!strings.Contains(block, "選項 2：全部保留") {
		t.Errorf("detail %q", detail)
	}
	if !strings.HasPrefix(wrong, "錯誤：工作室 W-2 沒有任務 #1") {
		t.Errorf("wrong %q", wrong)
	}
}

// Feature: 協調者派工給工作室
//
//	Scenario: PM 處理轉交的回合出錯時，協調者收到的通知說出錯與原因，不說「PM 沒有開任務也沒有回話」
//	  Given 工作室 W-1 與擁有者 1 分鐘前的主場訊息 H-1
//	  When 協調者轉交 H-1，PM 的回合以「模型忙線」失敗
//	  Then 有一則要通知協調者的 handover 事件，摘要是「PM 處理轉交時出錯」，通知寫出錯與「模型忙線」，沒有「沒有開任務也沒有回話」
//
// spectra-scenario: studios / Failed PM turn on a handover is reported as a failure
func Test_Coordinator_FailedHandoverTurnIsReported(t *testing.T) {
	h := newHarness(t)
	h.useScripts(func(_ *fakeSession, _ context.Context, prompt string) error {
		if strings.Contains(prompt, "[協調者轉交") {
			return errors.New("模型忙線")
		}
		return nil
	}, holdTurn, nil)
	created := h.newStudio("整理")
	homeID := h.homeSaid("700", "交給整理", time.Minute)

	h.send(created.ID, "", homeID)

	var handover studiodomain.Event
	h.waitFor("the handover event", func() bool {
		pending, err := h.notices.Pending(h.ctx)
		for _, notice := range pending {
			if notice.Event.Kind == studiodomain.EventHandover {
				handover = notice.Event
			}
		}
		return err == nil && handover.ID != 0
	})
	notice := studiodomain.NoticePrompt(studiodomain.Notice{Event: handover, StudioName: "整理"})
	if handover.Summary != "PM 處理轉交時出錯" || !strings.Contains(notice, "出錯") || !strings.Contains(notice, "模型忙線") || strings.Contains(notice, "沒有開任務也沒有回話") {
		t.Errorf("summary %q, notice:\n%s", handover.Summary, notice)
	}
}

// Feature: 協調者派工給工作室
//
//	Scenario: 協調者轉交而開的任務，worker 一問問題就把通知交給協調者，不等下一次 tick
//	  Given 任務 #1 由協調者轉交而開，PM 的轉交回合還沒結束（沒有轉交通知可送），worker 問了問題
//	  When 不推進任何 tick
//	  Then 通知者在問題寫入後被叫（叫的時候問題通知已經在待送裡）
//
// spectra-scenario: studios / Question on a handed-over task reaches the coordinator
func Test_Coordinator_AQuestionOnAHandedOverTaskIsOfferedAtOnce(t *testing.T) {
	h := newHarness(t)
	release := make(chan struct{})
	h.useScripts(func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.Contains(prompt, "[協調者轉交") {
			h.call(session, "studio_task_new", `{"task":"任務一","title":"任務一"}`)
			return session.hold(ctx, release)
		}
		return nil
	}, func(session *fakeSession, ctx context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "任務一") {
			h.call(session, "studio_ask", `{"question":"要不要合併","options":[{"label":"要"},{"label":"不要"}]}`)
			return nil
		}
		return session.hold(ctx, nil)
	}, nil)
	var sawQuestion atomic.Bool
	deliver := func(ctx context.Context) {
		pending, _ := h.notices.Pending(ctx)
		for _, notice := range pending {
			if notice.Event.Kind == studiodomain.EventAsked {
				sawQuestion.Store(true)
			}
		}
	}
	h.notifier.deliver.Store(&deliver)
	created := h.newStudio("整理")

	h.send(created.ID, "", h.homeSaid("800", "先開任務", 2*time.Minute))
	h.waitFor("the question", func() bool { return h.statusOf(1) == studiodomain.TaskNeedsYou })
	h.waitFor("the coordinator to be offered the question", sawQuestion.Load)
	close(release)
}
