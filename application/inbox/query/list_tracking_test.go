package query_test

import (
	"testing"
	"time"

	"telebrain/application/inbox/query"
	"telebrain/domain/inbox"
)

// Feature: 收件匣列表
//
//	Scenario: 追蹤中的建議照樣列出但不計入 pending_count，送出再久也不標為過期
//	  Given 九天前送出的追蹤建議 301 與剛送出的待辦建議 302
//	  When 列出
//	  Then 兩則都列出；301 不是過期且帶追蹤；PendingCount 為 1
//
// spectra-scenario: inbox-tracking / Tracked Advice is not pending
func Test_ListInbox_TrackedAdviceIsNotPending(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, taipei)
	old, fresh := now.AddDate(0, 0, -9), now.Add(-time.Hour)
	tracked := `{"decision":"suggest","kind":"track","summary":"等報價","tracking":{"waiting_on":"王小明","waiting_for":"報價單","due_date":"2026-12-19"}}`
	action := `{"decision":"suggest","kind":"action","summary":"請確認","next_step":"回覆","questions":["範圍？"]}`
	advice := adviceFake{active: []inbox.AdviceBatch{
		{ID: 301, Status: inbox.AdviceSent, SentAt: &old, ResultJSON: &tracked},
		{ID: 302, Status: inbox.AdviceSent, SentAt: &fresh, ResultJSON: &action},
	}}

	listing, err := query.NewListInbox(loaded(true), candidatesFake{}, stateFake{}, advice, memoriesFake{}, func() time.Time { return now }).Handle(t.Context())

	if err != nil || len(listing.Advice) != 2 || listing.PendingCount != 1 {
		t.Fatalf("listing %+v, err %v", listing, err)
	}
	first := listing.Advice[0]
	if first.ID != 301 || first.Expired || first.Suggestion.Kind != inbox.KindTrack || first.Suggestion.Tracking == nil || first.Suggestion.Tracking.WaitingFor != "報價單" {
		t.Fatalf("tracked advice %+v", first)
	}
}
