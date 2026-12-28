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
	studioservice "telebrain/services/studio"
)

// noticeCall is one call to a fakeChannel: a send, or an edit of a sent message.
type noticeCall struct {
	edit      bool
	messageID int64
	view      studiodomain.NoticeView
	silent    bool
}

// fakeChannel gives each sent message the next id and keeps the calls that worked.
type fakeChannel struct {
	mutex sync.Mutex
	made  []noticeCall
	// failure, when set, fails every call; gone are the messages that were deleted.
	failure error
	gone    map[int64]bool
	sent    int64
}

func (channel *fakeChannel) SendNotice(_ context.Context, view studiodomain.NoticeView, silent bool) (int64, error) {
	channel.mutex.Lock()
	defer channel.mutex.Unlock()
	if channel.failure != nil {
		return 0, channel.failure
	}
	channel.sent++
	channel.made = append(channel.made, noticeCall{messageID: channel.sent, view: view, silent: silent})
	return channel.sent, nil
}

func (channel *fakeChannel) EditNotice(_ context.Context, messageID int64, view studiodomain.NoticeView) error {
	channel.mutex.Lock()
	defer channel.mutex.Unlock()
	if channel.failure != nil {
		return channel.failure
	}
	if channel.gone[messageID] {
		return fmt.Errorf("%w: message to edit not found", studioservice.ErrMessageGone)
	}
	channel.made = append(channel.made, noticeCall{edit: true, messageID: messageID, view: view})
	return nil
}

func (channel *fakeChannel) calls() []noticeCall {
	channel.mutex.Lock()
	defer channel.mutex.Unlock()
	return append([]noticeCall(nil), channel.made...)
}

// last is the newest call, the zero one before the first.
func (channel *fakeChannel) last() noticeCall {
	made := channel.calls()
	if len(made) == 0 {
		return noticeCall{}
	}
	return made[len(made)-1]
}

func (channel *fakeChannel) fail(err error) {
	channel.mutex.Lock()
	defer channel.mutex.Unlock()
	channel.failure = err
}

func (channel *fakeChannel) remove(messageID int64) {
	channel.mutex.Lock()
	defer channel.mutex.Unlock()
	channel.gone = map[int64]bool{messageID: true}
}

// memoryNotices keeps the notice in memory; failSave fails the next saves.
type memoryNotices struct {
	notice   *studiodomain.DecisionNotice
	failSave error
}

func (store *memoryNotices) Notice(context.Context) (studiodomain.DecisionNotice, bool, error) {
	if store.notice == nil {
		return studiodomain.DecisionNotice{}, false, nil
	}
	return *store.notice, true, nil
}

func (store *memoryNotices) SaveNotice(_ context.Context, notice studiodomain.DecisionNotice) error {
	if store.failSave != nil {
		return store.failSave
	}
	store.notice = &notice
	return nil
}

func (store *memoryNotices) ClearNotice(context.Context) error {
	store.notice = nil
	return nil
}

// noticeStage is a DecisionNotice on fakes: waiting are the questions that wait, night is outside the reminder hours.
type noticeStage struct {
	t       *testing.T
	channel *fakeChannel
	store   *memoryNotices
	waiting []studiodomain.Decision
	night   bool
	notice  *studioservice.DecisionNotice
}

func newNoticeStage(t *testing.T) *noticeStage {
	stage := &noticeStage{t: t, channel: &fakeChannel{}, store: &memoryNotices{}}
	stage.home(1001)
	return stage
}

// home makes the chat the home, as a start with other settings does.
func (stage *noticeStage) home(chatID int64) {
	stage.notice = studioservice.NewDecisionNotice(studioservice.NoticeOptions{
		Waiting: func(context.Context) ([]studiodomain.Decision, error) { return stage.waiting, nil },
		Store:   stage.store, Channel: stage.channel, ChatID: chatID, MiniAppURL: "https://tb.example.com",
		Audible: func(context.Context, time.Time) bool { return !stage.night }, Now: time.Now,
	})
}

// wait makes the questions with the ids the ones that wait and aligns the notice.
func (stage *noticeStage) wait(ids ...int64) {
	stage.t.Helper()
	stage.waiting = nil
	for _, id := range ids {
		stage.waiting = append(stage.waiting, studiodomain.Decision{ID: id, StudioName: "官網改版", Task: studiodomain.Task{Question: fmt.Sprintf("第 %d 題", id)}})
	}
	stage.notice.Align(context.Background())
}

// expect checks how many calls were made and the newest one.
func (stage *noticeStage) expect(when string, count int, want noticeCall, firstLine string) {
	stage.t.Helper()
	made, last := stage.channel.calls(), stage.channel.last()
	line, _, _ := strings.Cut(last.view.Text, "\n")
	if len(made) != count || last.edit != want.edit || last.messageID != want.messageID || last.silent != want.silent || line != firstLine {
		stage.t.Errorf("%s: %d calls, the last %+v; want %d and %+v with %q", when, len(made), last, count, want, firstLine)
	}
}

// Feature: 工作室決定的一則通知
//
//	Scenario: 第一項送一則會響的；再來的、少掉的都改同一則；沒變就不動；都沒有了就收掉，下一項另送一則會響的
//	  Given 白天，沒有決定在等
//	  When 沒有決定時對齊、來 501、再對齊一次、又來 502、501 答掉、502 也答掉、再來 503
//	  Then 一共送兩則、改三次；收掉後記住的那則沒了；第二則是新訊息而且會響
//
// spectra-scenario: studio-decisions / First decision
// spectra-scenario: studio-decisions / Another decision while one waits
// spectra-scenario: studio-decisions / Last decision is answered
func Test_DecisionNotice_OneMessage(t *testing.T) {
	stage := newNoticeStage(t)
	stage.wait()
	if len(stage.channel.calls()) != 0 {
		t.Fatalf("sent with nothing waiting: %+v", stage.channel.calls())
	}

	stage.wait(501)
	stage.wait(501)
	stage.expect("first", 1, noticeCall{messageID: 1}, "工作室有 1 項決定在等你")
	stage.wait(501, 502)
	stage.expect("second", 2, noticeCall{edit: true, messageID: 1}, "工作室有 2 項決定在等你")
	stage.wait(502)
	stage.expect("one answered", 3, noticeCall{edit: true, messageID: 1}, "工作室有 1 項決定在等你")
	if button := stage.channel.last().view.Button; button == nil || button.URL != "https://tb.example.com?open=studio/502" {
		t.Errorf("button %+v", button)
	}
	stage.wait()
	stage.expect("none", 4, noticeCall{edit: true, messageID: 1}, "目前沒有工作室的決定在等你")
	if stage.channel.last().view.Button != nil || stage.store.notice != nil {
		t.Errorf("the closed notice has button %+v and is remembered as %+v", stage.channel.last().view.Button, stage.store.notice)
	}
	stage.wait(503)
	stage.expect("next", 5, noticeCall{messageID: 2}, "工作室有 1 項決定在等你")
}

// Feature: 工作室決定的一則通知
//
//	Scenario: 提醒時段以外送的不響，早上不補響
//	  Given 現在在提醒時段以外
//	  When 來 501，到了早上再對齊
//	  Then 只有一則，不響
//
// spectra-scenario: studio-decisions / Decision at night
func Test_DecisionNotice_IsSilentAtNight(t *testing.T) {
	stage := newNoticeStage(t)
	stage.night = true
	stage.wait(501)
	stage.night = false
	stage.wait(501)
	stage.expect("morning", 1, noticeCall{messageID: 1, silent: true}, "工作室有 1 項決定在等你")
}

// Feature: 工作室決定的一則通知
//
//	Scenario: 擁有者刪掉通知後又來一項，另送一則不響的；刪掉後沒有決定在等，什麼都不送
//	  Given 501 的通知被刪掉
//	  When 來 502；這一則也刪掉後兩項都答掉
//	  Then 新的一則列出兩項而且不響；最後沒有再送，也不記得任何通知
//
// spectra-scenario: studio-decisions / Owner deleted the notice
func Test_DecisionNotice_ReplacesADeletedMessage(t *testing.T) {
	stage := newNoticeStage(t)
	stage.wait(501)
	stage.channel.remove(1)
	stage.wait(501, 502)
	stage.expect("after the delete", 2, noticeCall{messageID: 2, silent: true}, "工作室有 2 項決定在等你")
	stage.channel.remove(2)
	stage.wait()
	stage.expect("none", 2, noticeCall{messageID: 2, silent: true}, "工作室有 2 項決定在等你")
	if stage.store.notice != nil {
		t.Errorf("still remembered: %+v", stage.store.notice)
	}
}

// Feature: 工作室決定的一則通知
//
//	Scenario: 送不出去或改不動時下一次補上；存不進資料庫時不重送；主場換了聊天就在新的地方送
//	  Given Telegram 連不上
//	  When 來 501、恢復後再對齊；又連不上時來 502、恢復後再對齊；資料庫寫不進時少一項、恢復後再對齊；主場換成 1002
//	  Then 501 只送一則；502 改在同一則；資料庫恢復後沒有多送；換主場後新送一則並記住新的聊天
//
// spectra-scenario: studio-decisions / Another decision while one waits
func Test_DecisionNotice_MakesUpForFailures(t *testing.T) {
	stage := newNoticeStage(t)
	offline := errors.New("connection reset")
	stage.channel.fail(offline)
	stage.wait(501)
	stage.channel.fail(nil)
	stage.wait(501)
	stage.expect("send made up", 1, noticeCall{messageID: 1}, "工作室有 1 項決定在等你")
	stage.channel.fail(offline)
	stage.wait(501, 502)
	stage.channel.fail(nil)
	stage.wait(501, 502)
	stage.expect("edit made up", 2, noticeCall{edit: true, messageID: 1}, "工作室有 2 項決定在等你")

	stage.wait()
	stage.store.failSave = errors.New("database is locked")
	stage.wait(503)
	stage.wait(503)
	stage.store.failSave = nil
	stage.wait(503)
	stage.expect("sent once", 4, noticeCall{messageID: 2}, "工作室有 1 項決定在等你")
	if stage.store.notice == nil || stage.store.notice.MessageID != 2 {
		t.Errorf("remembered %+v", stage.store.notice)
	}

	stage.home(1002)
	stage.wait(503)
	stage.expect("new home", 5, noticeCall{messageID: 3}, "工作室有 1 項決定在等你")
	if stage.store.notice == nil || stage.store.notice.ChatID != 1002 {
		t.Errorf("remembered %+v", stage.store.notice)
	}
}

// Feature: 工作室決定的一則通知
//
//	Scenario: 十個地方同時要求對齊，只送出一則
//	  Given 501 在等，還沒有通知
//	  When 十個 goroutine 同時對齊
//	  Then 只送了一則
//
// spectra-scenario: studio-decisions / First decision
func Test_DecisionNotice_TenAtOnceSendOne(t *testing.T) {
	stage := newNoticeStage(t)
	stage.waiting = []studiodomain.Decision{{ID: 501, StudioName: "官網改版", Task: studiodomain.Task{Question: "哪一張"}}}
	var group sync.WaitGroup
	for range 10 {
		group.Go(func() { stage.notice.Align(context.Background()) })
	}
	group.Wait()
	stage.expect("ten at once", 1, noticeCall{messageID: 1}, "工作室有 1 項決定在等你")
}

// waitNotice waits until the newest call of the notice begins with firstLine and is, or is not, an edit.
func (h *harness) waitNotice(edit bool, firstLine string) noticeCall {
	h.t.Helper()
	var last noticeCall
	h.waitFor("the notice "+firstLine, func() bool {
		last = h.telegram.last()
		return last.edit == edit && strings.HasPrefix(last.view.Text, firstLine)
	})
	return last
}

// Feature: 工作室決定的一則通知
//
//	Scenario: 問題出現就有通知；重啟打斷任務，通知收掉；接續後另送一則，編號一樣；停掉、刪掉也都收掉
//	  Given worker 問了「要合併嗎」
//	  When 重啟、接續、停掉、再接續、刪掉
//	  Then 每一步的通知如上；兩則通知的按鈕打開同一個編號
//
// spectra-scenario: studio-decisions / Restart interrupts the waiting task
// spectra-scenario: studio-decisions / Last decision is answered
func Test_DecisionNotice_FollowsTheTask(t *testing.T) {
	const waits, none = "工作室有 1 項決定在等你", "目前沒有工作室的決定在等你"
	stage := newResumeStage(t)
	stage.asks = true
	stage.open(1, "掃描", studiodomain.TaskNeedsYou)
	first := stage.waitNotice(false, waits)

	stage.restart()
	stage.waitNotice(true, none)
	stage.resume(1)
	again := stage.waitNotice(false, waits)
	if _, err := stage.manager.StopTask(stage.ctx, 1); err != nil {
		t.Fatal(err)
	}
	stage.waitNotice(true, none)
	stage.resume(1)
	third := stage.waitNotice(false, waits)
	if err := stage.manager.DeleteTask(stage.ctx, 1); err != nil {
		t.Fatal(err)
	}
	stage.waitNotice(true, none)

	if first.view.Button == nil || again.view.Button == nil || *first.view.Button != *again.view.Button || again.messageID == first.messageID || third.messageID == again.messageID || again.silent {
		t.Errorf("first %+v, again %+v, third %+v", first, again, third)
	}
}

// Feature: 用編號回答工作室的決定
//
//	Scenario: 選項與自己寫的話，worker 與 PM 收到的跟控制台回答時一樣；回答過的編號答不到下一題；通知跟著變
//	  Given worker 問第一題，回答後問第二題
//	  When 選第 1 個選項回答第一題、用第一題的編號再答一次、選不存在的選項、寫空白、用一段話回答第二題
//	  Then worker 收到「[擁有者選了] 全部保留」與擁有者的原話；PM 都收到通知；過期的是 ErrDecisionHandled，第二題照樣在等；不合格的各自被拒；最後通知收掉
//
// spectra-scenario: studio-decisions / Answer with an option
// spectra-scenario: studio-decisions / Answer in the owner's own words
// spectra-scenario: studio-decisions / Stale page answers an old question
func Test_Manager_AnswerDecision(t *testing.T) {
	h := newHarness(t)
	h.useScripts(openTask(h, "開任務", `{"task":"整理 TODO","title":"TODO"}`, &answers{}), func(session *fakeSession, _ context.Context, prompt string) error {
		if strings.HasPrefix(prompt, "整理 TODO") || strings.HasPrefix(prompt, "[擁有者選了]") {
			h.call(session, "studio_ask", `{"question":"要合併嗎","options":[{"label":"合併重複的"},{"label":"全部保留"}]}`)
		}
		return nil
	}, nil)
	h.say(h.newStudio("整理").ID, "開任務")
	waiting := func(former int64) studiodomain.Decision {
		t.Helper()
		var found studiodomain.Decision
		h.waitFor("a question after "+fmt.Sprint(former), func() bool {
			decisions, err := h.repo.Decisions(h.ctx)
			if err == nil && len(decisions) == 1 {
				found = decisions[0]
			}
			return found.ID > former
		})
		return found
	}
	option := func(number int) studiodomain.DecisionAnswer { return studiodomain.DecisionAnswer{Option: &number} }

	first := waiting(0)
	// a question answered before its notice went out leaves no notice to close
	h.waitNotice(false, "工作室有 1 項決定在等你")
	answered, err := h.manager.AnswerDecision(h.ctx, first.ID, option(1))
	if err != nil || answered.Status != studiodomain.TaskRunning {
		t.Fatalf("answered %+v, %v", answered, err)
	}
	second := waiting(first.ID)
	_, stale := h.manager.AnswerDecision(h.ctx, first.ID, option(0))
	_, staleWords := h.manager.AnswerDecision(h.ctx, first.ID, studiodomain.DecisionAnswer{Text: "合併"})
	_, badOption := h.manager.AnswerDecision(h.ctx, second.ID, option(2))
	_, blank := h.manager.AnswerDecision(h.ctx, second.ID, studiodomain.DecisionAnswer{Text: "  "})
	if still := waiting(first.ID); still.ID != second.ID {
		t.Errorf("the second question is %d, now %d waits", second.ID, still.ID)
	}
	if _, err := h.manager.AnswerDecision(h.ctx, second.ID, studiodomain.DecisionAnswer{Text: "只留 inbox 那組"}); err != nil {
		t.Fatal(err)
	}

	for name, one := range map[string]struct{ got, want error }{
		"stale option": {stale, studiodomain.ErrDecisionHandled}, "stale words": {staleWords, studiodomain.ErrDecisionHandled},
		"option that does not exist": {badOption, studiodomain.ErrChoice}, "blank words": {blank, studiodomain.ErrOwnerToTask},
	} {
		if !errors.Is(one.got, one.want) {
			t.Errorf("%s: %v", name, one.got)
		}
	}
	worker, pm := h.waitRole(roleWorker, 1), h.waitRole(rolePM, 1)
	h.waitPrompt(worker, studiodomain.OwnerToWorkerPrompt("只留 inbox 那組"))
	h.waitPrompt(pm, "擁有者回答了任務")
	h.waitPrompt(pm, "只留 inbox 那組")
	if count := promptsWith(worker, "[擁有者選了] 全部保留"); count != 1 || promptsWith(worker, "合併重複的") != 0 {
		t.Errorf("the worker got the option %d times: %q", count, worker.promptTexts())
	}
	h.waitNotice(true, "目前沒有工作室的決定在等你")
}
