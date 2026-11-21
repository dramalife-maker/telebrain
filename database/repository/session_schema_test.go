package repository

import (
	"testing"
	"time"

	"telebrain/domain/session"
)

// Feature: 對話 session 持久化
//
//	Scenario: 識別欄位以整數儲存、讀回仍是十進位文字（go-sessions-schema: Session identifiers are stored as integers）
//	  Given 群組 chat -1002346896729 的話題 1348 與 chat 975702961 的主聊天
//	  When 寫入後讀取原始欄位型別並以儲存庫讀回
//	  Then chat_id 與 thread_id 是 integer、主聊天的 thread_id 是 NULL，儲存庫回傳 "-1002346896729"、"1348" 與 nil
func Test_SessionRepository_StoresIdentifiersAsIntegers(t *testing.T) {
	ctx, repository := newSessionFixture(t)
	topic := "1348"
	_ = repository.Upsert(ctx, session.Record{ChatID: "-1002346896729", ThreadID: &topic, AgentSessionID: "a", Agent: stringPointer("claude-code")}, time.Now())
	_ = repository.Upsert(ctx, session.Record{ChatID: "975702961", AgentSessionID: "b", Agent: stringPointer("claude-code")}, time.Now())

	var types []struct{ Chat, Thread string }
	rawErr := repository.db.WithContext(ctx).Raw("SELECT typeof(chat_id) AS chat, typeof(thread_id) AS thread FROM sessions ORDER BY chat_id").Scan(&types).Error
	group, getErr := repository.Get(ctx, "-1002346896729", &topic)
	main, mainErr := repository.Get(ctx, "975702961", nil)

	if rawErr != nil || len(types) != 2 || types[0] != (struct{ Chat, Thread string }{"integer", "integer"}) || types[1] != (struct{ Chat, Thread string }{"integer", "null"}) {
		t.Fatalf("types = %+v err = %v", types, rawErr)
	}
	if getErr != nil || group == nil || group.ChatID != "-1002346896729" || group.ThreadID == nil || *group.ThreadID != "1348" {
		t.Fatalf("group = %+v err = %v", group, getErr)
	}
	if mainErr != nil || main == nil || main.ThreadID != nil {
		t.Fatalf("main = %+v err = %v", main, mainErr)
	}
}

// Feature: 對話 session 持久化
//
//	Scenario: 不是十進位整數的識別欄位被拒絕且不寫入（go-sessions-schema: Session identifiers are stored as integers）
//	  Given 空的 sessions 表
//	  When 以 chat id "abc"、thread id "x1" 寫入、讀取與寫摘要
//	  Then 每個操作都回錯誤，表中沒有任何列
func Test_SessionRepository_RejectsNonNumericIdentifiers(t *testing.T) {
	ctx, repository := newSessionFixture(t)
	badThread := "x1"

	upsertChat := repository.Upsert(ctx, session.Record{ChatID: "abc", AgentSessionID: "a", Agent: stringPointer("claude-code")}, time.Now())
	upsertThread := repository.Upsert(ctx, session.Record{ChatID: "1", ThreadID: &badThread, AgentSessionID: "a", Agent: stringPointer("claude-code")}, time.Now())
	_, getErr := repository.Get(ctx, "abc", nil)
	summaryErr := repository.SetSummary(ctx, "abc", nil, "s", time.Now())

	var count int64
	_ = repository.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM sessions").Scan(&count).Error
	if upsertChat == nil || upsertThread == nil || getErr == nil || summaryErr == nil || count != 0 {
		t.Fatalf("errors: %v %v %v %v, rows: %d", upsertChat, upsertThread, getErr, summaryErr, count)
	}
}

// Feature: 對話 session 持久化
//
//	Scenario: 同一個對話永遠只有一列，主聊天也不例外（go-sessions-schema: One main-chat session per chat）
//	  Given chat 1001 的主聊天與話題 42 各寫入兩次
//	  When 直接再插入第二列主聊天
//	  Then 資料庫拒絕；儲存庫的重複寫入各只剩一列，且是最後一次寫入的 session id
func Test_SessionRepository_OneRowPerConversation(t *testing.T) {
	ctx, repository := newSessionFixture(t)
	topic := "42"
	for _, id := range []string{"first", "second"} {
		_ = repository.Upsert(ctx, session.Record{ChatID: "1001", AgentSessionID: id, Agent: stringPointer("claude-code")}, time.Now())
		_ = repository.Upsert(ctx, session.Record{ChatID: "1001", ThreadID: &topic, AgentSessionID: id, Agent: stringPointer("claude-code")}, time.Now())
	}

	duplicate := repository.db.WithContext(ctx).Exec("INSERT INTO sessions (chat_id, thread_id, agent_session_id) VALUES (1001, NULL, 'x')").Error
	main, _ := repository.Get(ctx, "1001", nil)
	var count int64
	_ = repository.db.WithContext(ctx).Raw("SELECT COUNT(*) FROM sessions").Scan(&count).Error

	if duplicate == nil || count != 2 || main == nil || main.AgentSessionID != "second" {
		t.Fatalf("duplicate err = %v, rows = %d, main = %+v", duplicate, count, main)
	}
}

// Feature: 對話 session 持久化
//
//	Scenario: agent 被刪除後 session 仍在、agent 變 NULL，不存在的 agent 被外鍵拒絕（go-sessions-schema: Session agent is a nullable reference to a configured agent）
//	  Given 參照 agent other 且有摘要的 session
//	  When 寫入參照不存在 agent 的 session，再刪除 agent other 後讀取與列出
//	  Then 前者回錯誤；後者的 session 與摘要仍在、Agent 為 nil
func Test_SessionRepository_AgentReference(t *testing.T) {
	ctx, repository := newSessionFixture(t)
	_ = repository.Upsert(ctx, session.Record{ChatID: "1001", AgentSessionID: "a", Agent: stringPointer("other")}, time.Now())
	_ = repository.SetSummary(ctx, "1001", nil, "上次在談報價", time.Now())

	unknown := repository.Upsert(ctx, session.Record{ChatID: "1002", AgentSessionID: "b", Agent: stringPointer("ghost")}, time.Now())
	deleteErr := repository.db.WithContext(ctx).Exec("DELETE FROM agents WHERE name = 'other'").Error
	record, getErr := repository.Get(ctx, "1001", nil)
	listed, listErr := repository.List(ctx)

	if unknown == nil || deleteErr != nil {
		t.Fatalf("unknown agent err = %v, delete err = %v", unknown, deleteErr)
	}
	if getErr != nil || record == nil || record.Agent != nil || record.Summary == nil || *record.Summary != "上次在談報價" || record.AgentSessionID != "a" {
		t.Fatalf("record = %+v err = %v", record, getErr)
	}
	if listErr != nil || len(listed) != 1 || listed[0].Agent != nil {
		t.Fatalf("listed = %+v err = %v", listed, listErr)
	}
}
