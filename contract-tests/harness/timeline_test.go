package harness

import (
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/internal/agentscript"
)

// Feature: 失敗時的時間序列
//
//	Scenario: 使用者更新、bot 呼叫與 agent 紀錄依發生時間合併成一份清單，每行帶相對首筆的毫秒偏移（task-extraction-flake-repro: Task extraction fallback is verified deterministically）
//	  Given 時間交錯的一則使用者訊息、兩個 bot 呼叫與兩筆 agent 紀錄（來源各自的清單不是依時間排列）
//	  When 格式化時間序列
//	  Then 行依時間排列，來源標籤與內容正確，偏移從 0 起算
func Test_FormatTimeline_MergesSourcesByTime(t *testing.T) {
	start := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	at := func(milliseconds int) time.Time { return start.Add(time.Duration(milliseconds) * time.Millisecond) }
	inbound := []Inbound{{At: at(0), ChatID: "1001", Text: "/task 做事"}}
	requests := []BotRequest{
		{Method: "sendMessage", Params: map[string]any{"chat_id": float64(1001), "text": "已開新 topic"}, At: at(30)},
		{Method: "createForumTopic", Params: map[string]any{"chat_id": float64(1001), "name": "做事"}, At: at(12)},
	}
	log := []agentscript.LogEntry{
		{Kind: agentscript.KindPrompt, Session: "s2", Text: "做事", AtNanos: at(45).UnixNano()},
		{Kind: agentscript.KindPrompt, Session: "s1", Text: "從使用者的 /task 說明中抽出", AtNanos: at(5).UnixNano()},
	}

	lines := strings.Split(FormatTimeline(inbound, requests, log), "\n")

	want := []string{
		"+     0.0ms user  said chat=1001 thread= \"/task 做事\"",
		"+     5.0ms agent prompt session=s1 text=\"從使用者的 /task 說明中抽出\"",
		"+    12.0ms bot   createForumTopic chat=1001 name=\"做事\"",
		"+    30.0ms bot   sendMessage chat=1001 text=\"已開新 topic\"",
		"+    45.0ms agent prompt session=s2 text=\"做事\"",
	}
	if len(lines) != len(want) {
		t.Fatalf("lines = %q", lines)
	}
	for index := range want {
		if lines[index] != want[index] {
			t.Fatalf("line %d = %q, want %q", index, lines[index], want[index])
		}
	}
}
