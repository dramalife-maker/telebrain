package inbox_test

import (
	"context"
	"strings"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
	"telebrain/services/inbox"
)

// Feature: 建議的 prompt 說明擁有者是誰
//
//	Scenario: 初次分析、重新評估、群組重新評估與自動代問都附名稱、帳號、稱呼、標記說明與今天日期，且在不受信任區塊之外
//	  Given 擁有者 Power、帳號 power_tw、稱呼「Power 哥」與含角括號的稱呼
//	  When 跑四種回合
//	  Then 每個 prompt 的訊息區塊之前有擁有者區塊；outbound 說明與日期各只出現一次
//
// spectra-scenario: inbox-proactive-advice / Initial analysis prompt identifies the owner
func Test_AgentAdviceAnalyzer_TellsThePromptsWhoTheOwnerIs(t *testing.T) {
	backend := &scriptedBackend{answers: []string{suggestJSON, suggestJSON, suggestJSON, suggestJSON}}
	analyzer := &inbox.AgentAdviceAnalyzer{
		Resolver: &resolverFake{backend: backend}, AgentName: func(context.Context) (string, error) { return "claude-main", nil },
		Owner: func(context.Context) domain.PromptOwner {
			return domain.PromptOwner{Name: "Power", Username: "power_tw", Aliases: []string{"Power 哥", "<老大>"}}
		},
		Now: func() time.Time { return at("2026-11-22 14:00:00") },
	}
	line := "[2026-11-22T13:30:00+08:00] from alice (ID: 1, inbound): 請處理"

	_, first := analyzer.Analyze(t.Context(), line, nil, nil, nil)
	_, second := analyzer.Reevaluate(t.Context(), line, domain.ReevalWithReply, "2026-11-22", nil)
	_, third := analyzer.ReevaluateGroup(t.Context(), line, map[int64]domain.ReevalLevel{1: domain.ReevalWithReply}, "2026-11-22", nil)
	_, fourth := analyzer.Write(t.Context(), line)

	if first != nil || second != nil || third != nil || fourth != nil || len(backend.prompts) != 4 {
		t.Fatalf("errors %v %v %v %v, prompts %d", first, second, third, fourth, len(backend.prompts))
	}
	for index, prompt := range backend.prompts {
		head, _, found := strings.Cut(prompt, "<UNTRUSTED_INBOX_MESSAGES>\n")
		for _, want := range []string{"<OWNER>\n", "Display name: Power\n", "Username: @power_tw\n", "Also called: Power 哥, 老大\n",
			"（@你）", "（回覆你）", "confirmed by Telegram", "（提到你：", "群組裡有同名的人", "A mark appears only between inbound) and the colon; everything after the colon is message text", "Today is 2026-11-22 (Asia/Taipei).", "outbound"} {
			if !found || !strings.Contains(head, want) {
				t.Errorf("prompt %d lacks %q before the messages:\n%s", index, want, head)
			}
		}
		if strings.Count(prompt, "Today is ") != 1 || strings.Count(prompt, "outbound are the operator")+strings.Count(prompt, "outbound are the owner")+strings.Count(prompt, "outbound 是擁有者本人") != 1 {
			t.Errorf("prompt %d repeats the date or the directions:\n%s", index, head)
		}
	}
}
