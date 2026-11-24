package brain_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"telebrain/domain/agent"
	"telebrain/domain/heartbeat"
)

func heartbeatFixture(t *testing.T) *fixture {
	t.Helper()
	return newFixture(t, nil)
}

func (fixture *fixture) streamOnHeartbeat(reply string) {
	fixture.backend.script = func(_ context.Context, active *fakeSession, prompt string) error {
		if strings.Contains(prompt, "[heartbeat]") {
			active.options.OnEvent(agent.Event{Kind: agent.EventText, Text: reply})
		}
		return nil
	}
}

// Feature: 心跳回合
//
//	Scenario: 心跳回合用主對話的 session、不送佔位訊息；HEARTBEAT_OK 與沒有回覆都靜默，實質回覆送到主對話（go-heartbeat-followups: Heartbeat parity）
//	  Given 主對話，agent 在心跳 prompt 串流出文字
//	  When 依序跑心跳：HEARTBEAT_OK、HEARTBEAT_OK 加 300 字、實質回覆、沒有任何輸出
//	  Then 前兩個 Silent、沒有任何訊息；第三個 Delivered，主對話收到原文一則，沒有佔位訊息「…」；第四個 Silent；全程只開一個 session
func Test_RunHeartbeat_SilentRepliesAndDelivery(t *testing.T) {
	fixture := heartbeatFixture(t)

	fixture.streamOnHeartbeat("HEARTBEAT_OK")
	silent := fixture.brain.RunHeartbeat(t.Context(), "[heartbeat] 清單")
	fixture.streamOnHeartbeat("HEARTBEAT_OK" + strings.Repeat("字", 300))
	stillSilent := fixture.brain.RunHeartbeat(t.Context(), "[heartbeat] 清單")
	sentBefore := len(fixture.messenger.operations())
	fixture.streamOnHeartbeat("部署失敗，請查看")
	delivered := fixture.brain.RunHeartbeat(t.Context(), "[heartbeat] 清單")
	fixture.streamOnHeartbeat("")
	nothing := fixture.brain.RunHeartbeat(t.Context(), "[heartbeat] 清單")

	operations := fixture.messenger.operations()
	if silent != heartbeat.Silent || stillSilent != heartbeat.Silent || sentBefore != 0 || delivered != heartbeat.Delivered || nothing != heartbeat.Silent {
		t.Fatalf("outcomes %v %v %v %v, operations before %d", silent, stillSilent, delivered, nothing, sentBefore)
	}
	if len(operations) != 1 || operations[0].kind != "send" || operations[0].text != "部署失敗，請查看" || operations[0].chatID != "1001" {
		t.Fatalf("operations = %+v", operations)
	}
	if fixture.backend.opened != 1 {
		t.Fatalf("sessions opened = %d", fixture.backend.opened)
	}
}

// Feature: 心跳回合
//
//	Scenario: 主對話正在回答訊息時略過心跳，不碰 agent；agent 出錯只記 log、不送訊息（go-heartbeat-followups: Heartbeat parity）
//	  Given 主對話的 session 正在回合中；另一次 agent 在心跳 prompt 失敗
//	  When 回合進行中跑心跳；回合結束後跑會失敗的心跳
//	  Then 前者 Busy，agent 沒收到心跳 prompt；後者 Failed，沒有任何訊息送出
func Test_RunHeartbeat_BusyAndFailure(t *testing.T) {
	fixture := heartbeatFixture(t)
	entered, release := make(chan struct{}), make(chan struct{})
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		switch {
		case strings.HasSuffix(prompt, "\nhold"):
			close(entered)
			<-release
		case strings.Contains(prompt, "[heartbeat]"):
			return errors.New("heartbeat boom")
		}
		return nil
	}
	done := make(chan struct{})
	go func() {
		_ = fixture.brain.Handle(t.Context(), message("hold"))
		close(done)
	}()
	<-entered

	busy := fixture.brain.RunHeartbeat(t.Context(), "[heartbeat] 清單")
	close(release)
	<-done
	operationsBeforeFailure := len(fixture.messenger.operations())
	failed := fixture.brain.RunHeartbeat(t.Context(), "[heartbeat] 清單")

	if busy != heartbeat.Busy || failed != heartbeat.Failed || len(fixture.messenger.operations()) != operationsBeforeFailure {
		t.Fatalf("busy %v, failed %v, operations %d then %d", busy, failed, operationsBeforeFailure, len(fixture.messenger.operations()))
	}
	heartbeatPrompts := 0
	for _, prompt := range fixture.backend.snapshotPrompts() {
		if strings.Contains(prompt, "[heartbeat]") {
			heartbeatPrompts++
		}
	}
	if heartbeatPrompts != 1 {
		t.Fatalf("heartbeat prompts = %d, want only the one of the failed turn", heartbeatPrompts)
	}
}
