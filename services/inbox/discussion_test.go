package inbox_test

import (
	"testing"
	"time"

	"telebrain/domain/chat"
	"telebrain/services/inbox"
)

func replyTo(id string, thread *string, messageID, text string) chat.IncomingMessage {
	return chat.IncomingMessage{ConversationID: "1001", MessageID: messageID, SenderID: "7", Text: text, ThreadID: thread, ReplyToMessageID: &id}
}

// Feature: 建議討論
//
//	Scenario: 回覆建議通知的訊息屬於該建議；同一個 Telegram update 重送只記一次；回覆討論裡的訊息也屬於該建議，不看話題（go-inbox-advice-thread: Discussion messages are recorded once）
//	  Given 通知訊息為 901 的已送出建議（主場 chat 1001）
//	  When 使用者回覆通知（訊息 5000，話題 9）兩次，再以另一話題回覆那則訊息 5000，大腦回覆（訊息 5001）
//	  Then 三次都找到該建議；討論裡 5000 只有一則 user／telegram，帶話題 9；第二則使用者訊息 5002 也記錄；5001 記為 brain／telegram
func Test_Discussion_RecordsAReplyOnce(t *testing.T) {
	fixture := newAdviceFixture(t)
	advice := fixture.delivered(t)
	discussion := &inbox.Discussion{Repo: fixture.repository, Now: func() time.Time { return fixture.now }}
	thread := "9"
	notice := "901"

	first, foundFirst := discussion.Resolve(t.Context(), replyTo(notice, &thread, "5000", "補一句：週五"))
	_, foundAgain := discussion.Resolve(t.Context(), replyTo(notice, &thread, "5000", "補一句：週五"))
	other := "77"
	_, foundNested := discussion.Resolve(t.Context(), replyTo("5000", &other, "5002", "再補一句"))
	reply := int64(5001)
	discussion.RecordReply(t.Context(), advice.ID, "討論回覆", "1001", &thread, &reply)

	messages, err := fixture.repository.ListDiscussion(t.Context(), advice.ID)
	if !foundFirst || !foundAgain || !foundNested || first.ID != advice.ID || err != nil || len(messages) != 3 {
		t.Fatalf("found %v %v %v, advice %d, messages %+v (%v)", foundFirst, foundAgain, foundNested, first.ID, messages, err)
	}
	if messages[0].Role != "user" || messages[0].Via != "telegram" || *messages[0].TelegramMessageID != 5000 || messages[0].ThreadID == nil || *messages[0].ThreadID != 9 ||
		messages[1].Text != "再補一句" || messages[2].Role != "brain" || *messages[2].TelegramMessageID != 5001 {
		t.Fatalf("messages = %+v", messages)
	}
}

// Feature: 建議討論
//
//	Scenario: 回覆別的訊息、回覆已結案的建議、回覆的目標不是數字都不是討論，也不記錄（go-inbox-advice-thread: Advice discussion parity）
//	  Given 一個已送出的建議與一個已結案的建議
//	  When 回覆不相干的訊息、回覆已結案建議的通知、回覆目標不是數字、沒有回覆目標
//	  Then 都找不到建議；沒有任何討論訊息被記錄
func Test_Discussion_IgnoresOtherReplies(t *testing.T) {
	fixture := newAdviceFixture(t)
	open := fixture.delivered(t)
	discussion := &inbox.Discussion{Repo: fixture.repository, Now: func() time.Time { return fixture.now }}
	resolvedAt := fixture.now
	if committed, err := fixture.repository.CommitReevalResolved(t.Context(), open.ID, resolvedAt, 99, nil); err != nil || !committed {
		t.Fatalf("resolve: %v %v", committed, err)
	}
	plain := chat.IncomingMessage{ConversationID: "1001", MessageID: "5", Text: "hi"}

	_, unrelated := discussion.Resolve(t.Context(), replyTo("123", nil, "6", "x"))
	_, closed := discussion.Resolve(t.Context(), replyTo("901", nil, "7", "x"))
	_, notNumber := discussion.Resolve(t.Context(), replyTo("abc", nil, "8", "x"))
	_, none := discussion.Resolve(t.Context(), plain)

	messages, _ := fixture.repository.ListDiscussion(t.Context(), open.ID)
	if unrelated || closed || notNumber || none || len(messages) != 0 {
		t.Fatalf("found %v %v %v %v, messages %+v", unrelated, closed, notNumber, none, messages)
	}
}
