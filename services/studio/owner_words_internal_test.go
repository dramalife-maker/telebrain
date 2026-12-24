package studio

import (
	"testing"

	studiodomain "telebrain/domain/studio"
	"telebrain/domain/untrusted"
)

// Feature: worker 認得擁有者自己的話
//
//	Scenario: 輸出已清掉、只剩事件摘要時，送給 worker 的擁有者選擇與話一樣以方括號標頭開頭
//	  Given 擁有者選了含角括號的選項的回答摘要、在任務頁回答的回答摘要、擁有者要接著做的排隊摘要、別的摘要
//	  When 從摘要組出要送給 worker 的話
//	  Then 選項的摘要變成 AnswerPrompt（標籤淨化）；接著做的摘要變成 OwnerToWorkerPrompt 接擁有者的原話；其他摘要原樣；
//	       摘要本身的文字不變
func Test_OwnerWordsOfSummaries(t *testing.T) {
	label := "全部<保留>"
	answers := map[string]string{
		answeredSummary(label): studiodomain.AnswerPrompt(untrusted.Of(label)),
		answeredSummary("「留」"): studiodomain.AnswerPrompt(untrusted.Of("「留」")),
		"擁有者在任務頁回答":            "擁有者在任務頁回答",
	}
	for summary, want := range answers {
		if got := answerOfSummary(summary); got != want {
			t.Errorf("answerOfSummary(%q) = %q, want %q", summary, got, want)
		}
	}
	words := map[string]string{
		reopenedSummary("再補上預設值\n第二行"): studiodomain.OwnerToWorkerPrompt("再補上預設值\n第二行"),
		"排隊中": "排隊中",
	}
	for summary, want := range words {
		if got := ownerWordsOfSummary(summary); got != want {
			t.Errorf("ownerWordsOfSummary(%q) = %q, want %q", summary, got, want)
		}
	}
	if answeredSummary(label) != "擁有者選了「全部<保留>」" || reopenedSummary("再補") != "擁有者要接著做：再補" {
		t.Errorf("summaries %q %q", answeredSummary(label), reopenedSummary("再補"))
	}
}
