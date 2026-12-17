package inbox_test

import (
	"net/http"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
)

// Feature: 主控台送出後的追蹤提醒
//
//	Scenario: 送出後下次提醒移到送出時間加 48 小時；原本更晚的提醒保留
//	  Given 兩張追蹤中的建議，下次提醒分別在 1 小時後與 10 天後
//	  When 一小時後各送出一則回覆
//	  Then 第一張的提醒是送出時間加 48 小時，第二張不變
//
// spectra-scenario: inbox-tracking / Nudge from the console moves the reminder
// spectra-scenario: inbox-tracking / Sending before a later deadline keeps the reminder
func Test_Send_MovesTheTrackingReminderNeverEarlier(t *testing.T) {
	f := newFixture(t)
	f.withSend()
	soon, later := f.sentAdvice(t), f.sentAdviceFrom(t, 8)
	reminds := map[int64]time.Time{soon: f.now.Add(time.Hour), later: f.now.Add(10 * 24 * time.Hour)}
	for id, remind := range reminds {
		tracking := domain.AdviceTracking{WaitingOn: "王小明", WaitingFor: "報價單"}.Started(f.now, nil)
		if err := f.advice.StartTracking(t.Context(), id, tracking, remind, f.now); err != nil {
			t.Fatal(err)
		}
	}
	f.now = f.now.Add(time.Hour)

	for _, id := range []int64{soon, later} {
		if status, body := f.callWith(t, http.MethodPost, "/api/inbox/advice/"+itoa(id)+"/send", `{"text":"請問進度？","origin_kind":"draft"}`); status != 200 {
			t.Fatalf("send %d %v", status, body)
		}
	}

	for id, want := range map[int64]time.Time{soon: f.now.Add(48 * time.Hour), later: reminds[later]} {
		batch, err := f.advice.Get(t.Context(), id)
		if err != nil || batch.TrackNextRemindAt == nil || !batch.TrackNextRemindAt.Equal(want) {
			t.Fatalf("advice %d remind %v, want %s (%v)", id, batch.TrackNextRemindAt, want, err)
		}
	}
}
