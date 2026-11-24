package repository

import (
	"testing"
)

// Feature: 收件匣待辦去重
//
//	Scenario: 以來源 (chat, thread, message) 找出已存在的收件匣待辦：Rust 寫的 source JSON（key 順序 chat_id、thread_id、message_id，也可能是別的順序）、Go 寫的、topic 與非 topic 各自分開、不是 JSON 或別種來源不算，回傳最舊的一筆（go-inbox-todo-destination: Sinks are idempotent and do not leak the token）
//	  Given 數筆待辦：Rust 格式（thread null）、topic 內（thread "42"）、key 順序顛倒、壞掉的 source、別種來源類型
//	  When 依來源查詢
//	  Then 找得到對應的最舊一筆；thread 不同、message 不同、壞 JSON、別種來源都找不到
func Test_FindInboxTodo(t *testing.T) {
	ctx, db, _ := candidateDatabase(t)
	repository := NewTodoRepository(db)
	insert := `INSERT INTO todos (id, title, content, source_type, source) VALUES (?, 't', 'c', ?, ?)`
	rows := []struct {
		id         int
		sourceType any
		source     any
	}{
		{1, "inbox_candidate", `{"chat_id":963036029,"thread_id":null,"message_id":1274168}`},
		{2, "inbox_candidate", `{"chat_id":-100777,"thread_id":"42","message_id":9001}`},
		{3, "inbox_candidate", `{"message_id":9001,"thread_id":"42","chat_id":-100777}`},
		{4, "inbox_candidate", `not json at all`},
		{5, "chat", `{"chat_id":111,"thread_id":null,"message_id":5}`},
		{6, "inbox_candidate", nil},
		{7, nil, nil},
	}
	for _, row := range rows {
		if err := db.WithContext(ctx).Exec(insert, row.id, row.sourceType, row.source).Error; err != nil {
			t.Fatal(err)
		}
	}
	thread := "42"
	otherThread := "7"

	plainID, plainFound, plainErr := repository.FindInboxTodo(ctx, 963036029, nil, 1274168)
	topicID, topicFound, topicErr := repository.FindInboxTodo(ctx, -100777, &thread, 9001)
	_, wrongThread, _ := repository.FindInboxTodo(ctx, -100777, &otherThread, 9001)
	_, topicAsPlain, _ := repository.FindInboxTodo(ctx, -100777, nil, 9001)
	_, wrongMessage, _ := repository.FindInboxTodo(ctx, -100777, &thread, 9002)
	_, otherType, otherTypeErr := repository.FindInboxTodo(ctx, 111, nil, 5)

	if plainErr != nil || !plainFound || plainID != 1 || topicErr != nil || !topicFound || topicID != 2 {
		t.Fatalf("plain %d %v %v, topic %d %v %v", plainID, plainFound, plainErr, topicID, topicFound, topicErr)
	}
	if wrongThread || topicAsPlain || wrongMessage || otherType || otherTypeErr != nil {
		t.Fatalf("wrong thread %v, topic as plain %v, wrong message %v, other source type %v (%v)", wrongThread, topicAsPlain, wrongMessage, otherType, otherTypeErr)
	}
}
