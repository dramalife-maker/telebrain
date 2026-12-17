package inbox_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	domain "telebrain/domain/inbox"
)

// failReminderWrites makes every write of the next reminder of the advice id fail; 0 fails it for every advice.
func (fixture *adviceFixture) failReminderWrites(t *testing.T, id int64) {
	t.Helper()
	condition := ""
	if id != 0 {
		condition = fmt.Sprintf("WHEN NEW.id = %d", id)
	}
	if err := fixture.db.Exec(`CREATE TRIGGER fail_reminder BEFORE UPDATE OF track_next_remind_at ON inbox_advice_batches ` + condition +
		` BEGIN SELECT RAISE(ABORT, 'injected'); END`).Error; err != nil {
		t.Fatal(err)
	}
}

// Feature: 追蹤提醒
//
//	Scenario: 送不出去的提醒延 1 小時，不擋住其他到期的提醒
//	  Given 四則到期的追蹤提醒
//	  When 第一個 tick 送出全部失敗，第二個 tick 送得出去
//	  Then 失敗的三則下次提醒是失敗時間加 1 小時；第二個 tick 送出第四則
//
// spectra-scenario: inbox-tracking / Failing reminders do not block the others
func Test_AdviceRunner_FailingTrackingRemindersDoNotBlockTheOthers(t *testing.T) {
	fixture := newAdviceFixture(t)
	var ids []int64
	for index := range 4 {
		ids = append(ids, fixture.tracked(t, int64(600+index), "", fixture.now.Add(-72*time.Hour), fixture.now.Add(time.Duration(index-4)*time.Hour)))
	}

	fixture.chat.failure = errors.New("telegram down")
	fixture.tick(t)
	failedAt := fixture.now
	fixture.chat.failure = nil
	fixture.now = fixture.now.Add(time.Minute)
	fixture.tick(t)

	notices := fixture.chat.notices()
	if len(notices) != 1 || !isTrackingKeyboard(notices[0].keyboard, ids[3]) {
		t.Fatalf("notices %+v", notices)
	}
	for _, id := range ids[:3] {
		if remind := fixture.remindAt(t, id); !remind.Equal(failedAt.Add(time.Hour)) {
			t.Fatalf("advice %d remind %s", id, remind)
		}
	}
}

// Feature: 追蹤提醒
//
//	Scenario: 一則提醒的寫入失敗不中斷同一批
//	  Given 三則到期的追蹤提醒，第一則的下次提醒寫不進去
//	  When tick
//	  Then 三則都送出，後兩則的下次提醒移到 48 小時後，tick 沒有錯誤
//
// spectra-scenario: inbox-tracking / Failing reminders do not block the others
func Test_AdviceRunner_AReminderWriteErrorDoesNotStopTheBatch(t *testing.T) {
	fixture := newAdviceFixture(t)
	var ids []int64
	for index := range 3 {
		ids = append(ids, fixture.tracked(t, int64(600+index), "", fixture.now.Add(-72*time.Hour), fixture.now.Add(time.Duration(index-3)*time.Hour)))
	}
	fixture.failReminderWrites(t, ids[0])

	fixture.tick(t)

	if len(fixture.chat.notices()) != 3 || !fixture.remindAt(t, ids[1]).Equal(fixture.now.Add(48*time.Hour)) || !fixture.remindAt(t, ids[2]).Equal(fixture.now.Add(48*time.Hour)) {
		t.Fatalf("notices %d, reminds %s %s", len(fixture.chat.notices()), fixture.remindAt(t, ids[1]), fixture.remindAt(t, ids[2]))
	}
}

// Feature: 送達與提醒同一交易
//
//	Scenario: 追蹤建議標記送達時寫下次提醒失敗，兩者都不存
//	  Given 分析回追蹤的建議，下次提醒寫不進去
//	  When tick
//	  Then 建議沒有標記送達，也沒有下次提醒
//
// spectra-scenario: inbox-tracking / Delivered tracking always has a reminder
func Test_AdviceRunner_DeliveryAndReminderAreStoredTogether(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.captureFrom(t, counterpartID, 500, 5, "@alice 19 號前給你報價")
	fixture.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) {
		return `{"decision":"suggest","kind":"track","memo":null,"tracking":{"waiting_on":"王小明","waiting_for":"報價單","due_date":null},"duplicate_of":null,` +
			`"title":"等王小明報價","summary":"王小明答應提供報價。","facts":[],"questions":[],"next_step":"","reply_draft":null}`, nil
	}
	fixture.failReminderWrites(t, 0)

	_, err := fixture.runner.Tick(t.Context(), fixture.config)

	var stored struct {
		Status string
		SentAt *string
		Remind *string
	}
	if queryErr := fixture.db.Raw(`SELECT status, sent_at, track_next_remind_at AS remind FROM inbox_advice_batches`).Scan(&stored).Error; queryErr != nil {
		t.Fatal(queryErr)
	}
	if err == nil || stored.Status != string(domain.AdviceReady) || stored.SentAt != nil || stored.Remind != nil {
		t.Fatalf("tick %v, stored %+v", err, stored)
	}
}

// Feature: 採用提議與開始追蹤同一交易
//
//	Scenario: 採用帶追蹤的提議時寫下次提醒失敗，提議與建議都不變
//	  Given 一則待辦建議，提議帶 kind track，下次提醒寫不進去
//	  When 採用
//	  Then 回錯誤；分類、摘要與提議都保持原樣
//
// spectra-scenario: inbox-advice-thread / Discussion proposes tracking
func Test_AdoptAdviceDraft_ProposalAndTrackingAreStoredTogether(t *testing.T) {
	fixture := newAdviceFixture(t)
	id := fixture.delivered(t).ID
	clock := func() time.Time { return fixture.now }
	track, summary := domain.KindTrack, "等王小明回覆"
	if err := command.NewProposeAdvice(fixture.repository, clock).Handle(t.Context(), command.ProposeAdviceInput{AdviceID: id, Summary: &summary, Kind: &track}); err != nil {
		t.Fatal(err)
	}
	before := fixture.batch(t, id)
	fixture.failReminderWrites(t, id)

	err := command.NewAdoptAdviceDraft(fixture.repository, fixture.store, fixture.runner, clock).Handle(t.Context(), id)

	after := fixture.batch(t, id)
	if err == nil || *after.ResultJSON != *before.ResultJSON || after.ProposalJSON == nil || after.TrackNextRemindAt != nil {
		t.Fatalf("adopt %v, result %s, proposal %v", err, *after.ResultJSON, after.ProposalJSON)
	}
}

// Feature: 採用其他類型
//
//	Scenario: 把追蹤中的建議採用成待辦時清掉下次提醒
//	  Given 追蹤中的建議，提議帶 kind action
//	  When 採用
//	  Then 建議是待辦分類、沒有下次提醒
func Test_AdoptAdviceDraft_AnotherKindClearsTheReminder(t *testing.T) {
	fixture := newAdviceFixture(t)
	id := fixture.tracked(t, 600, "", fixture.now.Add(-2*time.Hour), fixture.now.Add(48*time.Hour))
	clock := func() time.Time { return fixture.now }
	action := domain.KindAction
	if err := command.NewProposeAdvice(fixture.repository, clock).Handle(t.Context(), command.ProposeAdviceInput{AdviceID: id, Kind: &action}); err != nil {
		t.Fatal(err)
	}

	err := command.NewAdoptAdviceDraft(fixture.repository, fixture.store, fixture.runner, clock).Handle(t.Context(), id)

	batch := fixture.batch(t, id)
	if err != nil || domain.StoredKind(batch.ResultJSON) != domain.KindAction || batch.TrackNextRemindAt != nil {
		t.Fatalf("adopt %v, result %s, remind %v", err, *batch.ResultJSON, batch.TrackNextRemindAt)
	}
}
