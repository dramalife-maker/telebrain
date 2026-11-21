package brain_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

const expiredAfter = 7 * time.Hour

// Feature: 大腦 session 壽命
//
//	Scenario: 主聊天到期時先摘要再替換（go-agent-switch-notify: TTL summary parity）
//	  Given 重置時數 6 小時的主聊天 session，agent 以「上次在談報價」回應摘要請求
//	  When 7 小時後送出下一則訊息
//	  Then 舊 session 最後收到摘要請求且之後才被關閉、摘要存入、摘要沒有送到 Telegram；替換的 session 以記錄的 id 恢復
func Test_Brain_Handle_ExpiredMainChat_SummarizesBeforeReplacing(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.answerSummary("上次在談報價")
	_ = fixture.brain.Handle(t.Context(), message("一"))
	fixture.now = fixture.now.Add(expiredAfter)

	_ = fixture.brain.Handle(t.Context(), message("二"))

	old := promptsOf(fixture, 0)
	if !strings.HasPrefix(old[len(old)-1], summaryRequestMarker) || !fixture.backend.sessions[0].closed {
		t.Fatalf("old session: prompts %q closed %v", old, fixture.backend.sessions[0].closed)
	}
	if got := fixture.storedSummary(t, nil); got != "上次在談報價" {
		t.Fatalf("stored summary = %q", got)
	}
	for _, operation := range fixture.messenger.operations() {
		if strings.Contains(operation.text, "上次在談報價") {
			t.Fatalf("the summary was delivered: %+v", operation)
		}
	}
	if len(fixture.backend.resumed) != 1 || fixture.backend.resumed[0] != "acp-1" {
		t.Fatalf("resumed = %v", fixture.backend.resumed)
	}
}

// Feature: 大腦 session 壽命
//
//	Scenario: 到期後恢復失敗開新 session 時，新 session 收到剛存的摘要（go-agent-switch-notify: TTL summary parity）
//	  Given 重置時數 6 小時的主聊天 session、恢復一律失敗、agent 以「上次在談報價」回應摘要請求
//	  When 7 小時後送出下一則訊息
//	  Then 開了新 session，它的介紹依序有開場說明與延續摘要
func Test_Brain_Handle_ExpiredMainChat_NewSessionReceivesSummary(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.answerSummary("上次在談報價")
	_ = fixture.brain.Handle(t.Context(), message("一"))
	fixture.backend.resumeErr = errors.New("gone")
	fixture.now = fixture.now.Add(expiredAfter)

	_ = fixture.brain.Handle(t.Context(), message("二"))

	fresh := promptsOf(fixture, 1)
	if len(fixture.backend.sessions) != 2 || len(fresh) < 2 || !strings.Contains(fresh[0], "你是 telebrain 的協調者") || fresh[1] != summaryInjection+"上次在談報價" {
		t.Fatalf("sessions %d, new session prompts %q", len(fixture.backend.sessions), fresh)
	}
}

// Feature: 大腦 session 壽命
//
//	Scenario: 話題到期時不摘要、舊摘要不變（go-agent-switch-notify: TTL summary parity）
//	  Given 已存摘要「舊摘要」的話題 11 session，agent 會回應摘要請求
//	  When 7 小時後在該話題送出下一則訊息
//	  Then 舊 session 沒有收到摘要請求，已被關閉，儲存的摘要仍是「舊摘要」
func Test_Brain_Handle_ExpiredTopic_DoesNotSummarize(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.answerSummary("不該出現的摘要")
	topic := "11"
	_ = fixture.brain.Handle(t.Context(), chatMessage("一", &topic))
	_ = fixture.sessions.SetSummary(t.Context(), "1001", &topic, "舊摘要", fixture.now)
	fixture.now = fixture.now.Add(expiredAfter)

	_ = fixture.brain.Handle(t.Context(), chatMessage("二", &topic))

	if strings.Contains(strings.Join(promptsOf(fixture, 0), "\n"), summaryRequestMarker) || !fixture.backend.sessions[0].closed {
		t.Fatalf("old session: prompts %q closed %v", promptsOf(fixture, 0), fixture.backend.sessions[0].closed)
	}
	if got := fixture.storedSummary(t, &topic); got != "舊摘要" {
		t.Fatalf("stored summary = %q", got)
	}
}

// Feature: 大腦 session 壽命
//
//	Scenario: 摘要失敗不擋替換也不清掉舊摘要（go-agent-switch-notify: TTL summary parity）
//	  Given 已存摘要「舊摘要」的主聊天 session，摘要請求失敗
//	  When 7 小時後送出下一則訊息
//	  Then 舊 session 仍被關閉並替換，訊息照常處理，儲存的摘要仍是「舊摘要」
func Test_Brain_Handle_ExpiredMainChat_FailedSummaryStillReplaces(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if strings.HasPrefix(prompt, summaryRequestMarker) {
			return errors.New("summary failed")
		}
		return nil
	}
	_ = fixture.brain.Handle(t.Context(), message("一"))
	_ = fixture.sessions.SetSummary(t.Context(), "1001", nil, "舊摘要", fixture.now)
	fixture.now = fixture.now.Add(expiredAfter)

	err := fixture.brain.Handle(t.Context(), message("二"))

	if err != nil || !fixture.backend.sessions[0].closed || len(fixture.backend.sessions) != 2 {
		t.Fatalf("err %v, closed %v, sessions %d", err, fixture.backend.sessions[0].closed, len(fixture.backend.sessions))
	}
	if got := fixture.storedSummary(t, nil); got != "舊摘要" {
		t.Fatalf("stored summary = %q", got)
	}
}
