package draft_test

import (
	"errors"
	"strings"
	"testing"

	"telebrain/application/scheduledraft"
)

// Feature: 助理顯示名稱
//
//	Scenario: 排程草稿回給控制台的失敗訊息用顯示名稱，問 agent 的提示不含它（assistant-display-name: Operator-facing text uses the display name）
//	  Given 顯示名稱「小美」
//	  When 分別讓 agent 失敗、拒絕、回沒有 JSON 的文字、成功
//	  Then 訊息以「小美」稱呼；提示沒有「小美」
//
// spectra-scenario: assistant-display-name / Agents do not learn the name
func Test_DraftSchedule_DisplayName_Table(t *testing.T) {
	tests := []struct {
		name    string
		answer  string
		failure error
		want    string
	}{
		{name: "agent fails", failure: errors.New("boom"), want: "小美執行失敗"},
		{name: "agent declines", answer: `{"error":"看不出時間"}`, want: "小美沒有整理出可用的排程：看不出時間"},
		{name: "no JSON", answer: "沒有", want: "小美沒有整理出可用的排程：輸出沒有完整 JSON 物件"},
		{name: "accepted", answer: static},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture(testCase.answer)
			f.settings.Result.Config.Brain.DisplayName = "小美"
			f.drafter.failure = testCase.failure

			_, err := f.command.Handle(t.Context(), "提醒我")

			var failure *scheduledraft.Failure
			got := ""
			if errors.As(err, &failure) {
				got = failure.Message
			}
			if got != testCase.want || len(f.drafter.prompts) != 1 || strings.Contains(f.drafter.prompts[0], "小美") {
				t.Fatalf("message %q (%v)", got, err)
			}
		})
	}
}
