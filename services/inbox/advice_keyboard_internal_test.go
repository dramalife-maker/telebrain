package inbox

import (
	"slices"
	"strings"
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

// Feature: 建議通知按鈕
//
//	Scenario: 三種類型各有自己的按鈕；知會有記憶草稿才有記下來；已加入待辦換成狀態鈕
//	  Given 一般、知會（有、沒有草稿）、追蹤的建議，以及已加入待辦的知會
//	  When 算通知的鍵盤
//	  Then 各列的按鈕文字與回呼如表
//
// spectra-scenario: inbox-proactive-advice / Buttons of each kind
func Test_AdviceKeyboardFor_FollowsTheKind(t *testing.T) {
	memo := &domain.AdviceMemo{Title: "t", Content: "c"}
	batch := domain.AdviceBatch{ID: 7, Status: domain.AdviceSent}
	added := batch
	added.TodoIDs = []int64{42}
	const dismissRow = "已處理=advice:handled:7 不需要=advice:not_needed:7"
	cases := map[string]struct {
		batch      domain.AdviceBatch
		suggestion domain.AdviceAnalysisResult
		want       []string
	}{
		"action":           {batch, domain.AdviceAnalysisResult{Memo: memo}, []string{"加入待辦=advice:add:7", dismissRow}},
		"fyi with memo":    {batch, domain.AdviceAnalysisResult{Kind: domain.KindFYI, Memo: memo}, []string{"記下來=advice:memo:7 加入待辦=advice:add:7", dismissRow}},
		"fyi without memo": {batch, domain.AdviceAnalysisResult{Kind: domain.KindFYI}, []string{"加入待辦=advice:add:7", dismissRow}},
		"fyi with todo":    {added, domain.AdviceAnalysisResult{Kind: domain.KindFYI, Memo: memo}, []string{"記下來=advice:memo:7 已加入待辦 T-42=advice:done:7", dismissRow}},
		"track":            {batch, domain.AdviceAnalysisResult{Kind: domain.KindTrack}, []string{"催=track:nudge:7 結案=track:close:7", "不需要=advice:not_needed:7"}},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, row := range adviceKeyboardFor(testCase.batch, testCase.suggestion).InlineKeyboard {
				var texts []string
				for _, button := range row {
					texts = append(texts, button.Text+"="+button.CallbackData)
				}
				got = append(got, strings.Join(texts, " "))
			}
			if !slices.Equal(got, testCase.want) {
				t.Fatalf("rows = %q, want %q", got, testCase.want)
			}
		})
	}
}
