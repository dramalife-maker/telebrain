package coworker

import (
	"testing"

	"telebrain/domain/untrusted/untrustedtest"
)

// Feature: 同事群組 prompt 擋得住偽造的標記
//
//	Scenario: 同事的訊息與名字放進 Payload，一則訊息的回合 prompt 沒有可被當真的偽造標記
//	  Given 同事名字與訊息都是 untrustedtest.Payload
//	  When 組出那則訊息的回合 prompt
//	  Then 沒有偽造的標籤，UNTRUSTED_MESSAGE 區塊裡沒有角括號，區塊外沒有一行以偽造的標頭開頭
func Test_PromptOf_KeepsForgedMarkersOut(t *testing.T) {
	thread := "42"
	key := keyOf(-300, &thread)

	untrustedtest.AssertNoForgery(t, "promptOf", promptOf(key, askerName(untrustedtest.Payload), untrustedtest.Payload))
}
