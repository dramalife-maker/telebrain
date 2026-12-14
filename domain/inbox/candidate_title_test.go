package inbox_test

import (
	"testing"

	"telebrain/domain/inbox"
)

// Feature: 從訊息做出的待辦標題
//
//	Scenario: 有標題用標題，否則「<聊天名稱> 的訊息」，沒有聊天名稱（或只有聊天 id）時「收件匣訊息」（inbox-candidate-title: Todos from candidates use the title or a clean fallback）
//	  Given 各種標題與聊天名稱
//	  When 組待辦標題
//	  Then 如各列
//
// spectra-scenario: inbox-candidate-title / Candidate with title
// spectra-scenario: inbox-candidate-title / Candidate without title
// spectra-scenario: inbox-candidate-title / No chat title either
func Test_CandidateTodoTitle_Table(t *testing.T) {
	tests := []struct {
		name       string
		title      *string
		chatTitles []*string
		want       string
	}{
		{"title", named("確認明天會議改 3 點"), []*string{named("設計群")}, "確認明天會議改 3 點"},
		{"no title", nil, []*string{named("設計群")}, "設計群 的訊息"},
		{"blank title", named("  "), []*string{named(" 設計群 ")}, "設計群 的訊息"},
		{"neither", nil, []*string{nil, named(" ")}, "收件匣訊息"},
		{"no chat title at all", nil, nil, "收件匣訊息"},
		{"the id is no name", nil, []*string{named("-100123")}, "收件匣訊息"},
		{"the second name", nil, []*string{named("-100123"), named("設計群")}, "設計群 的訊息"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := inbox.CandidateTodoTitle(test.title, -100123, test.chatTitles...); got != test.want {
				t.Fatalf("title %q, want %q", got, test.want)
			}
		})
	}
}

func named(text string) *string { return &text }
