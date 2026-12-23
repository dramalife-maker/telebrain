package followup_test

import (
	"testing"

	"telebrain/domain/followup"
	"telebrain/domain/untrusted/untrustedtest"
)

// Feature: 交辦結果 prompt 擋得住偽造的標記
//
//	Scenario: 短命 agent 回報的結果放進 Payload，給大腦的 prompt 沒有可被當真的偽造標記
//	  Given 結果是 untrustedtest.Payload
//	  When 組出交辦完成結果的 prompt
//	  Then 沒有偽造的標籤，區塊裡沒有角括號，區塊外沒有一行以偽造的標頭開頭
func Test_ResultPrompt_KeepsForgedMarkersOut(t *testing.T) {
	untrustedtest.AssertNoForgery(t, "ResultPrompt", followup.ResultPrompt(untrustedtest.Payload))
}
