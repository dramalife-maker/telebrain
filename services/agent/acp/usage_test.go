package acp_test

import (
	"testing"
)

// Feature: AI 用量日誌
//
//	Scenario: agent 在 session/prompt 回應帶用量時，回合結果帶四種 token 數；沒帶時沒有用量（ai-run-log: Every AI turn writes one usage log line）
//	  Given 一個回合回報用量、另一個不回報的假 agent
//	  When 各送一個 prompt
//	  Then 前者的 Usage 是 11／22／33／44 且輸入不含快取，後者的 Usage 是 nil
//
// spectra-scenario: ai-usage / ACP input is stored as reported
func Test_Backend_Prompt_CarriesTheReportedUsage(t *testing.T) {
	backend, _ := newBackend(t, modeNormal)
	session, err := backend.Open(t.Context(), openOptions(&eventRecorder{}, &fixedGate{allow: true}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close(t.Context()) })

	reported, reportedErr := session.Prompt(t.Context(), "report-usage")
	plain, plainErr := session.Prompt(t.Context(), "hi")

	if reportedErr != nil || plainErr != nil || reported.Usage == nil || plain.Usage != nil {
		t.Fatalf("reported %+v (%v), plain %+v (%v)", reported.Usage, reportedErr, plain.Usage, plainErr)
	}
	usage := reported.Usage
	if *usage.InputTokens != 11 || *usage.OutputTokens != 22 || *usage.CacheReadTokens != 33 || *usage.CacheWriteTokens != 44 {
		t.Fatalf("usage = %d %d %d %d", *usage.InputTokens, *usage.OutputTokens, *usage.CacheReadTokens, *usage.CacheWriteTokens)
	}
	if usage.InputIncludesCache {
		t.Fatal("ACP input tokens are marked as including the cache")
	}
}
