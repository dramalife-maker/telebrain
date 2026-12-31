package inbox_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
)

// topicLookup answers the topic title of a topic id from titles and records every ask.
type topicLookup struct {
	mutex  sync.Mutex
	titles map[int]string
	asked  []int
}

func (lookup *topicLookup) TopicTitle(_ context.Context, _ int64, topicID int) (string, bool) {
	lookup.mutex.Lock()
	defer lookup.mutex.Unlock()
	lookup.asked = append(lookup.asked, topicID)
	title, found := lookup.titles[topicID]
	return title, found
}

func (lookup *topicLookup) count() int {
	lookup.mutex.Lock()
	defer lookup.mutex.Unlock()
	return len(lookup.asked)
}

// captureInTopic stores a message of the whitelisted chat in topic thread, which carries no topic title.
func (fixture *adviceFixture) captureInTopic(t *testing.T, id int64, minutesAgo int, thread string) {
	t.Helper()
	date := fixture.now.Add(-time.Duration(minutesAgo) * time.Minute).Format(time.RFC3339)
	record := domain.Record{MessageID: id, ChatID: adviceChatID, ThreadID: &thread, Direction: domain.In, From: str("alice"), Date: date, ChatTitle: str("工作群"), Text: str("@alice 請處理 " + thread)}
	if _, err := fixture.store.Append(record); err != nil {
		t.Fatal(err)
	}
}

// Feature: 主動建議
//
//	Scenario: 來源 topic 缺名稱時，送出前經 user client 查到名稱，標籤帶入並存起來（go-remaining-parity: Advice source labels look up topic names）
//	  Given 話題 6 的請求，儲存的 topic 名稱是空的；user client 回 6 的名稱為「報價」
//	  When tick
//	  Then 通知的來源是「工作群 › 報價」；批次存了 topic 名稱「報價」
func Test_AdviceRunner_LooksUpAMissingTopicName(t *testing.T) {
	fixture := newAdviceFixture(t)
	lookup := &topicLookup{titles: map[int]string{6: "報價"}}
	fixture.runner.Topics = lookup
	fixture.captureInTopic(t, 600, 30, "6")

	delivered := fixture.tick(t)

	notices := fixture.chat.notices()
	active := fixture.active(t)
	if delivered != 1 || len(notices) != 1 || !strings.Contains(notices[0].text, "\n工作群 › 報價 · A-") {
		t.Fatalf("delivered %d, notices %+v", delivered, notices)
	}
	if len(active) != 1 || active[0].SourceThreadTitle == nil || *active[0].SourceThreadTitle != "報價" || lookup.count() != 1 {
		t.Fatalf("batch %+v, lookups %d", active, lookup.count())
	}
}

// Feature: 主動建議
//
//	Scenario: 查不到名稱時仍送出，標籤退回既有的 id 寫法；不在話題裡或名稱已存在時不查（go-remaining-parity: Advice source labels look up topic names）
//	  Given user client 查不到話題 6；另有不在話題裡的請求；另有已存名稱的話題
//	  When tick
//	  Then 話題 6 的通知標籤是「話題 6（名稱暫時無法取得）」且批次沒有 topic 名稱；沒有 topic 的請求不查；已有名稱的不查
func Test_AdviceRunner_TopicLookupFallsBackAndSkipsWhatItDoesNotNeed(t *testing.T) {
	missing := newAdviceFixture(t)
	missing.runner.Topics = &topicLookup{}
	missing.captureInTopic(t, 601, 30, "6")
	missing.tick(t)

	plain := newAdviceFixture(t)
	plainLookup := &topicLookup{titles: map[int]string{0: "x"}}
	plain.runner.Topics = plainLookup
	plain.capture(t, domain.In, 602, 30, "@alice 請處理")
	plain.tick(t)

	named := newAdviceFixture(t)
	namedLookup := &topicLookup{titles: map[int]string{6: "不該用到"}}
	named.runner.Topics = namedLookup
	thread, title := "6", "既有名稱"
	record := domain.Record{MessageID: 603, ChatID: adviceChatID, ThreadID: &thread, ThreadTitle: &title, Direction: domain.In, From: str("alice"), Date: named.now.Add(-30 * time.Minute).Format(time.RFC3339), ChatTitle: str("工作群"), Text: str("@alice 請處理")}
	if _, err := named.store.Append(record); err != nil {
		t.Fatal(err)
	}
	named.tick(t)

	missingNotices := missing.chat.notices()
	if len(missingNotices) != 1 || !strings.Contains(missingNotices[0].text, "\n工作群 › 話題 6（名稱暫時無法取得） · A-") {
		t.Fatalf("missing notices %+v", missingNotices)
	}
	if batches := missing.active(t); len(batches) != 1 || batches[0].SourceThreadTitle != nil {
		t.Fatalf("missing batches %+v", batches)
	}
	namedNotices := named.chat.notices()
	if plainLookup.count() != 0 || namedLookup.count() != 0 || len(namedNotices) != 1 || !strings.Contains(namedNotices[0].text, "工作群 › 既有名稱") {
		t.Fatalf("plain lookups %d, named lookups %d, notices %+v", plainLookup.count(), namedLookup.count(), namedNotices)
	}
}

// Feature: 主動建議
//
//	Scenario: 每次 tick 最多送 3 批，所以查詢最多 3 次（go-remaining-parity: Advice source labels look up topic names）
//	  Given 4 個話題各有一則請求，user client 都查得到
//	  When tick 一次，再 tick 一次
//	  Then 第一次送 3 則、查詢 3 次；第二次送第 4 則、累計查詢 4 次
func Test_AdviceRunner_TopicLookupsAreBoundedPerTick(t *testing.T) {
	fixture := newAdviceFixture(t)
	lookup := &topicLookup{titles: map[int]string{1: "一", 2: "二", 3: "三", 4: "四"}}
	fixture.runner.Topics = lookup
	for index, thread := range []string{"1", "2", "3", "4"} {
		fixture.captureInTopic(t, int64(610+index), 40-index, thread)
	}

	first := fixture.tick(t)
	afterFirst := lookup.count()
	second := fixture.tick(t)

	if first != 3 || afterFirst != 3 || second != 1 || lookup.count() != 4 {
		t.Fatalf("delivered %d then %d, lookups %d then %d", first, second, afterFirst, lookup.count())
	}
}
