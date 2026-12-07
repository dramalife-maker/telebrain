package brain_test

import (
	"context"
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
//	Scenario: 主對話的 session 閒置時立即收到最終結果的靜默通知，記為已通知，聊天沒有任何訊息（go-heartbeat-followups: Followup parity）
//	  Given 主對話已有 live session；一筆主對話的已完成追蹤、一筆別的聊天的已完成追蹤
//	  When 通知主對話
//	  Then agent 收到「[系統通知｜交辦完成結果] 勿向使用者重複播報過程。」加結果；只有主對話那筆被標為已通知；通知回合沒有送出任何訊息；再通知一次不重複送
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
	if !ownRow.BrainNotified || otherRow.BrainNotified || len(fixture.messenger.operations()) != operationsBefore {
		t.Fatalf("own %+v, other %+v, operations %d -> %d", ownRow, otherRow, operationsBefore, len(fixture.messenger.operations()))
	}
}

// Feature: 交辦追蹤通知
//
//	Scenario: session 正在回合中或還沒開時不插隊，結果留著，下一個回合開頭先補送再處理使用者的訊息（go-heartbeat-followups: Followup parity）
//	  Given 主對話的回合進行中；一筆主對話的已完成追蹤
//	  When 回合進行中通知、回合結束後使用者再送一則訊息
//	  Then 進行中那次沒有通知、追蹤仍是待通知；使用者的下一則訊息之前 agent 先收到結果通知，之後該筆標為已通知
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
	if duringTurn != 0 || pendingDuringTurn.BrainNotified || noticeAt < 0 || noticeAt > nextAt || !strings.Contains(prompts[noticeAt], "<UNTRUSTED_FOLLOWUP_RESULT>\n佇列結果\n</UNTRUSTED_FOLLOWUP_RESULT>") || !row.BrainNotified {
		t.Fatalf("during %d, pending %+v, notice at %d, next at %d, row %+v", duringTurn, pendingDuringTurn, noticeAt, nextAt, row)
	}
}
