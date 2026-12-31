package inbox_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
	"telebrain/services/telegram"
)

const fyiJSON = `{"decision":"suggest","title":"部署時間","kind":"fyi","summary":"Amy 同步 v2.3 部署時間","facts":[],"questions":[],"next_step":"","reply_draft":null,
	"memo":{"title":"ProjectX v2.3 部署時間","content":"2026-12-11 18:00 部署","tag":null,"expires_at":"2026-12-12"}}`

// keyboardData is the callback data of a keyboard, one string per row.
func keyboardData(keyboard telegram.InlineKeyboardMarkup) []string {
	rows := make([]string, 0, len(keyboard.InlineKeyboard))
	for _, row := range keyboard.InlineKeyboard {
		data := make([]string, 0, len(row))
		for _, button := range row {
			data = append(data, button.CallbackData)
		}
		rows = append(rows, strings.Join(data, " "))
	}
	return rows
}

func storedResult(t *testing.T, fixture *adviceFixture, id int64) domain.AdviceAnalysisResult {
	t.Helper()
	batch, err := fixture.repository.Get(t.Context(), id)
	if err != nil || batch.ResultJSON == nil {
		t.Fatalf("batch %d: %v", id, err)
	}
	var result domain.AdviceAnalysisResult
	if err := json.Unmarshal([]byte(*batch.ResultJSON), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

// Feature: 知會建議
//
//	Scenario: 沒給標籤的知會草稿存入前補來源名稱，通知開頭標知會並列出要記的內容，按鈕多一顆記下來
//	  Given 分析回 fyi、草稿沒有標籤，來源聊天名「工作群」
//	  When tick
//	  Then 存下的是 fyi、標籤「工作群」；通知以【知會】開頭、沒有「👉」、列出草稿全文，第一列是記下來與加入待辦
//
// spectra-scenario: inbox-proactive-advice / Shared information becomes an informational suggestion
// spectra-scenario: inbox-proactive-advice / Informational Advice is labelled in Telegram
func Test_AdviceRunner_InformationalAdviceIsTaggedAndLabelled(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) { return fyiJSON, nil }

	advice := fixture.delivered(t)

	result := storedResult(t, fixture, advice.ID)
	if result.Kind != domain.KindFYI || result.Memo == nil || result.Memo.Tag != "工作群" || result.Memo.Title != "ProjectX v2.3 部署時間" {
		t.Fatalf("stored = %q %+v", result.Kind, result.Memo)
	}
	notice := fixture.chat.notices()[0]
	if !strings.HasPrefix(notice.text, "<b>【知會】") || strings.Contains(notice.text, "👉") ||
		!strings.Contains(notice.text, "要記的內容：\nProjectX v2.3 部署時間\n2026-12-11 18:00 部署\n標籤：工作群\n有效到：2026-12-12") {
		t.Fatalf("notice = %q", notice.text)
	}
	want := []string{fmt.Sprintf("advice:memo:%[1]d advice:add:%[1]d", advice.ID), fmt.Sprintf("advice:handled:%[1]d advice:not_needed:%[1]d", advice.ID)}
	if got := keyboardData(notice.keyboard); !slices.Equal(got, want) {
		t.Fatalf("keyboard = %q, want %q", got, want)
	}
}

// Feature: 知會建議
//
//	Scenario: 重新評估更新內容但保留 kind 與 memo
//	  Given 已送出的知會建議，之後對方追問
//	  When 群組重新評估回 update（輸出裡另帶不同的 kind 與 memo）
//	  Then 摘要換新；kind 與 memo 維持原值；編輯後的通知仍以【知會】開頭
//
// spectra-scenario: inbox-proactive-advice / Informational Advice is labelled in Telegram
func Test_AdviceRunner_ReevaluationKeepsKindAndMemo(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) { return fyiJSON, nil }
	advice := fixture.delivered(t)
	before := storedResult(t, fixture, advice.ID)
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		return fmt.Sprintf(`{"assignments":[{"message_id":601,"advice_id":%d}],"suggestions":[{"advice_id":%d,"decision":"update","summary":"改到週六","facts":[],"questions":["要通知誰？"],"next_step":"確認","reply_draft":null,"kind":"action","memo":{"title":"別的","content":"別的"}}]}`, advice.ID, advice.ID), nil
	}
	fixture.now = fixture.now.Add(5 * time.Minute)
	fixture.capture(t, domain.In, 601, 1, "改到週六")

	fixture.tick(t)

	after := storedResult(t, fixture, advice.ID)
	if after.Summary != "改到週六" || after.Kind != domain.KindFYI || after.Memo == nil || *after.Memo != *before.Memo {
		t.Fatalf("after = %q %+v %q", after.Kind, after.Memo, after.Summary)
	}
	if len(fixture.chat.edits) != 1 || !strings.HasPrefix(fixture.chat.edits[0].text, "<b>【知會】") {
		t.Fatalf("edits = %+v", fixture.chat.edits)
	}
}
