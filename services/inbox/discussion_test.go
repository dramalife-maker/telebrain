package inbox_test

import (
	"context"
	"testing"
	"time"

	"telebrain/domain/chat"
	domain "telebrain/domain/inbox"
	"telebrain/services/inbox"
	"telebrain/services/telegram"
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
	if committed, err := fixture.repository.CommitReevalResolved(t.Context(), open.ID, domain.AdviceState{}, resolvedAt, 99, nil); err != nil || !committed {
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

// blockingChat holds SendInlineKeyboard until released, so a test decides when a notice is "in flight".
type blockingChat struct {
	*adviceChat
	entered chan struct{}
	release chan struct{}
}

func (chat *blockingChat) SendInlineKeyboardHTML(ctx context.Context, chatID int64, threadID *int64, text string, keyboard telegram.InlineKeyboardMarkup) (int64, error) {
	close(chat.entered)
	<-chat.release
	return chat.adviceChat.SendInlineKeyboardHTML(ctx, chatID, threadID, text, keyboard)
}

// Feature: 建議討論
//
//	Scenario: 使用者在通知送出、送達還沒記錄之前就回覆時，回覆等送達記錄完才找建議，不會漏掉（go-inbox-advice-thread: Discussion messages are recorded once）
//	  Given 通知已送到 Telegram 但送達尚未記錄（送出被卡住）
//	  When 此時使用者回覆那則通知，再放行送出
//	  Then 回覆在送達記錄之後才解析：找得到建議，且建議已是 sent
func Test_Discussion_ReplyWaitsForTheDeliveryInFlight(t *testing.T) {
	fixture := newAdviceFixture(t)
	chat := &blockingChat{adviceChat: fixture.chat, entered: make(chan struct{}), release: make(chan struct{})}
	fixture.runner.Attach(chat)
	fixture.capture(t, domain.In, 500, 30, "@alice 請確認活動名單範圍")
	discussion := &inbox.Discussion{Repo: fixture.repository, Delivery: fixture.runner, Now: func() time.Time { return fixture.now }}
	ticked := make(chan struct{})
	go func() {
		_, _ = fixture.runner.Tick(t.Context(), fixture.config)
		close(ticked)
	}()
	select {
	case <-chat.entered:
	case <-time.After(30 * time.Second):
		t.Fatal("the notice was never sent")
	}
	type outcome struct {
		advice domain.AdviceBatch
		found  bool
	}
	resolved := make(chan outcome, 1)
	go func() {
		advice, found := discussion.Resolve(t.Context(), replyTo("901", nil, "5000", "補一句"))
		resolved <- outcome{advice, found}
	}()
	select {
	case early := <-resolved:
		t.Fatalf("the reply was resolved before the delivery was recorded: %+v", early)
	case <-time.After(200 * time.Millisecond):
	}

	close(chat.release)
	got := <-resolved
	<-ticked

	if !got.found || got.advice.Status != domain.AdviceSent {
		t.Fatalf("found %v, advice %+v", got.found, got.advice)
	}
}

// Feature: 建議討論
//
//	Scenario: followup 結果記在建議的討論串；找不到的建議回報沒有（async-mcp-followup: Followups created in an advice discussion report back to that discussion）
//	  Given 一張已送出的建議
//	  When 以編號找它與不存在的 999，並記下一則 followup 結果
//	  Then 只找得到前者；討論串多一則 brain／console 訊息，掛在主場聊天、沒有 Telegram 訊息編號
//
// spectra-scenario: async-mcp-followup / Result returns to the advice discussion
func Test_Discussion_KeepsAFollowupResult(t *testing.T) {
	fixture := newAdviceFixture(t)
	advice := fixture.delivered(t)
	discussion := &inbox.Discussion{Repo: fixture.repository, Now: func() time.Time { return fixture.now }}

	found, isFound, err := discussion.Find(t.Context(), advice.ID)
	_, isMissing, missingErr := discussion.Find(t.Context(), 999)
	discussion.RecordFollowup(t.Context(), found, "followup F-4 完成：好了")

	messages, listErr := fixture.repository.ListDiscussion(t.Context(), advice.ID)
	if err != nil || missingErr != nil || listErr != nil || !isFound || isMissing || found.ID != advice.ID || len(messages) != 1 {
		t.Fatalf("found %v %v (%v), missing %v (%v), messages %+v", isFound, found.ID, err, isMissing, missingErr, messages)
	}
	got := messages[0]
	if got.Role != "brain" || got.Via != "console" || got.Text != "followup F-4 完成：好了" || got.ChatID != found.HomeChatID || got.TelegramMessageID != nil {
		t.Fatalf("message = %+v", got)
	}
}
