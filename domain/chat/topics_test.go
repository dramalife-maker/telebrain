package chat_test

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"telebrain/domain/chat"
)

func topicClock() func() time.Time {
	var mutex sync.Mutex
	current := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	return func() time.Time {
		mutex.Lock()
		defer mutex.Unlock()
		current = current.Add(time.Minute)
		return current
	}
}

func threadOf(id int) *string {
	text := strconv.Itoa(id)
	return &text
}

// Feature: 話題紀錄
//
//	Scenario: 最近看到的排最前面，同一話題只有一筆，知道的名稱不被沒帶名稱的訊息蓋掉；General 的話題 ID 是 nil；各聊天分開（home-thread-picker: Topics of the home group are recorded）
//	  Given 空的紀錄
//	  When 依序記下話題 42（名稱「報價」）、General、話題 99、另一個聊天的話題 7，再記一次沒帶名稱的話題 42
//	  Then 家用群組依序是 42（名稱仍是「報價」、時間是最後一次）、99、General；另一個聊天只有 7
func Test_TopicRecord_KeepsEachTopicOnceMostRecentFirst(t *testing.T) {
	record := chat.NewTopicRecord(topicClock())

	record.Record(-100, threadOf(42), "報價")
	record.Record(-100, nil, "")
	record.Record(-100, threadOf(99), "")
	record.Record(-200, threadOf(7), "")
	record.Record(-100, threadOf(42), "")

	home, other := record.Topics(-100), record.Topics(-200)
	if len(home) != 3 || len(other) != 1 || *other[0].ThreadID != "7" {
		t.Fatalf("home %+v, other %+v", home, other)
	}
	if *home[0].ThreadID != "42" || home[0].Name == nil || *home[0].Name != "報價" || *home[1].ThreadID != "99" || home[1].Name != nil || home[2].ThreadID != nil {
		t.Fatalf("home topics %+v", home)
	}
	if !home[0].LastSeenAt.After(home[1].LastSeenAt) || !home[1].LastSeenAt.After(home[2].LastSeenAt) {
		t.Fatalf("times %v %v %v", home[0].LastSeenAt, home[1].LastSeenAt, home[2].LastSeenAt)
	}
}

// Feature: 話題紀錄
//
//	Scenario: 超過 50 個話題時丟掉最久沒看到的（home-thread-picker: Topics of the home group are recorded）
//	  Given 已記下 50 個話題，之後又看到最早的那一個
//	  When 再記下一個新話題
//	  Then 仍是 50 個；被丟掉的是此時最久沒看到的第二個話題
func Test_TopicRecord_DropsTheLeastRecentlySeenBeyondFifty(t *testing.T) {
	record := chat.NewTopicRecord(topicClock())
	for id := 1; id <= 50; id++ {
		record.Record(-100, threadOf(id), "")
	}
	record.Record(-100, threadOf(1), "")

	record.Record(-100, threadOf(51), "")

	seen := map[string]bool{}
	for _, topic := range record.Topics(-100) {
		seen[*topic.ThreadID] = true
	}
	if len(seen) != 50 || !seen["1"] || !seen["51"] || seen["2"] {
		t.Fatalf("%d topics, has 1 %v, 51 %v, 2 %v", len(seen), seen["1"], seen["51"], seen["2"])
	}
}
