package repository

import (
	"testing"
	"time"

	"telebrain/domain/session"
)

// Feature: 對話 session 持久化
//
//	Scenario: 刪除話題的紀錄不影響主聊天與其他話題，沒有紀錄也不是錯誤（go-task-close-topics: Close command parity）
//	  Given chat 1001 的主聊天、話題 42 與話題 43 各一筆紀錄
//	  When 刪除話題 42、再刪一次，並以壞的 chat id 刪除
//	  Then 話題 42 的紀錄消失，主聊天與話題 43 的還在；第二次刪除沒有錯誤；壞 id 回錯誤
func Test_SessionRepository_Delete(t *testing.T) {
	ctx, repository := newSessionFixture(t)
	topic42, topic43 := "42", "43"
	for _, threadID := range []*string{nil, &topic42, &topic43} {
		if err := repository.Upsert(ctx, session.Record{ChatID: "1001", ThreadID: threadID, AgentSessionID: "acp", Agent: stringPointer("claude-code")}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	firstErr := repository.Delete(ctx, "1001", &topic42)
	secondErr := repository.Delete(ctx, "1001", &topic42)
	badErr := repository.Delete(ctx, "abc", nil)

	gone, _ := repository.Get(ctx, "1001", &topic42)
	main, _ := repository.Get(ctx, "1001", nil)
	other, _ := repository.Get(ctx, "1001", &topic43)
	if firstErr != nil || secondErr != nil || gone != nil || main == nil || other == nil || badErr == nil {
		t.Fatalf("errors %v %v %v, gone %+v, main %+v, other %+v", firstErr, secondErr, badErr, gone, main, other)
	}
}

// Feature: 對話 session 持久化
//
//	Scenario: 刪除整個聊天室的紀錄
//	  Given chat 1001 的主聊天與話題 42，chat 1002 的主聊天
//	  When 刪除 chat 1001
//	  Then 只剩 chat 1002 的紀錄
func Test_SessionRepository_DeleteChat(t *testing.T) {
	ctx, repository := newSessionFixture(t)
	topic := "42"
	for _, record := range []session.Record{{ChatID: "1001"}, {ChatID: "1001", ThreadID: &topic}, {ChatID: "1002"}} {
		record.AgentSessionID, record.Agent = "acp", stringPointer("claude-code")
		if err := repository.Upsert(ctx, record, time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	err := repository.DeleteChat(ctx, "1001")

	left, listErr := repository.List(ctx)
	if err != nil || listErr != nil || len(left) != 1 || left[0].ChatID != "1002" {
		t.Fatalf("%v %v left %+v", err, listErr, left)
	}
}
