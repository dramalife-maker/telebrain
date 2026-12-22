package inbox_test

import (
	"testing"
	"time"

	"telebrain/domain/inbox"
)

// Feature: 沒點名擁有者的群組訊息不出建議
//
//	Scenario: 只有同一個人、同一個話題、@ 之前 10 分鐘內的沒點名群組訊息，和 @ 回覆的那則，會被那則點名的訊息帶進來；標記只在記憶體
//	  Given bob 在 @ 擁有者之前寫的各種訊息：10 分鐘內、11 分鐘前、別的話題、@ 之後、別人寫的、沒有 group 標記的舊紀錄，與 @ 回覆的 amy 的訊息
//	  When WithLeadIns
//	  Then 只有 10 分鐘內那則與被回覆的那則標成 lead_in；原本的紀錄沒有被改
func Test_WithLeadIns_TakesInOnlyWhatTheSameSenderJustWrote(t *testing.T) {
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	record := func(id int64, from string, fromID int64, minutesBefore int, thread *string) inbox.Record {
		text := "內容"
		return inbox.Record{MessageID: id, ChatID: -1, ThreadID: thread, Direction: inbox.In, From: &from, FromID: fromID,
			Date: at.Add(-time.Duration(minutesBefore) * time.Minute).Format(time.RFC3339), Text: &text, Group: true}
	}
	other := "9"
	replyTo := int64(1)
	records := []inbox.Record{
		record(1, "amy", 7, 30, nil),
		record(2, "bob", 42, 10, nil),
		record(3, "bob", 42, 11, nil),
		record(4, "bob", 42, 5, &other),
		record(5, "amy", 7, 3, nil),
		record(8, "bob", 42, -1, nil),
	}
	old := record(6, "bob", 0, 2, nil)
	old.Group = false
	records = append(records, old)
	mention := record(7, "bob", 42, 0, nil)
	mention.ToOwner, mention.ReplyTo = &inbox.ToOwner{Kind: inbox.AddressedByMention}, &replyTo
	records = append(records, mention)

	marked := inbox.WithLeadIns(records)

	takenIn := map[int64]bool{}
	for _, record := range marked {
		if record.ToOwner != nil && record.ToOwner.Kind == inbox.AddressedByLeadIn {
			takenIn[record.MessageID] = true
		}
	}
	if len(takenIn) != 2 || !takenIn[1] || !takenIn[2] || records[0].ToOwner != nil || records[1].ToOwner != nil {
		t.Fatalf("taken in %v", takenIn)
	}
}
