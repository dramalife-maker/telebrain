package inbox_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
)

// counterpartFails is a tracked advice whose counterpart answered in a direct chat, with a check that fails until
// healthy; calls counts the checks.
func counterpartFails(t *testing.T) (fixture *adviceFixture, id int64, healthy *bool, calls *int) {
	t.Helper()
	fixture = newAdviceFixture(t)
	fixture.directChat()
	id = fixture.tracked(t, 600, "", fixture.now.Add(-2*time.Hour), fixture.now.Add(48*time.Hour))
	fixture.directMessage(t, counterpartID, counterpartID, 71, 1, "報價單如附件")
	healthy, calls = new(bool), new(int)
	fixture.script.reevaluat = func(context.Context, string, bool) (string, error) {
		*calls++
		switch {
		case *healthy:
			return resolvedJSON, nil
		case *calls%2 == 0:
			return "not json", nil
		}
		return "", errors.New("agent failed")
	}
	return fixture, id, healthy, calls
}

func (fixture *adviceFixture) ticks(t *testing.T, count int) {
	t.Helper()
	for range count {
		fixture.tick(t)
		fixture.now = fixture.now.Add(10 * time.Minute)
	}
}

// Feature: 別處回覆分析失敗
//
//	Scenario: 失敗的那批訊息不記為已檢查，下一個 tick 再試，成功就結案
//	  Given 追蹤建議，對方在私訊回覆
//	  When 第一次分析失敗，第二次回 resolved
//	  Then 第一次後沒有已檢查的訊息；第二次後結案
//
// spectra-scenario: inbox-tracking / Failed check is tried again
func Test_AdviceRunner_FailedCounterpartCheckIsTriedAgain(t *testing.T) {
	fixture, id, healthy, calls := counterpartFails(t)

	fixture.ticks(t, 1)
	first := domain.StoredTracking(fixture.batch(t, id).ResultJSON).Seen
	*healthy = true
	fixture.ticks(t, 1)

	if len(first) != 0 || *calls != 2 || fixture.batch(t, id).ResolvedAt == nil {
		t.Fatalf("seen after the failure %v, calls %d, batch %+v", first, *calls, fixture.batch(t, id))
	}
}

// Feature: 別處回覆分析失敗
//
//	Scenario: 同一批訊息失敗三次後記為已檢查，不再分析；建議仍開啟、下次提醒不變
//	  Given 追蹤建議，對方在私訊回覆
//	  When 分析一直失敗，跑五個 tick
//	  Then 只分析三次；訊息記為已檢查；建議開啟、提醒不變
//
// spectra-scenario: inbox-tracking / Third failure stops the checks
func Test_AdviceRunner_CounterpartChecksStopAtTheThirdFailure(t *testing.T) {
	fixture, id, _, calls := counterpartFails(t)
	remind := fixture.remindAt(t, id)

	fixture.ticks(t, 2)
	early := domain.StoredTracking(fixture.batch(t, id).ResultJSON).Seen
	fixture.ticks(t, 3)

	batch := fixture.batch(t, id)
	if len(early) != 0 || *calls != 3 || !batch.Open() || !fixture.remindAt(t, id).Equal(remind) ||
		!slices.Equal(domain.StoredTracking(batch.ResultJSON).Seen, []string{domain.SeenKey(counterpartID, 71)}) {
		t.Fatalf("seen early %v, calls %d, result %s", early, *calls, *batch.ResultJSON)
	}
}

// Feature: 別處回覆分析失敗
//
//	Scenario: 失敗次數以那批訊息計：新訊息進來後的那一批重新有三次
//	  Given 同一批已失敗兩次
//	  When 對方又回一則，再跑五個 tick
//	  Then 新的一批分析三次後停止，兩則都記為已檢查
func Test_AdviceRunner_CounterpartFailuresCountByTheMessagesChecked(t *testing.T) {
	fixture, id, _, calls := counterpartFails(t)
	fixture.ticks(t, 2)
	fixture.directMessage(t, counterpartID, counterpartID, 72, 0, "補充一下")

	fixture.ticks(t, 5)

	seen := domain.StoredTracking(fixture.batch(t, id).ResultJSON).Seen
	if *calls != 5 || !slices.Equal(seen, []string{domain.SeenKey(counterpartID, 71), domain.SeenKey(counterpartID, 72)}) {
		t.Fatalf("calls %d, seen %v", *calls, seen)
	}
}
