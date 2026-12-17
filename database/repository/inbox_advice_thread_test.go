package repository

import (
	"testing"

	"telebrain/domain/inbox"
)

func discussion(adviceID int64, role, text, via string, chat int64, thread *int64, telegram *int64) inbox.AdviceDiscussionMessage {
	return inbox.AdviceDiscussionMessage{AdviceID: adviceID, Role: role, Text: text, Via: via, ChatID: chat, ThreadID: thread, TelegramMessageID: telegram}
}

// Feature: 建議討論訊息
//
//	Scenario: 同一則 Telegram 訊息只記一次，不看話題；沒有 Telegram 訊息 id 的訊息每則都記（go-inbox-advice-thread: Discussion messages are recorded once）
//	  Given 一則已記錄的討論回覆（chat 1001、Telegram 訊息 5000、話題 9）
//	  When 同一個 update 重送（同 chat、同訊息 id，話題為空或不同），再記兩則沒有訊息 id 的
//	  Then 重送都回報未記錄；只有一筆帶 5000 的列；沒有訊息 id 的兩則都記錄
func Test_InboxAdviceRepository_DiscussionMessageIsRecordedOnce(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)
	id := sentBatch(ctx, t, repository, 1, 900)
	tg := int64Pointer(5000)

	first, err := repository.RecordDiscussionMessage(ctx, discussion(id, "user", "補一句", "telegram", 1001, int64Pointer(9), tg), adviceNow)
	again, againErr := repository.RecordDiscussionMessage(ctx, discussion(id, "user", "補一句", "telegram", 1001, int64Pointer(9), tg), adviceNow)
	otherThread, otherErr := repository.RecordDiscussionMessage(ctx, discussion(id, "user", "補一句", "telegram", 1001, nil, tg), adviceNow)
	_, _ = repository.RecordDiscussionMessage(ctx, discussion(id, "brain", "失敗一", "telegram", 1001, nil, nil), adviceNow)
	_, _ = repository.RecordDiscussionMessage(ctx, discussion(id, "brain", "失敗二", "telegram", 1001, nil, nil), adviceNow)

	messages, listErr := repository.ListDiscussion(ctx, id)
	if !first || again || otherThread || err != nil || againErr != nil || otherErr != nil || listErr != nil || len(messages) != 3 {
		t.Fatalf("recorded %v %v %v, errors %v %v %v %v, messages %+v", first, again, otherThread, err, againErr, otherErr, listErr, messages)
	}
	if messages[0].Text != "補一句" || messages[1].Text != "失敗一" || messages[2].Text != "失敗二" || messages[0].ID >= messages[1].ID {
		t.Fatalf("order = %+v", messages)
	}
}

// Feature: 建議討論訊息
//
//	Scenario: 回覆目標先比對建議的主場通知，再比對討論訊息，只用 chat 與 Telegram 訊息 id，不看話題（go-inbox-advice-thread: Discussion messages are recorded once）
//	  Given 通知訊息 900 的建議，及一則記在話題 9 的討論訊息 5000
//	  When 以 chat 1001 查 900、5000（話題任意）、123、與別的 chat 的 900
//	  Then 前兩個回該建議；其餘找不到
func Test_InboxAdviceRepository_ResolveReplyIgnoresTheThread(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)
	id := sentBatch(ctx, t, repository, 1, 900)
	_, _ = repository.RecordDiscussionMessage(ctx, discussion(id, "user", "x", "telegram", 1001, int64Pointer(9), int64Pointer(5000)), adviceNow)

	notice, noticeFound, err := repository.ResolveReply(ctx, 1001, 900)
	reply, replyFound, _ := repository.ResolveReply(ctx, 1001, 5000)
	_, unknown, _ := repository.ResolveReply(ctx, 1001, 123)
	_, otherChat, _ := repository.ResolveReply(ctx, 2002, 900)

	if err != nil || !noticeFound || notice != id || !replyFound || reply != id || unknown || otherChat {
		t.Fatalf("notice %d %v (%v), reply %d %v, unknown %v, other chat %v", notice, noticeFound, err, reply, replyFound, unknown, otherChat)
	}
}

// Feature: 建議討論訊息
//
//	Scenario: 主控台送出時的回覆目標是最近一則帶 Telegram 訊息 id 的討論訊息，沒有就回報找不到（go-inbox-advice-thread: Discussion messages are recorded once）
//	  Given 一個沒有討論的建議，與一個有兩則帶訊息 id 的建議
//	  When 查最近的 Telegram 訊息 id
//	  Then 前者找不到；後者回最後一則
func Test_InboxAdviceRepository_LastTelegramMessage(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)
	empty := sentBatch(ctx, t, repository, 1, 900)
	busy := sentBatch(ctx, t, repository, 2, 901)
	_, _ = repository.RecordDiscussionMessage(ctx, discussion(busy, "user", "a", "console", 1001, nil, int64Pointer(7001)), adviceNow)
	_, _ = repository.RecordDiscussionMessage(ctx, discussion(busy, "brain", "b", "telegram", 1001, nil, int64Pointer(7002)), adviceNow)
	_, _ = repository.RecordDiscussionMessage(ctx, discussion(busy, "brain", "c", "telegram", 1001, nil, nil), adviceNow)

	_, emptyFound, _ := repository.LastTelegramMessageID(ctx, empty)
	last, found, err := repository.LastTelegramMessageID(ctx, busy)

	if emptyFound || !found || err != nil || last != 7002 {
		t.Fatalf("empty found %v, last %d %v (%v)", emptyFound, last, found, err)
	}
}

// Feature: 建議草稿提議
//
//	Scenario: 提議、採用與捨棄都是條件式寫入：只對 sent 的建議提議與採用；沒有提議時採用與捨棄都不寫（go-inbox-advice-thread: Advice discussion parity）
//	  Given 一個 sent 建議與一個 ready 建議
//	  When 對兩者寫入提議；對 sent 者採用兩次；對 ready 者捨棄；對 sent 者提議後捨棄
//	  Then ready 者提議回 false；第一次採用寫入新結果並清除提議、第二次回 false；ready 者的捨棄回 false；捨棄 sent 者的提議回 true
func Test_InboxAdviceRepository_ProposalWrites(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)
	sent := sentBatch(ctx, t, repository, 1, 900)
	ready := readyBatch(ctx, t, repository, 2)
	proposal := `{"reply_draft":"B","created_at":"2026-11-22T12:00:00+08:00"}`

	proposedSent, _ := repository.SetProposal(ctx, sent, &proposal, nil, adviceNow)
	proposedReady, _ := repository.SetProposal(ctx, ready, &proposal, nil, adviceNow)
	adopted, _ := repository.AdoptDraft(ctx, sent, `{"decision":"suggest","summary":"s","reply_draft":"B"}`, false, nil, adviceNow)
	adoptedAgain, _ := repository.AdoptDraft(ctx, sent, `{"decision":"suggest","summary":"s","reply_draft":"C"}`, false, nil, adviceNow)
	discardedReady, _ := repository.ClearProposal(ctx, ready, adviceNow)
	_, _ = repository.SetProposal(ctx, sent, &proposal, nil, adviceNow)
	discardedSent, _ := repository.ClearProposal(ctx, sent, adviceNow)

	got := statusOf(ctx, t, repository, sent)
	if !proposedSent || proposedReady || !adopted || adoptedAgain || discardedReady || !discardedSent {
		t.Fatalf("proposed %v %v, adopted %v %v, discarded %v %v", proposedSent, proposedReady, adopted, adoptedAgain, discardedReady, discardedSent)
	}
	if got.ProposalJSON != nil || got.ResultJSON == nil || *got.ResultJSON != `{"decision":"suggest","summary":"s","reply_draft":"B"}` {
		t.Fatalf("batch = %+v", got)
	}
}
