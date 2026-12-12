package inbox_test

import (
	"regexp"
	"strings"
	"testing"

	"telebrain/domain/inbox"
)

// consolePlaceholder is the pattern views/js/shared/advice-send.js counts as one field to fill in.
var consolePlaceholder = regexp.MustCompile(`\[請填入[^\]]*\]`)

// Feature: 回覆草稿的空格
//
//	Scenario: 每個會寫回覆草稿的 prompt 都要求不知道的資訊寫成 [請填入…]，範例是控制台認得的一處空格
//	  Given 初次分析、單則重新評估、話題群組重新評估與討論附註
//	  When 組出 prompt
//	  Then 每一個都含 [請填入日期] 的範例與不要自己編的規則，範例符合控制台的空格格式
//
// spectra-scenario: inbox-proactive-advice / Draft prompts ask for placeholders
// spectra-scenario: inbox-advice-thread / Note asks for placeholders
func Test_DraftPrompts_AskForPlaceholders(t *testing.T) {
	example := inbox.PlaceholderMark + "日期]"
	if !consolePlaceholder.MatchString(example) || consolePlaceholder.FindString(example) != example {
		t.Fatalf("example %q is not one console placeholder", example)
	}
	prompts := map[string]struct {
		text string
		rule string
	}{
		"analysis":     {inbox.BuildAdvicePrompt("input", nil, nil), "never guess information the messages do not give"},
		"reeval":       {inbox.BuildReevalPrompt("input", inbox.ReevalWithReply, "2026-12-12"), "never guess information the messages do not give"},
		"group reeval": {inbox.BuildGroupReevalPrompt("input", map[int64]inbox.ReevalLevel{1: inbox.ReevalWithReply}, "2026-12-12"), "never guess information the messages do not give"},
		"discussion":   {inbox.DiscussionNote(inbox.AdviceBatch{ID: 1, SourceChatID: -100}), "不要自己編"},
	}
	for name, prompt := range prompts {
		if !strings.Contains(prompt.text, example) {
			t.Errorf("%s prompt lacks the example %q", name, example)
		}
		if !strings.Contains(prompt.text, prompt.rule) {
			t.Errorf("%s prompt lacks %q", name, prompt.rule)
		}
	}
}
