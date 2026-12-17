package inbox_test

import (
	"strings"
	"testing"

	"telebrain/domain/inbox"
)

// Feature: 追蹤與待辦互斥
//
//	Scenario: 有待辦的建議，單則與話題組的重新評估提示都不提供 track，仍提供 todo 與 resolved
//	  Given 有擁有者回覆、建議有待辦的等級
//	  When 組單則與話題組的提示，並解析一個 track 決定
//	  Then 兩份提示都沒有 "track"、有 "todo" 與 "resolved"；track 決定被拒
//
// spectra-scenario: inbox-tracking / Switching an Advice with a todo is refused
func Test_ReevalPrompts_WithATodoOfferNoTrack(t *testing.T) {
	level := inbox.ReevalWithReplyHasTodo
	prompts := map[string]string{
		"single": inbox.BuildReevalPrompt("snapshot", level, "2026-11-22"),
		"group":  inbox.BuildGroupReevalPrompt("snapshot", map[int64]inbox.ReevalLevel{1: level}, "2026-11-22"),
		"mixed":  inbox.BuildGroupReevalPrompt("snapshot", map[int64]inbox.ReevalLevel{1: level, 2: inbox.ReevalFollowUp}, "2026-11-22"),
	}
	for name, prompt := range prompts {
		if strings.Contains(prompt, `"track"`) || !strings.Contains(prompt, `"todo"`) || !strings.Contains(prompt, `"resolved"`) {
			t.Errorf("%s prompt:\n%s", name, prompt)
		}
	}
	if _, err := inbox.ParseReevalOutput(`{"decision":"track"}`, level); err == nil {
		t.Error("track accepted")
	}
}
