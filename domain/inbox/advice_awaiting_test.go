package inbox_test

import (
	"strings"
	"testing"

	"telebrain/domain/inbox"
)

// Feature: 自動送出後的結案判定
//
//	Scenario: 只有自動送出、擁有者沒發言時可以判 resolved（提示限於不用再問任何東西），但不能轉待辦
//	  Given 這個等級的單則與整組提示，以及混了其他等級的整組
//	  When 建提示、解析 resolved 與 todo
//	  Then 提示寫明條件、不出現「擁有者回覆後」的結案規則；resolved 通過、todo 被拒
//
// spectra-scenario: inbox-proactive-advice / Finished conversation after an automatic send is marked, not resolved
func Test_ReevalAfterAutoSend_MayResolveAFinishedMatterOnly(t *testing.T) {
	const rule = "leaves nothing more to ask"
	single := inbox.BuildReevalPrompt("輸入", inbox.ReevalAfterAutoSend, "2026-12-11")
	group := inbox.BuildGroupReevalPrompt("輸入", map[int64]inbox.ReevalLevel{1: inbox.ReevalAfterAutoSend}, "2026-12-11")
	mixed := inbox.BuildGroupReevalPrompt("輸入", map[int64]inbox.ReevalLevel{1: inbox.ReevalAfterAutoSend, 2: inbox.ReevalWithReply}, "2026-12-11")

	for name, prompt := range map[string]string{"single": single, "group": group} {
		if !strings.Contains(prompt, rule) || strings.Contains(prompt, "After the operator replied") || strings.Contains(prompt, `"todo"`) {
			t.Errorf("%s prompt: %s", name, prompt)
		}
	}
	if !strings.Contains(mixed, `- advice 1: "unchanged", "update", "resolved" (only when the other party's reply leaves nothing more to ask)`) {
		t.Errorf("mixed prompt: %s", mixed)
	}
	resolved, err := inbox.ParseReevalOutput(`{"decision":"resolved"}`, inbox.ReevalAfterAutoSend)
	_, todoErr := inbox.ParseReevalOutput(`{"decision":"todo","todo":{"title":"x"}}`, inbox.ReevalAfterAutoSend)
	if err != nil || resolved.Decision != inbox.ReevalResolved || todoErr == nil {
		t.Fatalf("resolved %+v (%v), todo error %v", resolved, err, todoErr)
	}
}
