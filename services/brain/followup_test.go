package brain_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	followupcommand "telebrain/application/followup/command"
	followupquery "telebrain/application/followup/query"
	followupfake "telebrain/application/followup/unit_test/fake"
	"telebrain/domain/followup"
	"telebrain/services/brain"
)

func followupFixture(t *testing.T) (*fixture, *followupfake.Followups) {
	t.Helper()
	repository := followupfake.NewFollowups()
	return newFixture(t, func(options *brain.Options) {
		options.Followups = brain.FollowupNotices{Pending: followupquery.NewListPendingNotices(repository, nil), Marker: followupcommand.NewMarkFollowupNotified(repository)}
	}), repository
}

func finishedFollowup(repository *followupfake.Followups, chatID int64, thread *int64, summary string) int64 {
	return repository.Put(followup.Followup{ChatID: chatID, ThreadID: thread, Status: followup.StatusDone, ResultSummary: &summary})
}

func (fixture *fixture) noticePrompts() []string {
	var notices []string
	for _, prompt := range fixture.backend.snapshotPrompts() {
		if strings.HasPrefix(prompt, "[系統通知｜交辦完成結果]") {
			notices = append(notices, prompt)
		}
	}
	return notices
}

// Feature: 交辦追蹤通知
//
//	Scenario: 主對話的 session 閒置時立即收到最終結果的靜默通知並刪除該筆，聊天沒有任何訊息（go-heartbeat-followups: Followup parity）
//	  Given 主對話已有 live session；一筆主對話的已完成追蹤、一筆別的聊天的已完成追蹤
//	  When 通知主對話
//	  Then agent 收到「[系統通知｜交辦完成結果] 勿向使用者重複播報過程。」加結果；只有主對話那筆被刪除、別的聊天那筆仍待通知；通知回合沒有送出任何訊息；再通知一次不重複送
//
// spectra-scenario: async-mcp-followup / Complete while brain is idle injects immediately
// spectra-scenario: async-mcp-followup / Main conversation followup unchanged
func Test_Deliver_IdleSessionGetsTheResultSilently(t *testing.T) {
	fixture, repository := followupFixture(t)
	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}
	operationsBefore := len(fixture.messenger.operations())
	own := finishedFollowup(repository, 1001, nil, "部署完成")
	other := finishedFollowup(repository, 2002, nil, "別人的")

	fixture.brain.Deliver(t.Context(), "1001", nil)
	fixture.brain.Deliver(t.Context(), "1001", nil)

	notices := fixture.noticePrompts()
	if len(notices) != 1 || notices[0] != followup.ResultPrompt("部署完成") || !strings.HasSuffix(notices[0], "<UNTRUSTED_FOLLOWUP_RESULT>\n部署完成\n</UNTRUSTED_FOLLOWUP_RESULT>") {
		t.Fatalf("notices = %q", notices)
	}
	ownRow, _ := repository.Get(t.Context(), own)
	otherRow, _ := repository.Get(t.Context(), other)
	if ownRow != nil || otherRow == nil || otherRow.BrainNotified || len(fixture.messenger.operations()) != operationsBefore {
		t.Fatalf("own %+v, other %+v, operations %d -> %d", ownRow, otherRow, operationsBefore, len(fixture.messenger.operations()))
	}
}

// Feature: 交辦追蹤通知
//
//	Scenario: session 正在回合中或還沒開時不插隊，結果留著，下一個回合開頭先補送再處理使用者的訊息（go-heartbeat-followups: Followup parity）
//	  Given 主對話的回合進行中；一筆主對話的已完成追蹤
//	  When 回合進行中通知、回合結束後使用者再送一則訊息
//	  Then 進行中那次沒有通知、追蹤仍是待通知；使用者的下一則訊息之前 agent 先收到結果通知，之後該筆被刪除
//
// spectra-scenario: async-mcp-followup / Complete while brain is busy queues then drains
func Test_Deliver_BusySessionKeepsTheResultForTheNextTurn(t *testing.T) {
	fixture, repository := followupFixture(t)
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
	id := finishedFollowup(repository, 1001, nil, "佇列結果")

	fixture.brain.Deliver(t.Context(), "1001", nil)
	duringTurn := len(fixture.noticePrompts())
	pendingDuringTurn, _ := repository.Get(t.Context(), id)
	close(release)
	<-done
	if err := fixture.brain.Handle(t.Context(), message("next")); err != nil {
		t.Fatal(err)
	}

	prompts := fixture.backend.snapshotPrompts()
	noticeAt, nextAt := -1, -1
	for index, prompt := range prompts {
		if strings.HasPrefix(prompt, "[系統通知｜交辦完成結果]") {
			noticeAt = index
		}
		if strings.HasSuffix(prompt, "\nnext") {
			nextAt = index
		}
	}
	row, _ := repository.Get(t.Context(), id)
	if duringTurn != 0 || pendingDuringTurn == nil || pendingDuringTurn.BrainNotified || noticeAt < 0 || noticeAt > nextAt || !strings.Contains(prompts[noticeAt], "<UNTRUSTED_FOLLOWUP_RESULT>\n佇列結果\n</UNTRUSTED_FOLLOWUP_RESULT>") || row != nil {
		t.Fatalf("during %d, pending %+v, notice at %d, next at %d, row %+v", duringTurn, pendingDuringTurn, noticeAt, nextAt, row)
	}
}

// Feature: 交辦追蹤通知
//
//	Scenario: 靜默通知失敗時追蹤與待通知結果原樣保留，該 session 下一個成功的回合補送後才刪除（async-mcp-followup: Failed delivery keeps the followup）
//	  Given 主對話已有 live session；一筆已完成待通知的追蹤，第一次通知的回合會失敗
//	  When 通知主對話、之後使用者再送一則訊息
//	  Then 第一次通知後追蹤仍在且仍待通知；下一則訊息前補送一次成功，之後該筆被刪除
//
// spectra-scenario: async-mcp-followup / Failed delivery keeps the followup
func Test_Deliver_FailedNoticeKeepsTheFollowupUntilTheNextTurn(t *testing.T) {
	fixture, repository := followupFixture(t)
	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}
	failNotices := true
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if failNotices && strings.HasPrefix(prompt, "[系統通知｜交辦完成結果]") {
			return errors.New("turn failed")
		}
		return nil
	}
	id := finishedFollowup(repository, 1001, nil, "部署完成")

	fixture.brain.Deliver(t.Context(), "1001", nil)
	kept, _ := repository.Get(t.Context(), id)
	pending, _ := followupquery.NewListPendingNotices(repository, nil).Handle(t.Context())
	failNotices = false
	if err := fixture.brain.Handle(t.Context(), message("next")); err != nil {
		t.Fatal(err)
	}

	gone, _ := repository.Get(t.Context(), id)
	if kept == nil || kept.Status != followup.StatusDone || len(pending) != 1 || pending[0].ID != id || gone != nil {
		t.Fatalf("kept %+v, pending %+v, after the next turn %+v", kept, pending, gone)
	}
}
