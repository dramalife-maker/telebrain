package repository

import (
	"testing"
	"time"

	"telebrain/domain/inbox"
)

func manualDraft(adviceID int64, text, key string) inbox.NewOutbound {
	reply := int64(9001)
	return inbox.NewOutbound{AdviceID: adviceID, Origin: inbox.OutboundManual, Kind: inbox.OutboundDraft, Text: text, ChatID: -100, ThreadKey: "42", ReplyToMessageID: &reply, IdempotencyKey: key}
}

// Feature: 建議一鍵代發
//
//	Scenario: 先記 pending、成功改 sent 並填訊息 id、失敗改 failed 只留代碼
//	  Given 一則已送出的建議
//	  When 記錄兩次送出，一次成功一次失敗
//	  Then 依序列出兩筆：目的地、回覆對象、狀態、訊息 id 與錯誤代碼如記錄，時間為 +08:00
//
// spectra-scenario: advice-send / Reply draft is sent as a reply
// spectra-scenario: advice-send / Flood wait is reported and recorded
func Test_AdviceOutbound_RecordsEachAttempt(t *testing.T) {
	ctx, db, advice := adviceDatabase(t)
	outbound := NewInboxAdviceOutboundRepository(db)
	id := sentBatch(ctx, t, advice, 1, 900)

	first, existing, err := outbound.Begin(ctx, manualDraft(id, "好的", "k1"), adviceNow)
	pending, _ := outbound.ListForAdvice(ctx, id)
	sentErr := outbound.MarkSent(ctx, first, 7001)
	second, _, secondErr := outbound.Begin(ctx, manualDraft(id, "再問一次", "k2"), adviceNow.Add(time.Minute))
	failedErr := outbound.MarkFailed(ctx, second, "flood_wait_120")

	records, listErr := outbound.ListForAdvice(ctx, id)
	if err != nil || existing != nil || sentErr != nil || secondErr != nil || failedErr != nil || listErr != nil || len(pending) != 1 || pending[0].Status != inbox.OutboundPending || len(records) != 2 {
		t.Fatalf("errors %v %v %v %v %v, existing %v, pending %+v, records %+v", err, sentErr, secondErr, failedErr, listErr, existing, pending, records)
	}
	sent, failed := records[0], records[1]
	if sent.Status != inbox.OutboundSent || sent.TelegramMessageID == nil || *sent.TelegramMessageID != 7001 || sent.Text != "好的" || sent.ChatID != -100 ||
		sent.ThreadKey != "42" || sent.ReplyToMessageID == nil || *sent.ReplyToMessageID != 9001 || sent.Origin != inbox.OutboundManual || sent.Kind != inbox.OutboundDraft ||
		sent.AdviceID == nil || *sent.AdviceID != id || !sent.CreatedAt.Equal(adviceNow) {
		t.Fatalf("sent %+v", sent)
	}
	if failed.Status != inbox.OutboundFailed || failed.Error == nil || *failed.Error != "flood_wait_120" || failed.TelegramMessageID != nil {
		t.Fatalf("failed %+v", failed)
	}
	var created string
	if err := db.WithContext(ctx).Raw(`SELECT created_at FROM inbox_advice_outbound WHERE id = ?`, first).Scan(&created).Error; err != nil || created != stamp(adviceNow) {
		t.Fatalf("created_at %q, %v", created, err)
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 同一個 idempotency key 第二次只回第一次的紀錄，不新增
//	  Given 用 key k1 記錄並完成的送出
//	  When 以同一個 key 再記錄一次
//	  Then 回傳第一次的紀錄，沒有新增列；沒有 key 的送出不互相擋
//
// spectra-scenario: advice-send / Repeated request is not sent twice
func Test_AdviceOutbound_Begin_ReturnsTheEarlierRecordForARepeatedKey(t *testing.T) {
	ctx, db, advice := adviceDatabase(t)
	outbound := NewInboxAdviceOutboundRepository(db)
	id := sentBatch(ctx, t, advice, 1, 900)
	first, _, _ := outbound.Begin(ctx, manualDraft(id, "好的", "k1"), adviceNow)
	if err := outbound.MarkSent(ctx, first, 7001); err != nil {
		t.Fatal(err)
	}

	again, existing, err := outbound.Begin(ctx, manualDraft(id, "好的", "k1"), adviceNow.Add(time.Minute))
	_, firstBlank, blankErr := outbound.Begin(ctx, manualDraft(id, "a", ""), adviceNow)
	_, secondBlank, secondBlankErr := outbound.Begin(ctx, manualDraft(id, "b", ""), adviceNow)

	records, _ := outbound.ListForAdvice(ctx, id)
	if err != nil || again != 0 || existing == nil || existing.ID != first || existing.Status != inbox.OutboundSent || existing.TelegramMessageID == nil || *existing.TelegramMessageID != 7001 {
		t.Fatalf("again %d, existing %+v, err %v", again, existing, err)
	}
	if blankErr != nil || secondBlankErr != nil || firstBlank != nil || secondBlank != nil || len(records) != 3 {
		t.Fatalf("blank keys: %v %v %v %v, %d records", blankErr, secondBlankErr, firstBlank, secondBlank, len(records))
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 超過 5 分鐘還是 pending 的送出改成 failed；剛開始的與已完成的不動
//	  Given 6 分鐘前的 pending、1 分鐘前的 pending 與已 sent 的一筆
//	  When 以 5 分鐘前為界標記過期
//	  Then 只有第一筆改成 failed，錯誤代碼 stale_pending
func Test_AdviceOutbound_FailStalePending(t *testing.T) {
	ctx, db, advice := adviceDatabase(t)
	outbound := NewInboxAdviceOutboundRepository(db)
	id := sentBatch(ctx, t, advice, 1, 900)
	old, _, _ := outbound.Begin(ctx, manualDraft(id, "old", "o"), adviceNow.Add(-6*time.Minute))
	recent, _, _ := outbound.Begin(ctx, manualDraft(id, "recent", "r"), adviceNow.Add(-time.Minute))
	done, _, _ := outbound.Begin(ctx, manualDraft(id, "done", "d"), adviceNow.Add(-6*time.Minute))
	if err := outbound.MarkSent(ctx, done, 7002); err != nil {
		t.Fatal(err)
	}

	count, err := outbound.FailStalePending(ctx, adviceNow.Add(-inbox.OutboundStaleAfter))

	records, _ := outbound.ListForAdvice(ctx, id)
	statuses := map[int64]string{}
	for _, record := range records {
		statuses[record.ID] = record.Status
	}
	if err != nil || count != 1 || statuses[old] != inbox.OutboundFailed || statuses[recent] != inbox.OutboundPending || statuses[done] != inbox.OutboundSent {
		t.Fatalf("count %d, err %v, statuses %v", count, err, statuses)
	}
	if records[0].Error == nil || *records[0].Error != "stale_pending" {
		t.Fatalf("error %v", records[0].Error)
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 建議被清理後發送紀錄保留
//	  Given 一則 31 天前最後更新的建議與它的一筆送出紀錄
//	  When 清理 30 天前的建議
//	  Then 建議被刪、紀錄還在且 advice_id 為空
func Test_AdviceOutbound_SurvivesPruningOfItsAdvice(t *testing.T) {
	ctx, db, advice := adviceDatabase(t)
	outbound := NewInboxAdviceOutboundRepository(db)
	id := sentBatch(ctx, t, advice, 1, 900)
	ageBatch(ctx, t, advice, id, adviceNow.AddDate(0, 0, -40), adviceNow.AddDate(0, 0, -31))
	sentID, _, _ := outbound.Begin(ctx, manualDraft(id, "好的", "k1"), adviceNow.AddDate(0, 0, -31))
	if err := outbound.MarkSent(ctx, sentID, 7001); err != nil {
		t.Fatal(err)
	}

	removed, err := advice.Prune(ctx, adviceNow.AddDate(0, 0, -30))

	var kept []struct {
		AdviceID *int64
		Text     string
	}
	scanErr := db.WithContext(ctx).Raw(`SELECT advice_id, text FROM inbox_advice_outbound`).Scan(&kept).Error
	if err != nil || removed != 1 || scanErr != nil || len(kept) != 1 || kept[0].AdviceID != nil || kept[0].Text != "好的" {
		t.Fatalf("removed %d (%v), kept %+v (%v)", removed, err, kept, scanErr)
	}
}
