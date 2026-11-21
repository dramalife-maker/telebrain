package command_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"telebrain/application/session/command"
	"telebrain/application/session/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/event"
	"telebrain/domain/session"
)

// Feature: 刪除對話 session 記錄
//
//	Scenario: 只刪指定話題的紀錄並發布 sessions；沒有紀錄也不是錯誤；儲存層失敗回傳錯誤且不發布（go-task-close-topics: Close command parity）
//	  Given 主聊天與話題 42 各有一筆紀錄
//	  When 刪除話題 42、再刪一次、儲存層失敗時再刪
//	  Then 話題 42 的紀錄消失而主聊天的還在，每次成功都發布 sessions；失敗時回傳原錯誤、不發布
func Test_DeleteSession_Handle(t *testing.T) {
	repository, publisher := fake.NewSessions(), &todofake.Publisher{}
	topic := "42"
	_ = repository.Upsert(t.Context(), session.Record{ChatID: "1001", AgentSessionID: "a", Agent: agentPointer("fake")}, time.Now())
	_ = repository.Upsert(t.Context(), session.Record{ChatID: "1001", ThreadID: &topic, AgentSessionID: "b", Agent: agentPointer("fake")}, time.Now())
	handler := command.NewDeleteSession(repository, publisher)

	firstErr := handler.Handle(t.Context(), "1001", &topic)
	secondErr := handler.Handle(t.Context(), "1001", &topic)
	gone, _ := repository.Get(t.Context(), "1001", &topic)
	kept, _ := repository.Get(t.Context(), "1001", nil)
	publishedBeforeFailure := len(publisher.Topics())
	repository.FailWith = errors.New("disk is gone")
	failure := handler.Handle(context.Background(), "1001", nil)

	if firstErr != nil || secondErr != nil || gone != nil || kept == nil {
		t.Fatalf("errors %v %v, gone %+v, kept %+v", firstErr, secondErr, gone, kept)
	}
	if topics := publisher.Topics(); publishedBeforeFailure != 2 || topics[0] != event.TopicSessions || len(topics) != 2 {
		t.Fatalf("published %v", topics)
	}
	if failure == nil || failure.Error() != "disk is gone" {
		t.Fatalf("failure = %v", failure)
	}
}
