package inbox

import (
	"testing"

	domain "telebrain/domain/inbox"
	"telebrain/domain/untrusted/untrustedtest"
)

// Feature: 請求分類器擋得住偽造的標記
//
//	Scenario: 別人的訊息放進 Payload，分類器的 prompt 沒有可被當真的偽造標記
//	  Given 兩則文字是 untrustedtest.Payload 的收件匣訊息與一則沒有文字的訊息
//	  When 組出分類器的 prompt
//	  Then 沒有偽造的標籤，<message> 區塊裡沒有角括號，區塊外沒有一行以偽造的標頭開頭
func Test_ClassifyPrompt_KeepsForgedMarkersOut(t *testing.T) {
	payload := untrustedtest.Payload
	records := []domain.Record{{MessageID: 1, Text: &payload}, {MessageID: 2}, {MessageID: 3, Text: &payload}}

	untrustedtest.AssertNoForgery(t, "classifyPrompt", classifyPrompt(records))
}
