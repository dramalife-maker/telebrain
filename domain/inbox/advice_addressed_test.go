package inbox_test

import (
	"encoding/json"
	"strings"
	"testing"

	"telebrain/domain/inbox"
)

func addressedRecord(id int64, from, body string, to *inbox.ToOwner) inbox.Record {
	return inbox.Record{MessageID: id, ChatID: -100, Direction: inbox.In, From: &from, Date: "2026-11-22T13:00:00+08:00", Text: &body, ToOwner: to}
}

var (
	toMention = &inbox.ToOwner{Kind: inbox.AddressedByMention}
	toReply   = &inbox.ToOwner{Kind: inbox.AddressedByReply}
	toAlias   = &inbox.ToOwner{Kind: inbox.AddressedByAlias, Alias: "Power"}
)

// Feature: 快照標出對擁有者說的話
//
//	Scenario: 三種標記接在方向之後；沒有欄位的舊紀錄與外送紀錄沒有標記；帶標記的行仍認得出方向與訊息
//	  Given Paul 的三則訊息、一則舊紀錄、一則外送
//	  When 組快照
//	  Then 各行依規則標記，快照解析照常
//
// spectra-scenario: inbox-proactive-advice / Marks in the snapshot
func Test_SnapshotLines_MarkWhatIsAddressedToTheOwner(t *testing.T) {
	var old inbox.Record
	if err := json.Unmarshal([]byte(`{"message_id":4,"chat_id":-100,"direction":"in","from":"Paul","date":"2026-11-22T13:00:00+08:00","text":"舊的"}`), &old); err != nil {
		t.Fatal(err)
	}
	mine := addressedRecord(5, "me", "好", toMention)
	mine.Direction = inbox.Out
	records := []inbox.Record{addressedRecord(1, "Paul", "看一下", toMention), addressedRecord(2, "Paul", "好喔", toReply), addressedRecord(3, "Paul", "power 那邊", toAlias), old, mine}

	var lines []string
	for _, record := range records {
		lines = append(lines, record.FormatLine(100))
	}

	for index, want := range []string{"(ID: 1, inbound)（@你）: 看一下", "(ID: 2, inbound)（回覆你）: 好喔", "(ID: 3, inbound)（提到你：Power）: power 那邊", "(ID: 4, inbound): 舊的", "(ID: 5, outbound): 好"} {
		if !strings.HasSuffix(lines[index], want) {
			t.Errorf("line %d = %q, want …%q", index, lines[index], want)
		}
	}
	for _, line := range lines[:4] {
		if !inbox.SnapshotLineIsInboundAnchor(line) {
			t.Errorf("not read as inbound: %q", line)
		}
	}
}

// Feature: 快照標出對擁有者說的話
//
//	Scenario: 同一聊天有別人名字含該稱呼時，稱呼標記改為不確定；自己的名字不算
//	  Given 發言者 Power Lin 也在對話裡
//	  When 組含稱呼訊息的快照
//	  Then Paul 那行標「群組裡有同名的人」；只有本人名字含稱呼時照常標記
//
// spectra-scenario: inbox-proactive-advice / Same-name sender makes the alias uncertain
func Test_SnapshotLines_SameNameMakesTheAliasUncertain(t *testing.T) {
	paul, namesake := addressedRecord(1, "Paul", "Power 那邊", toAlias), addressedRecord(2, "POWER Lin", "我在", nil)

	together, _, _ := inbox.SnapshotFromAnchorRecords([]*inbox.Record{&paul, &namesake})
	self := addressedRecord(3, "Power Lin", "叫 Power 來", toAlias)
	alone, _, _ := inbox.SnapshotFromAnchorRecords([]*inbox.Record{&self})

	if !strings.Contains(together, "(ID: 1, inbound)（提到「Power」，群組裡有同名的人）: Power 那邊") || !strings.Contains(alone, "（提到你：Power）") {
		t.Fatalf("together %q\nalone %q", together, alone)
	}
}

// Feature: 快照標出對擁有者說的話
//
//	Scenario: 重新評估與群組輸入的新訊息行也帶標記
//	  Given 一則 @ 擁有者的新訊息
//	  When 組兩種重新評估輸入
//	  Then 兩者的該行都有（@你）
func Test_ReevalInputs_CarryTheMarks(t *testing.T) {
	watermark := int64(0)
	record := addressedRecord(1, "Paul", "看一下", toMention)
	batch := inbox.AdviceBatch{ID: 1, SourceChatID: -100, ReevalWatermark: &watermark}

	single := batch.BuildReevalInput([]inbox.Record{record}, true)
	group := inbox.BuildGroupReevalInput([]inbox.AdviceBatch{batch}, []*inbox.Record{&record})

	if !strings.Contains(single, "(ID: 1, inbound)（@你）: 看一下") || !strings.Contains(group, "(message_id: 1, inbound)（@你）: 看一下") {
		t.Fatalf("single %q\ngroup %q", single, group)
	}
}
