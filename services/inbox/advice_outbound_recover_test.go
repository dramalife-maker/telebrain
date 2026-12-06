package inbox_test

import (
	"testing"
	"time"

	domain "telebrain/domain/inbox"
)

// Feature: 建議一鍵代發
//
//	Scenario: 啟動時超過 5 分鐘仍是 pending 的送出改成 failed，剛開始的不動
//	  Given 一則已送出的建議有 6 分鐘前與 1 分鐘前的 pending 送出
//	  When 以這個 repository 作為 Outbound 執行 Recover
//	  Then 前者 failed，後者仍 pending
func Test_AdviceRunner_Recover_EndsStalePendingSends(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.capture(t, domain.In, 1, 30, "請報價")
	fixture.tick(t)
	id := fixture.active(t)[0].ID
	begin := func(text string, at time.Time) int64 {
		sent, _, err := fixture.outbound.Begin(t.Context(), domain.NewOutbound{AdviceID: id, Origin: domain.OutboundManual, Kind: domain.OutboundDraft, Text: text, ChatID: adviceChatID}, at)
		if err != nil {
			t.Fatal(err)
		}
		return sent
	}
	old, recent := begin("舊的", fixture.now.Add(-6*time.Minute)), begin("新的", fixture.now.Add(-time.Minute))
	fixture.runner.Outbound = fixture.outbound

	fixture.runner.Recover(t.Context())

	records, err := fixture.outbound.ListForAdvice(t.Context(), id)
	statuses := map[int64]string{}
	for _, record := range records {
		statuses[record.ID] = record.Status
	}
	if err != nil || statuses[old] != domain.OutboundFailed || statuses[recent] != domain.OutboundPending {
		t.Fatalf("err %v, statuses %v", err, statuses)
	}
}
