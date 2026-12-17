package repository

import (
	"errors"
	"testing"

	"telebrain/application/inbox/command"
	"telebrain/domain/inbox"
	"telebrain/domain/todo"
)

// trackedLeftover gives the advice a kind track and a next reminder as a row may still hold them.
func (f *followFixture) trackedLeftover(advice int64) {
	f.t.Helper()
	if err := f.db.WithContext(f.ctx).Exec(`UPDATE inbox_advice_batches SET result_json = json_set(result_json, '$.kind', 'track'), track_next_remind_at = ? WHERE id = ?`,
		stamp(adviceNow), advice).Error; err != nil {
		f.t.Fatal(err)
	}
}

// Feature: 追蹤與待辦互斥
//
//	Scenario: 連著待辦的建議不能開始追蹤
//	  Given 一張連著待辦的開啟中建議
//	  When 開始追蹤
//	  Then 回 ErrAdviceHasTodo，分類、result 與提醒都不變，沒有改分類紀錄
//
// spectra-scenario: inbox-tracking / Switching an Advice with a todo is refused
func Test_InboxAdviceRepository_StartTrackingRefusesAnAdviceWithATodo(t *testing.T) {
	f := newFollowFixture(t)
	advice, _ := f.linked(1)
	before := statusOf(f.ctx, t, f.advice, advice)
	tracking := inbox.AdviceTracking{WaitingOn: "王小明", WaitingFor: "報價單"}.Started(adviceNow, nil)

	err := f.advice.StartTracking(f.ctx, advice, tracking, adviceNow, adviceNow)

	after := statusOf(f.ctx, t, f.advice, advice)
	if !errors.Is(err, inbox.ErrAdviceHasTodo) || *after.ResultJSON != *before.ResultJSON || after.TrackNextRemindAt != nil {
		t.Fatalf("err %v, result %s, remind %v", err, *after.ResultJSON, after.TrackNextRemindAt)
	}
}

// Feature: 追蹤與待辦互斥
//
//	Scenario: 待辦造成的結案與重開都清掉下次提醒
//	  Given 一張連著待辦、還留著下次提醒的追蹤建議
//	  When 待辦完成；再寫回提醒後重開待辦
//	  Then 兩次之後都沒有下次提醒
//
// spectra-scenario: inbox-tracking / Reopened todo brings no reminder
func Test_Advice_TodoResolveAndReopenClearTheTrackingReminder(t *testing.T) {
	f := newFollowFixture(t)
	advice, todoID := f.linked(1)

	f.trackedLeftover(advice)
	f.set(todoID, todo.StatusDone)
	resolved := statusOf(f.ctx, t, f.advice, advice).TrackNextRemindAt
	f.trackedLeftover(advice)
	f.set(todoID, todo.StatusOpen)
	reopened := statusOf(f.ctx, t, f.advice, advice)

	if resolved != nil || f.resolution(advice) != "open" || reopened.TrackNextRemindAt != nil {
		t.Fatalf("resolved %v, %q, reopened %v", resolved, f.resolution(advice), reopened.TrackNextRemindAt)
	}
}

// Feature: 追蹤與待辦互斥
//
//	Scenario: 還原連著待辦的建議不給提醒
//	  Given 一張連著待辦、分類是追蹤的已略過建議
//	  When 還原
//	  Then 沒有下次提醒
func Test_InboxAdviceRepository_RestoreGivesAnAdviceWithATodoNoReminder(t *testing.T) {
	f := newFollowFixture(t)
	advice, _ := f.linked(1)
	f.trackedLeftover(advice)
	if err := f.db.WithContext(f.ctx).Exec(`UPDATE inbox_advice_batches SET track_next_remind_at = NULL WHERE id = ?`, advice).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.advice.Dismiss(f.ctx, advice, nil, adviceNow); err != nil {
		t.Fatal(err)
	}

	err := f.advice.Restore(f.ctx, advice, adviceNow)

	if remind := statusOf(f.ctx, t, f.advice, advice).TrackNextRemindAt; err != nil || remind != nil {
		t.Fatalf("restore %v, remind %v", err, remind)
	}
}

// Feature: 追蹤與待辦互斥
//
//	Scenario: 採用帶追蹤的提議時建議已連著待辦，整個拒絕
//	  Given 一張連著待辦的建議，提議帶 kind track 與新摘要
//	  When 採用
//	  Then 回 ErrAdviceHasTodo；result 與提議都保持原樣，通知沒有改
//
// spectra-scenario: inbox-advice-thread / Adopting tracking for an Advice with a todo is refused
func Test_AdoptAdviceDraft_TrackOnAnAdviceWithATodoAppliesNothing(t *testing.T) {
	f := newFollowFixture(t)
	advice, _ := f.linked(1)
	track, summary := inbox.KindTrack, "等王小明回報價"
	if err := command.NewProposeAdvice(f.advice, adviceClock).Handle(f.ctx, command.ProposeAdviceInput{AdviceID: advice, Summary: &summary, Kind: &track}); err != nil {
		t.Fatal(err)
	}
	before := statusOf(f.ctx, t, f.advice, advice)
	notices := &noticesFake{}

	err := command.NewAdoptAdviceDraft(f.advice, recordsFake{}, notices, adviceClock).Handle(f.ctx, advice)

	after := statusOf(f.ctx, t, f.advice, advice)
	if !errors.Is(err, inbox.ErrAdviceHasTodo) || *after.ResultJSON != *before.ResultJSON || after.ProposalJSON == nil || after.TrackNextRemindAt != nil || len(notices.rewritten) != 0 {
		t.Fatalf("err %v, result %s, proposal %v, notices %d", err, *after.ResultJSON, after.ProposalJSON, len(notices.rewritten))
	}
}

// Feature: 追蹤與待辦互斥
//
//	Scenario: 送出前就連了待辦的追蹤建議，標記送達時不給提醒
//	  Given 一張待送出、分類是追蹤、連著待辦的建議
//	  When 帶提醒時間標記送達
//	  Then 標記送達、沒有下次提醒
func Test_InboxAdviceRepository_DeliveryGivesAnAdviceWithATodoNoReminder(t *testing.T) {
	f := newFollowFixture(t)
	advice, _ := f.linked(1)
	if err := f.db.WithContext(f.ctx).Exec(`UPDATE inbox_advice_batches SET status = 'ready', result_json = json_set(result_json, '$.kind', 'track') WHERE id = ?`, advice).Error; err != nil {
		t.Fatal(err)
	}
	remind := adviceNow

	ok, err := f.advice.RecordDeliverySuccess(f.ctx, advice, 950, &remind, adviceNow)

	if batch := statusOf(f.ctx, t, f.advice, advice); err != nil || !ok || batch.Status != inbox.AdviceSent || batch.TrackNextRemindAt != nil {
		t.Fatalf("delivered %v %v, batch %+v", ok, err, batch)
	}
}
