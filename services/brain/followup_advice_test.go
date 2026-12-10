package brain_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	followupcommand "telebrain/application/followup/command"
	followupquery "telebrain/application/followup/query"
	followupfake "telebrain/application/followup/unit_test/fake"
	"telebrain/domain/agent"
	"telebrain/domain/followup"
	"telebrain/domain/inbox"
	"telebrain/domain/relay"
	"telebrain/services/brain"
)

// adviceFollowupFixture is a brain that discusses advice 7 and is told the finished followups of repository; the main
// conversation has a live session.
func adviceFollowupFixture(t *testing.T, mutate ...func(*brain.Options)) (*fixture, *discussionFake, *followupfake.Followups) {
	t.Helper()
	repository, discussion := followupfake.NewFollowups(), discussed(7)
	built := newFixture(t, func(options *brain.Options) {
		options.Advice = discussion
		options.Followups = brain.FollowupNotices{Pending: followupquery.NewListPendingNotices(repository, nil), Marker: followupcommand.NewMarkFollowupNotified(repository)}
		for _, change := range mutate {
			change(options)
		}
	})
	if err := built.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}
	return built, discussion, repository
}

func adviceResult(repository *followupfake.Followups, adviceID int64, summary string) int64 {
	return repository.Put(followup.Followup{ChatID: 1001, Status: followup.StatusDone, ResultSummary: &summary, AdviceID: &adviceID})
}

// sessionPrompts are the prompts of each session that got a followup result, the main session first.
func (fixture *fixture) sessionsGivenResults() (main, other []string) {
	fixture.backend.mutex.Lock()
	defer fixture.backend.mutex.Unlock()
	for index, opened := range fixture.backend.sessions {
		for _, prompt := range fixture.backend.perSession[opened] {
			if !strings.Contains(prompt, "UNTRUSTED_FOLLOWUP_RESULT") {
				continue
			}
			if index == 0 {
				main = append(main, prompt)
			} else {
				other = append(other, prompt)
			}
		}
	}
	return main, other
}

// Feature: followup 結果回建議討論
//
//	Scenario: 建議討論交辦的結果進該建議的討論 session，不進主對話，記入討論串後刪除（async-mcp-followup: Followups created in an advice discussion report back to that discussion）
//	  Given 建議 7 有記錄的討論 session、主對話有 live session、一筆來自建議 7 的已完成追蹤
//	  When 通知主對話
//	  Then 恢復建議 7 的 session 跑一輪靜默回合（含不可信區塊、A-7、inbox_advice_propose 與建議的回覆 thread，用該輪的 MCP 伺服器）；主對話沒有通知；討論串記下結果；追蹤刪除；聊天沒有訊息，agent 排的回覆被丟掉
//
// spectra-scenario: async-mcp-followup / Result returns to the advice discussion
func Test_Deliver_AdviceResultGoesToItsDiscussion(t *testing.T) {
	var asked []int64
	ended := 0
	fixture, discussion, repository := adviceFollowupFixture(t, func(options *brain.Options) {
		options.AdviceMCPServers = func(adviceID int64) ([]agent.MCPServer, func()) {
			asked = append(asked, adviceID)
			return []agent.MCPServer{{Name: "telebrain", Token: "turn"}}, func() { ended++ }
		}
	})
	discussion.sessions = map[int64]inbox.AdviceSession{7: {Agent: "fake", SessionID: "advice-session"}}
	fixture.adviceReplies()
	operations := len(fixture.messenger.operations())
	id := adviceResult(repository, 7, "部署完成")

	fixture.brain.Deliver(t.Context(), "1001", nil)

	main, other := fixture.sessionsGivenResults()
	if len(main) != 0 || len(other) != 1 || len(fixture.backend.resumed) != 1 || fixture.backend.resumed[0] != "advice-session" {
		t.Fatalf("main %q, advice %q, resumed %v", main, other, fixture.backend.resumed)
	}
	for _, part := range []string{"[chat_id=0 thread=advice-7]", "A-7", "inbox_advice_propose", followup.ResultPrompt("部署完成")} {
		if !strings.Contains(other[0], part) {
			t.Errorf("prompt lacks %q: %s", part, other[0])
		}
	}
	row, _ := repository.Get(t.Context(), id)
	thread := relay.AdviceThread(7)
	_, queued := fixture.relay.Pop("0", &thread)
	if row != nil || queued || len(fixture.messenger.operations()) != operations {
		t.Fatalf("row %+v, queued %v, operations %d -> %d", row, queued, operations, len(fixture.messenger.operations()))
	}
	if got := discussion.resultsOf(7); len(got) != 1 || got[0] != "followup F-1 完成：部署完成" {
		t.Fatalf("recorded %q", got)
	}
	if len(asked) != 1 || asked[0] != 7 || ended != 1 || !fixture.backend.sessions[1].closed || fixture.backend.sessions[1].options.MCPServers[0].Token != "turn" {
		t.Fatalf("servers asked %v, ended %d", asked, ended)
	}
}

// Feature: followup 結果回建議討論
//
//	Scenario: 建議已不存在時結果回主對話（async-mcp-followup: Followups created in an advice discussion report back to that discussion）
//	  Given 一筆來源建議找不到的已完成追蹤
//	  When 通知主對話
//	  Then 主對話收到結果通知，追蹤刪除
//
// spectra-scenario: async-mcp-followup / Advice deleted before completion
func Test_Deliver_ResultOfAGoneAdviceGoesToTheConversation(t *testing.T) {
	fixture, discussion, repository := adviceFollowupFixture(t)
	id := adviceResult(repository, 99, "部署完成")

	fixture.brain.Deliver(t.Context(), "1001", nil)

	main, other := fixture.sessionsGivenResults()
	row, _ := repository.Get(t.Context(), id)
	if len(main) != 1 || main[0] != followup.ResultPrompt("部署完成") || len(other) != 0 || row != nil || len(discussion.resultsOf(99)) != 0 {
		t.Fatalf("main %q, other %q, row %+v", main, other, row)
	}
}

// Feature: followup 結果回建議討論
//
//	Scenario: 建議讀不到時結果留著，哪邊都不送（async-mcp-followup: Followups created in an advice discussion report back to that discussion）
//	  Given 讀建議會失敗
//	  When 通知主對話，再送一則主對話訊息
//	  Then 沒有任何 session 收到結果；追蹤仍待交付
func Test_Deliver_UnreadableAdviceKeepsTheResult(t *testing.T) {
	fixture, discussion, repository := adviceFollowupFixture(t)
	discussion.findErr = errors.New("資料庫忙碌")
	id := adviceResult(repository, 7, "部署完成")

	fixture.brain.Deliver(t.Context(), "1001", nil)
	if err := fixture.brain.Handle(t.Context(), message("next")); err != nil {
		t.Fatal(err)
	}

	main, other := fixture.sessionsGivenResults()
	if row, _ := repository.Get(t.Context(), id); len(main) != 0 || len(other) != 0 || row == nil {
		t.Fatalf("main %q, other %q, row %+v", main, other, row)
	}
}

// Feature: followup 結果回建議討論
//
//	Scenario: 討論回合進行中不插隊，回合結束後交付（async-mcp-followup: Followups created in an advice discussion report back to that discussion）
//	  Given 建議 7 的討論回合進行中，一筆來自它的已完成追蹤
//	  When 通知主對話，之後讓回合結束
//	  Then 進行中沒有交付；回合結束後結果進建議的 session、追蹤刪除、記入討論串
//
// spectra-scenario: async-mcp-followup / Result returns to the advice discussion
func Test_Deliver_BusyDiscussionGetsTheResultAfterItsTurn(t *testing.T) {
	fixture, discussion, repository := adviceFollowupFixture(t)
	entered, release := make(chan struct{}), make(chan struct{})
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if strings.HasSuffix(prompt, "hold") {
			close(entered)
			<-release
		}
		return nil
	}
	done := make(chan struct{})
	go func() {
		_ = fixture.brain.Handle(t.Context(), replyMessage("hold"))
		close(done)
	}()
	<-entered
	id := adviceResult(repository, 7, "部署完成")

	fixture.brain.Deliver(t.Context(), "1001", nil)
	_, duringTurn := fixture.sessionsGivenResults()
	close(release)
	<-done

	main, after := fixture.sessionsGivenResults()
	row, _ := repository.Get(t.Context(), id)
	if len(duringTurn) != 0 || len(main) != 0 || len(after) != 1 || row != nil || len(discussion.resultsOf(7)) != 1 {
		t.Fatalf("during %q, main %q, after %q, row %+v", duringTurn, main, after, row)
	}
}

// Feature: followup 結果回建議討論
//
//	Scenario: 交付失敗保留，下一個討論回合開頭先補送（async-mcp-followup: Followups created in an advice discussion report back to that discussion）
//	  Given 結果回合第一次失敗
//	  When 通知主對話，之後使用者在建議上再發言
//	  Then 失敗時追蹤保留、沒有記入討論串、主對話沒收到；下一輪在使用者訊息之前先收到結果，之後刪除並記錄一次
//
// spectra-scenario: async-mcp-followup / Result returns to the advice discussion
func Test_Deliver_FailedAdviceDeliveryIsRetriedBeforeTheNextTurn(t *testing.T) {
	fixture, discussion, repository := adviceFollowupFixture(t)
	failures := 1
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if strings.Contains(prompt, "UNTRUSTED_FOLLOWUP_RESULT") && failures > 0 {
			failures--
			return errors.New("agent 壞了")
		}
		return nil
	}
	id := adviceResult(repository, 7, "部署完成")

	fixture.brain.Deliver(t.Context(), "1001", nil)
	kept, _ := repository.Get(t.Context(), id)
	recorded := len(discussion.resultsOf(7))
	if err := fixture.brain.Handle(t.Context(), replyMessage("進度呢")); err != nil {
		t.Fatal(err)
	}

	main, other := fixture.sessionsGivenResults()
	row, _ := repository.Get(t.Context(), id)
	if kept == nil || recorded != 0 || len(main) != 0 || len(other) != 2 || row != nil || len(discussion.resultsOf(7)) != 1 {
		t.Fatalf("kept %+v, recorded %d, main %q, other %q, row %+v", kept, recorded, main, other, row)
	}
	prompts := fixture.backend.snapshotPrompts()
	if last := prompts[len(prompts)-1]; !strings.HasSuffix(last, "進度呢") {
		t.Fatalf("the result was not given before the message: %q", prompts)
	}
}
