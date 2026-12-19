package brain_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/agent"
	"telebrain/domain/studio"
	"telebrain/services/brain"
)

// studioNotices are the notices of a studio the brain has not been given.
type studioNotices struct {
	mutex   sync.Mutex
	pending []studio.Notice
	marked  []int64
}

func (notices *studioNotices) Pending(context.Context) ([]studio.Notice, error) {
	notices.mutex.Lock()
	defer notices.mutex.Unlock()
	return append([]studio.Notice(nil), notices.pending...), nil
}

func (notices *studioNotices) Mark(_ context.Context, id int64, _ time.Time) (bool, error) {
	notices.mutex.Lock()
	defer notices.mutex.Unlock()
	for index, notice := range notices.pending {
		if notice.Event.ID == id {
			notices.pending = append(notices.pending[:index], notices.pending[index+1:]...)
			notices.marked = append(notices.marked, id)
			return true, nil
		}
	}
	return false, nil
}

func (notices *studioNotices) add(id int64, studioID int64, name, conclusion string) {
	report := studio.Report{Conclusion: conclusion, Summary: "摘要"}.JSON()
	notices.mutex.Lock()
	defer notices.mutex.Unlock()
	notices.pending = append(notices.pending, studio.Notice{StudioName: name, Event: studio.Event{ID: id, StudioID: studioID, Kind: studio.EventReport, Summary: conclusion, ReportJSON: &report, Notify: true}})
}

func studioFixture(t *testing.T) (*fixture, *studioNotices) {
	t.Helper()
	notices := &studioNotices{}
	return newFixture(t, func(options *brain.Options) {
		options.Studios = brain.StudioNotices{Pending: notices, Marker: notices}
	}), notices
}

func (fixture *fixture) studioPrompts() []string {
	var prompts []string
	for _, prompt := range fixture.backend.snapshotPrompts() {
		if strings.HasPrefix(prompt, "[系統通知｜工作室") {
			prompts = append(prompts, prompt)
		}
	}
	return prompts
}

// Feature: 工作室通知
//
//	Scenario: 主對話的 session 閒置時立即依序收到未送達的通知（靜默，聊天沒有訊息），每則都記為已送達；回合記為 studio_result 並帶工作室；再通知一次不重複
//	  Given 主對話已有 live session；兩則未送達的工作室通知
//	  When 通知大腦兩次
//	  Then agent 依序收到兩則通知 prompt；兩則都標為已送達；沒有送出任何訊息；用途是 studio_result 且帶工作室 W-3「整理」；第二次通知沒有重複
//
// spectra-scenario: studios / Report finishes a task
func Test_DeliverStudio_IdleSessionGetsTheNoticesSilently(t *testing.T) {
	fixture, notices := studioFixture(t)
	var refs []agent.StudioRef
	var mutex sync.Mutex
	fixture.backend.script = func(ctx context.Context, _ *fakeSession, prompt string) error {
		if ref, ok := agent.StudioRefOf(ctx); ok && strings.HasPrefix(prompt, "[系統通知｜工作室") {
			mutex.Lock()
			refs = append(refs, ref)
			mutex.Unlock()
		}
		return nil
	}
	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}
	operations := len(fixture.messenger.operations())
	notices.add(41, 3, "整理", "第一份")
	notices.add(42, 3, "整理", "第二份")

	fixture.brain.DeliverStudio(t.Context())
	fixture.brain.DeliverStudio(t.Context())

	prompts := fixture.studioPrompts()
	if len(prompts) != 2 || !strings.Contains(prompts[0], "事件 #41") || !strings.Contains(prompts[0], "第一份") || !strings.Contains(prompts[1], "事件 #42") || len(notices.marked) != 2 {
		t.Fatalf("prompts %q, marked %v", prompts, notices.marked)
	}
	if len(fixture.messenger.operations()) != operations {
		t.Error("a notice turn sent a message")
	}
	kinds := fixture.backend.snapshotKinds()
	studioTurns := 0
	for _, kind := range kinds {
		if kind == agent.RunStudioResult {
			studioTurns++
		}
	}
	if studioTurns != 2 || len(refs) != 2 || refs[0].ID != 3 || refs[0].Name != "整理" {
		t.Errorf("kinds %v, refs %+v", kinds, refs)
	}
}

// Feature: 工作室通知
//
//	Scenario: 回合進行中不插隊，通知留著，下一個主對話回合開頭先補送再處理使用者的訊息
//	  Given 主對話的回合進行中；一則未送達的通知
//	  When 回合進行中通知大腦；回合結束後使用者再送一則訊息
//	  Then 進行中那次沒有送、仍待送達；使用者的下一則訊息之前 agent 先收到通知，之後標為已送達
//
// spectra-scenario: studios / Undelivered report is sent after a restart
func Test_DeliverStudio_BusySessionKeepsTheNoticeForTheNextTurn(t *testing.T) {
	fixture, notices := studioFixture(t)
	entered, release := make(chan struct{}), make(chan struct{})
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if strings.HasSuffix(prompt, "\nhold") {
			close(entered)
			<-release
		}
		return nil
	}
	done := make(chan struct{})
	go func() {
		_ = fixture.brain.Handle(t.Context(), message("hold"))
		close(done)
	}()
	<-entered
	notices.add(41, 3, "整理", "回報")

	fixture.brain.DeliverStudio(t.Context())
	during := len(fixture.studioPrompts())
	close(release)
	<-done
	if err := fixture.brain.Handle(t.Context(), message("next")); err != nil {
		t.Fatal(err)
	}

	prompts := fixture.backend.snapshotPrompts()
	noticeAt, nextAt := -1, -1
	for index, prompt := range prompts {
		if strings.HasPrefix(prompt, "[系統通知｜工作室") {
			noticeAt = index
		}
		if strings.HasSuffix(prompt, "\nnext") {
			nextAt = index
		}
	}
	if during != 0 || noticeAt < 0 || noticeAt > nextAt || len(notices.marked) != 1 {
		t.Fatalf("during %d, notice at %d, next at %d, marked %v", during, noticeAt, nextAt, notices.marked)
	}
}

// Feature: 工作室通知
//
//	Scenario: 通知的回合失敗時留著、不標送達，下一個回合補送
//	  Given 主對話已有 live session；一則通知，第一次送會失敗
//	  When 通知大腦；之後使用者再送一則訊息
//	  Then 第一次之後仍待送達；下一則訊息前補送成功並標為已送達
//
// spectra-scenario: studios / Undelivered report is sent after a restart
func Test_DeliverStudio_FailedNoticeIsGivenAgainOnTheNextTurn(t *testing.T) {
	fixture, notices := studioFixture(t)
	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}
	failing := true
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if failing && strings.HasPrefix(prompt, "[系統通知｜工作室") {
			return errors.New("turn failed")
		}
		return nil
	}
	notices.add(41, 3, "整理", "回報")

	fixture.brain.DeliverStudio(t.Context())
	keptAfterFailure := len(notices.pending)
	failing = false
	if err := fixture.brain.Handle(t.Context(), message("next")); err != nil {
		t.Fatal(err)
	}

	if keptAfterFailure != 1 || len(notices.marked) != 1 {
		t.Fatalf("kept %d, marked %v", keptAfterFailure, notices.marked)
	}
}

// Feature: 工作室通知
//
//	Scenario: 主對話還沒有 session 時，通知會把它開起來再送（回報不能一直等到使用者先開口）
//	  Given 主對話沒有 live session；一則未送達的通知
//	  When 通知大腦
//	  Then 開了一個 session，agent 收到通知，標為已送達
//
// spectra-scenario: studios / Undelivered report is sent after a restart
func Test_DeliverStudio_OpensTheMainSessionWhenThereIsNone(t *testing.T) {
	fixture, notices := studioFixture(t)
	notices.add(41, 3, "整理", "回報")

	fixture.brain.DeliverStudio(t.Context())

	if len(fixture.studioPrompts()) != 1 || len(notices.marked) != 1 || fixture.backend.opened == 0 {
		t.Fatalf("prompts %q, marked %v, opened %d", fixture.studioPrompts(), notices.marked, fixture.backend.opened)
	}
}

// Feature: 工作室通知
//
//	Scenario: 沒有待送的通知時不開主對話的 session
//	  Given 主對話沒有 live session，也沒有通知
//	  When 通知大腦
//	  Then 沒有開任何 session
func Test_DeliverStudio_NothingPendingOpensNothing(t *testing.T) {
	fixture, _ := studioFixture(t)

	fixture.brain.DeliverStudio(t.Context())

	if fixture.backend.opened != 0 {
		t.Fatalf("opened %d sessions", fixture.backend.opened)
	}
}
