package relay_test

import (
	"testing"

	"telebrain/domain/relay"
)

// Feature: 回覆 relay
//
//	Scenario: PutIfAbsent 只在該話題沒有排隊中的回覆時寫入（go-heartbeat-followups: Followup parity）
//	  Given 話題 7 已有排隊的回覆、話題 8 沒有
//	  When 對兩個話題各 PutIfAbsent 一次
//	  Then 話題 7 回 false 且原回覆不變；話題 8 回 true 並可取出
func Test_Relay_PutIfAbsent(t *testing.T) {
	queue := relay.New()
	seven, eight := stringPointer("7"), stringPointer("8")
	queue.Put("c", seven, "first", "plain")

	skipped := queue.PutIfAbsent("c", seven, "second", "plain")
	written := queue.PutIfAbsent("c", eight, "third", "plain")

	keptReply, _ := queue.Pop("c", seven)
	newReply, _ := queue.Pop("c", eight)
	if skipped || !written || keptReply.Text != "first" || newReply.Text != "third" {
		t.Fatalf("skipped %v, written %v, kept %q, new %q", skipped, written, keptReply.Text, newReply.Text)
	}
}
