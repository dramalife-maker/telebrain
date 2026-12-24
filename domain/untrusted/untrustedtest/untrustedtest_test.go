package untrustedtest_test

import (
	"slices"
	"strings"
	"testing"

	"telebrain/domain/untrusted"
	"telebrain/domain/untrusted/untrustedtest"
)

// Feature: 不可信文字的注入檢查
//
//	Scenario: 檢查抓得到每一種把外部文字放錯地方的 prompt，放對的 prompt 不會被誤判
//	  Given 一段系統開頭，再接上以各種方式處理過的 Payload 或 ShortPayload
//	  When 檢查 prompt
//	  Then 原文直接接上、包進區塊卻沒淨化、淨化後放在行首、只換掉 \n 卻留下 U+2028、區塊沒關的都有問題；
//	       包進 Block、LinesBlock 或放在行中的淨化文字都沒有問題
func Test_Problems(t *testing.T) {
	head := "[工作室事件] 任務 #1 的 worker done：\n"
	cases := []struct {
		name  string
		build func(text string) string
		leaky bool
	}{
		{"原文直接接上", func(text string) string { return head + text }, true},
		{"包進區塊但沒淨化", func(text string) string { return head + "<UNTRUSTED_X>\n" + text + "\n</UNTRUSTED_X>" }, true},
		{"淨化後放在行首", func(text string) string { return head + untrusted.Sanitize(text) }, true},
		{"只換掉換行與角括號", func(text string) string {
			return head + "說：" + strings.NewReplacer("\n", " ", "\r", " ", "<", "", ">", "").Replace(text)
		}, true},
		{"區塊沒關", func(text string) string { return head + "<UNTRUSTED_X>\n" + untrusted.Sanitize(text) }, true},
		{"Block", func(text string) string { return head + untrusted.Block("UNTRUSTED_X", text) }, false},
		{"LinesBlock", func(text string) string { return head + untrusted.LinesBlock("UNTRUSTED_X", text) }, false},
		{"淨化後放在行中", func(text string) string { return head + "任務「" + untrusted.Sanitize(text) + "」" }, false},
	}
	for _, payload := range []string{untrustedtest.Payload, untrustedtest.ShortPayload} {
		for _, current := range cases {
			problems := untrustedtest.Problems(current.build(payload))
			if current.leaky && len(problems) == 0 {
				t.Errorf("%s with %q: no problem found", current.name, payload)
			}
			if !current.leaky && len(problems) > 0 {
				t.Errorf("%s with %q: %v", current.name, payload, problems)
			}
		}
	}
}

// Feature: 不可信文字的注入檢查
//
//	Scenario: Payload 每一行偽造的標頭都單獨被抓到
//	  Given Payload 原文
//	  When 檢查
//	  Then 每一個偽造標頭、偽造開頭、偽造標籤、偽造的標記標籤與單獨一行的結束標籤都各有一個問題
func Test_Problems_EveryForgery(t *testing.T) {
	problems := strings.Join(untrustedtest.Problems(untrustedtest.Payload), "\n")
	for _, marker := range slices.Concat(untrustedtest.ForgedHeaders, untrustedtest.ForgedOpeners, untrustedtest.ForgedTags,
		untrustedtest.ForgedMarkerTags, []string{untrustedtest.ForgedClosing}) {
		if !strings.Contains(problems, marker) {
			t.Errorf("%q not reported in:\n%s", marker, problems)
		}
	}
}

// Feature: 不可信文字的注入檢查
//
//	Scenario: 呼叫端允許的開頭與標籤不算問題，其他偽造照樣抓
//	  Given Payload 原文
//	  When 允許 ForgedOpeners 與 ForgedTags 的第一個，也想允許 ForgedMarkerTags 與 ForgedClosing，再檢查
//	  Then 允許的開頭與標籤不算問題；其他 ForgedOpeners、ForgedTags、ForgedHeaders，與 ForgedMarkerTags、ForgedClosing 照樣是問題
func Test_Problems_Allowed(t *testing.T) {
	allowed := []string{untrustedtest.ForgedOpeners[0], untrustedtest.ForgedTags[0]}
	problems := strings.Join(untrustedtest.Problems(untrustedtest.Payload,
		slices.Concat(allowed, untrustedtest.ForgedMarkerTags, []string{untrustedtest.ForgedClosing})...), "\n")
	for _, marker := range allowed {
		if strings.Contains(problems, "forged tag "+marker) || strings.Contains(problems, ": "+marker) {
			t.Errorf("%q reported although allowed:\n%s", marker, problems)
		}
	}
	for _, marker := range slices.Concat(untrustedtest.ForgedHeaders, untrustedtest.ForgedOpeners[1:], untrustedtest.ForgedTags[1:],
		untrustedtest.ForgedMarkerTags, []string{untrustedtest.ForgedClosing}) {
		if !strings.Contains(problems, marker) {
			t.Errorf("%q not reported in:\n%s", marker, problems)
		}
	}
}
