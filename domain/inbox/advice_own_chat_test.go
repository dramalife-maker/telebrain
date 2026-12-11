package inbox_test

import (
	"testing"

	"telebrain/domain/inbox"
)

// Feature: 自動送出的草稿只看自己的聊天
//
//	Scenario: 模型自己在輸出寫的標記不算數（advice-auto-ask: Drafts that may be sent automatically see only their own chat）
//	  Given 帶 own_chat_draft 的分析輸出
//	  When 解析
//	  Then 結果沒有標記
//
// spectra-scenario: advice-auto-ask / Draft written before the restriction is not sent
func Test_ParseAndValidateAdvice_IgnoresAnOwnChatMarkOfTheModel(t *testing.T) {
	raw := `{"decision":"suggest","title":"t","summary":"s","facts":[],"questions":["q"],"next_step":"n","reply_draft":"好嗎？","own_chat_draft":"yes"}`

	result, err := inbox.ParseAndValidateAdvice(raw, nil)

	if err != nil || result.OwnChatDraft != "" {
		t.Fatalf("mark %q, err %v", result.OwnChatDraft, err)
	}
}
