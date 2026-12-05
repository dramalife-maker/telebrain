package repository

import (
	"errors"
	"reflect"
	"testing"

	"telebrain/application/inbox/command"
	"telebrain/domain/inbox"
)

// Feature: 重開建議討論 session
//
//	Scenario: 重設只刪那一則建議的 session 紀錄，討論訊息與提議不變；沒有紀錄也成功（inbox-advice-thread: Reset an advice discussion session from the panel）
//	  Given 兩則各有 session 紀錄的已送出建議，其中一則有討論訊息與待處理提議
//	  When 重設那一則兩次
//	  Then 兩次都成功；它讀不到紀錄，另一則照舊；建議列與討論訊息不變
//
// spectra-scenario: inbox-advice-thread / Reset keeps the thread
func Test_ResetAdviceSession(t *testing.T) {
	f := newProposeFixture(t)
	other := sentBatch(f.ctx, t, f.advice, 2, 901)
	input := f.input()
	input.NextStep = textOf("先回覆日期")
	port := &portFake{}
	send := command.NewSendAdviceMessage(f.advice, port, adviceClock)
	_, sendErr := send.Handle(f.ctx, f.id, "第一句")
	proposeErr := f.propose.Handle(f.ctx, input)
	for id, session := range map[int64]string{f.id: "S1", other: "S2"} {
		if err := f.advice.SaveSession(f.ctx, id, inbox.AdviceSession{Agent: "claude-code", SessionID: session}); err != nil {
			t.Fatal(err)
		}
	}
	batch := statusOf(f.ctx, t, f.advice, f.id)
	messages, _ := f.advice.ListDiscussion(f.ctx, f.id)
	reset := command.NewResetAdviceSession(f.advice, f.advice, port)

	first, second := reset.Handle(f.ctx, f.id), reset.Handle(f.ctx, f.id)

	_, found, loadErr := f.advice.LoadSession(f.ctx, f.id)
	kept, otherFound, _ := f.advice.LoadSession(f.ctx, other)
	after, _ := f.advice.ListDiscussion(f.ctx, f.id)
	if sendErr != nil || proposeErr != nil || first != nil || second != nil || loadErr != nil || found || !otherFound || kept.SessionID != "S2" {
		t.Fatalf("errors %v %v %v %v %v, found %v, other %+v %v", sendErr, proposeErr, first, second, loadErr, found, kept, otherFound)
	}
	if len(after) != 1 || !reflect.DeepEqual(after, messages) || !reflect.DeepEqual(statusOf(f.ctx, t, f.advice, f.id), batch) || batch.ProposalJSON == nil {
		t.Fatalf("thread changed: messages %+v, batch %+v", after, statusOf(f.ctx, t, f.advice, f.id))
	}
}

// Feature: 重開建議討論 session
//
//	Scenario: 討論中回忙碌並保留紀錄；建議不存在回找不到（inbox-advice-thread: Reset an advice discussion session from the panel）
//	  Given 有 session 紀錄、正在回答的建議
//	  When 重設它與不存在的建議
//	  Then 依序為 ErrAdviceBusy、ErrAdviceNotFound；紀錄還在
//
// spectra-scenario: inbox-advice-thread / Reset while answering
func Test_ResetAdviceSession_Refusals(t *testing.T) {
	ctx, _, advice := adviceDatabase(t)
	id := sentBatch(ctx, t, advice, 1, 900)
	if err := advice.SaveSession(ctx, id, inbox.AdviceSession{Agent: "claude-code", SessionID: "S1"}); err != nil {
		t.Fatal(err)
	}
	reset := command.NewResetAdviceSession(advice, advice, &portFake{busyAdvice: map[int64]bool{id: true}})

	busy, missing := reset.Handle(ctx, id), reset.Handle(ctx, 999)

	kept, found, err := advice.LoadSession(ctx, id)
	if !errors.Is(busy, inbox.ErrAdviceBusy) || !errors.Is(missing, inbox.ErrAdviceNotFound) || err != nil || !found || kept.SessionID != "S1" {
		t.Fatalf("errors %v / %v, kept %+v %v %v", busy, missing, kept, found, err)
	}
}
