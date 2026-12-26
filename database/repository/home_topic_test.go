package repository

import (
	"testing"
	"time"

	"telebrain/domain/hometopic"
)

// Feature: 主場主題的儲存
//
//	Scenario: 換新主題時舊的退掉；退掉與被拒可以重複記；別種主題的編號不會被改；聊天之間互不影響
//	  Given 聊天 1001 的工作室主題 312
//	  When 換成 315、退掉 315 兩次、記兩次被拒（第二次帶建好卻寫不進去的 316）、用別種主題的編號啟用與退掉
//	  Then 312、315、316 都是舊的工作室主題；被拒只留後一次的時間；別種的編號回錯而且原樣留著；聊天 1002 是空的
//
// spectra-scenario: telegram-home-topics / Refused creation is not repeated for 6 hours
// spectra-scenario: telegram-home-topics / Owner deleted a topic
func Test_HomeTopics_KeepFormerTopicsAndTheLastRefusal(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	topics := NewHomeTopicRepository(db)
	first, second := heartbeatClock(10, 0), heartbeatClock(16, 1)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(topics.Activate(ctx, 1001, hometopic.Studio, 312, first))
	must(topics.Activate(ctx, 1001, hometopic.Inbox, 314, first))
	must(topics.Activate(ctx, 1001, hometopic.Studio, 315, second))
	must(topics.Activate(ctx, 1001, hometopic.Studio, 315, second))
	replaced, listErr := topics.List(ctx, 1001)
	must(listErr)
	must(topics.Retire(ctx, 1001, hometopic.Studio, 315, second))
	must(topics.Retire(ctx, 1001, hometopic.Studio, 315, second))
	must(topics.Refuse(ctx, 1001, hometopic.Studio, 0, first))
	must(topics.Refuse(ctx, 1001, hometopic.Studio, 316, second))

	activateErr := topics.Activate(ctx, 1001, hometopic.Studio, 314, second)
	retireErr := topics.Retire(ctx, 1001, hometopic.Studio, 314, second)
	listed, err := topics.List(ctx, 1001)
	other, otherErr := topics.List(ctx, 1002)

	if activateErr == nil || retireErr == nil || err != nil || otherErr != nil || len(other) != 0 {
		t.Fatalf("activate %v, retire %v, list %v %v, other chat %v", activateErr, retireErr, err, otherErr, other)
	}
	assertTopics(t, replaced, map[int64]hometopic.Status{312: hometopic.Retired, 314: hometopic.Active, 315: hometopic.Active}, time.Time{})
	assertTopics(t, listed, map[int64]hometopic.Status{
		312: hometopic.Retired, 314: hometopic.Active, 315: hometopic.Retired, 316: hometopic.Retired, 0: hometopic.Refused,
	}, second)
}

// assertTopics checks the status of every listed topic by its thread id, and the time of the refusal, whose id is 0.
func assertTopics(t *testing.T, listed []hometopic.Topic, want map[int64]hometopic.Status, refusedAt time.Time) {
	t.Helper()
	if len(listed) != len(want) {
		t.Fatalf("listed %+v, want %v", listed, want)
	}
	for _, topic := range listed {
		if want[topic.ThreadID] != topic.Status || (topic.Status == hometopic.Refused && !topic.CreatedAt.Equal(refusedAt)) {
			t.Errorf("topic %+v, want %v at %v", topic, want[topic.ThreadID], refusedAt)
		}
	}
}
