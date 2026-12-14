package inbox

import (
	"testing"
	"time"

	domain "telebrain/domain/inbox"
)

// Feature: 建議通知按鈕
//
//	Scenario: 改寫通知時的鍵盤跟著建議目前的狀態：沒加入待辦是加入待辦＋已處理／不需要，已加入是狀態鈕＋已處理／不需要，已略過或已結案沒有按鈕
//	  Given 建議 70 的四種狀態
//	  When 算通知的鍵盤
//	  Then 依序是兩列、兩列、沒有、沒有
//
// spectra-scenario: inbox-proactive-advice / Updated notification keeps the button
// spectra-scenario: inbox-proactive-advice / Updated notification of a dismissed advice
// spectra-scenario: inbox-proactive-advice / Resolved notification drops the button
func Test_AdviceKeyboard_FollowsTheState(t *testing.T) {
	now := time.Date(2026, 11, 22, 6, 0, 0, 0, time.UTC)
	open := domain.AdviceBatch{ID: 70, Status: domain.AdviceSent}
	added := open
	added.TodoIDs = []int64{42}
	dismissed, resolved := open, open
	dismissed.DismissedAt, resolved.ResolvedAt = &now, &now

	first := adviceKeyboard(open).InlineKeyboard
	second := adviceKeyboard(added).InlineKeyboard
	if len(first) != 2 || first[0][0].CallbackData != "advice:add:70" || len(first[1]) != 2 ||
		first[1][0].CallbackData != "advice:handled:70" || first[1][1].CallbackData != "advice:not_needed:70" {
		t.Fatalf("open = %+v", first)
	}
	if len(second) != 2 || second[0][0].CallbackData != "advice:done:70" || len(second[1]) != 2 {
		t.Fatalf("added = %+v", second)
	}
	if len(adviceKeyboard(dismissed).InlineKeyboard) != 0 || len(adviceKeyboard(resolved).InlineKeyboard) != 0 {
		t.Fatalf("closed = %+v / %+v", adviceKeyboard(dismissed), adviceKeyboard(resolved))
	}
}
