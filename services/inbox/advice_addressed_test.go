package inbox_test

import (
	"strings"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
)

// Feature: 快照標出對擁有者說的話
//
//	Scenario: 初次分析的快照用同一話題視窗裡的發言者判斷同名
//	  Given Power Lin 先前發過言（不是待分析的訊息），Paul 提到稱呼 Power
//	  When 跑一次建議
//	  Then 分析拿到的快照裡 Paul 那行標「群組裡有同名的人」
//
// spectra-scenario: inbox-proactive-advice / Same-name sender makes the alias uncertain
func Test_Advice_SnapshotSeesTheNamesakeOfTheTopic(t *testing.T) {
	fixture := newAdviceFixture(t)
	for id, line := range map[int64]struct {
		from, body string
		to         *domain.ToOwner
	}{
		1: {"Power Lin", "我先下班", nil},
		2: {"Paul", "Power 那邊要重做 mock", &domain.ToOwner{Kind: domain.AddressedByAlias, Alias: "Power"}},
	} {
		date := fixture.now.Add(-time.Duration(40-id) * time.Minute).Format(time.RFC3339)
		record := domain.Record{MessageID: id, ChatID: adviceChatID, Direction: domain.In, From: str(line.from), Date: date, Text: str(line.body), ToOwner: line.to}
		if _, err := fixture.store.Append(record); err != nil {
			t.Fatal(err)
		}
	}

	fixture.tick(t)

	if len(fixture.script.prompts) != 1 || !strings.Contains(fixture.script.prompts[0], "(ID: 2, inbound)（提到「Power」，群組裡有同名的人）: Power 那邊要重做 mock") {
		t.Fatalf("prompts %q", fixture.script.prompts)
	}
}
