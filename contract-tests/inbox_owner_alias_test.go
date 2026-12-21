package contracttests

import (
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: 稱呼標記群組訊息
//
//	Scenario: 白名單群組裡只提稱呼的訊息標記為 alias，分析的 prompt 看得到標記與稱呼
//	  Given 稱呼 ["Power"]、開了主動建議
//	  When 群組先來一則無關訊息，再來一則只叫名字的訊息
//	  Then 只有後者被擷取且 to_owner 為 alias；prompt 含（提到你：Power）、稱呼與今天日期
//
// spectra-scenario: inbox-proactive-advice / Message naming the owner is marked
func Test_Inbox_Advice_OwnerAliasIsMarked(t *testing.T) {
	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID}, func(config map[string]any) {
		config["inbox"].(map[string]any)["owner_aliases"] = []string{"Power"}
	})

	feed.Push(
		harness.ObservedText(600, inboxGroupID, true, "午餐吃什麼", false),
		harness.ObservedText(601, inboxGroupID, true, "power 那邊要重做 mock", false),
	)
	rows := inst.WaitChatJSONL(t, inboxGroupID, 2, eventTimeout)
	forceAdviceTick(ctx, t, inst)
	prompt := inst.Agent.WaitPrompt(t, "inbox discussion advisor", adviceTimeout)

	to, _ := rows[1]["to_owner"].(map[string]any)
	if len(rows) != 2 || rows[0]["to_owner"] != nil || rows[1]["message_id"] != float64(601) || to["kind"] != "alias" || to["alias"] != "Power" {
		t.Fatalf("captured %v", rows)
	}
	for _, want := range []string{"(ID: 601, inbound)（提到你：Power）: power 那邊要重做 mock", "Also called: Power", "Today is "} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	_ = waitAdviceNotice(t, inst)
}
