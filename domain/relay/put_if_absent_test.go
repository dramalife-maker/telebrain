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

// Feature: 回覆佇列
//
//	Scenario: 心跳的回覆只在自己的 thread 底下找得到，也拿不到別人的（heartbeat: Heartbeat runs in its own short-lived session）
//	  Given 主對話與心跳各排了一則回覆
//	  When 以心跳 thread 取兩次、再以沒有 thread 取；另一輪只排心跳的回覆，以主對話取
//	  Then 心跳只取到自己的一次；主對話的還在；主對話取不到心跳的
func Test_Relay_HeartbeatReplyIsKeptApart(t *testing.T) {
	queue := relay.New()
	beat := relay.HeartbeatThread
	queue.Put("1", nil, "主對話", "plain")
	queue.Put("1", &beat, "心跳", "plain")

	first, _ := queue.Pop("1", &beat)
	_, again := queue.Pop("1", &beat)
	main, _ := queue.Pop("1", nil)
	queue.Put("1", &beat, "只有心跳", "plain")
	_, leaked := queue.Pop("1", nil)

	if first.Text != "心跳" || again || main.Text != "主對話" || leaked {
		t.Fatalf("first %q, again %v, main %q, leaked %v", first.Text, again, main.Text, leaked)
	}
}
