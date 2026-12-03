package repository

import (
	"context"
	"testing"
	"time"
)

// ageBatch sets the created_at and updated_at of an advice to the given times.
func ageBatch(ctx context.Context, t *testing.T, repository *InboxAdviceRepository, id int64, created, updated time.Time) {
	t.Helper()
	if err := repository.db.WithContext(ctx).Exec(`UPDATE inbox_advice_batches SET created_at = ?, updated_at = ? WHERE id = ?`,
		stamp(created), stamp(updated), id).Error; err != nil {
		t.Fatalf("age the advice: %v", err)
	}
}

// keptOf counts the rows that belong to an advice: the batch, its sources and its discussion.
func keptOf(ctx context.Context, t *testing.T, repository *InboxAdviceRepository, id int64) (batches, inputs, messages int64) {
	t.Helper()
	for query, count := range map[string]*int64{
		`SELECT COUNT(*) FROM inbox_advice_batches WHERE id = ?`:         &batches,
		`SELECT COUNT(*) FROM inbox_advice_inputs WHERE batch_id = ?`:    &inputs,
		`SELECT COUNT(*) FROM inbox_advice_messages WHERE advice_id = ?`: &messages,
	} {
		if err := repository.db.WithContext(ctx).Raw(query, id).Scan(count).Error; err != nil {
			t.Fatalf("count %q: %v", query, err)
		}
	}
	return batches, inputs, messages
}

// Feature: 主動建議清理
//
//	Scenario: 建立很久但最近還有討論的建議不被清理（inbox-proactive-advice: Recent discussion keeps an old advice）
//	  Given 建立在 40 天前的已送出建議，最新一則討論訊息記錄在 3 天前
//	  When 以 30 天前為截止時間清理
//	  Then 沒有刪除任何列；建議、來源與討論都還在
//
// spectra-scenario: inbox-proactive-advice / Recent discussion keeps an old advice
func Test_AdvicePrune_RecentDiscussionKeepsAnOldAdvice(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)
	id := sentBatch(ctx, t, repository, 1, 900)
	ageBatch(ctx, t, repository, id, adviceNow.AddDate(0, 0, -40), adviceNow.AddDate(0, 0, -40))
	if recorded, err := repository.RecordDiscussionMessage(ctx, discussion(id, "user", "補一句", "telegram", 1001, nil, int64Pointer(5000)), adviceNow.AddDate(0, 0, -3)); err != nil || !recorded {
		t.Fatalf("record: %v %v", recorded, err)
	}

	removed, err := repository.Prune(ctx, adviceNow.AddDate(0, 0, -30))

	batches, inputs, messages := keptOf(ctx, t, repository, id)
	if err != nil || removed != 0 || batches != 1 || inputs != 1 || messages != 1 {
		t.Fatalf("removed %d (%v), kept batches %d inputs %d messages %d", removed, err, batches, inputs, messages)
	}
}

// Feature: 主動建議清理
//
//	Scenario: 最後更新超過 30 天的終結狀態建議連同來源與討論一起清理（inbox-proactive-advice: Idle advice is pruned by last update）
//	  Given 建立在 40 天前、最後更新在 31 天前的已送出建議（有一則討論訊息），另有最後更新在 29 天前的已送出建議與一個 ready 的建議
//	  When 以 30 天前為截止時間清理
//	  Then 只刪除第一則：它的來源與討論一併刪除；其他兩則不動
//
// spectra-scenario: inbox-proactive-advice / Idle advice is pruned by last update
func Test_AdvicePrune_IdleAdviceIsPrunedByLastUpdate(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)
	idle := sentBatch(ctx, t, repository, 1, 900)
	recent := sentBatch(ctx, t, repository, 2, 901)
	open := readyBatch(ctx, t, repository, 3)
	if recorded, err := repository.RecordDiscussionMessage(ctx, discussion(idle, "user", "舊的討論", "telegram", 1001, nil, int64Pointer(5000)), adviceNow.AddDate(0, 0, -40)); err != nil || !recorded {
		t.Fatalf("record: %v %v", recorded, err)
	}
	ageBatch(ctx, t, repository, idle, adviceNow.AddDate(0, 0, -40), adviceNow.AddDate(0, 0, -31))
	ageBatch(ctx, t, repository, recent, adviceNow.AddDate(0, 0, -40), adviceNow.AddDate(0, 0, -29))
	ageBatch(ctx, t, repository, open, adviceNow.AddDate(0, 0, -40), adviceNow.AddDate(0, 0, -40))

	removed, err := repository.Prune(ctx, adviceNow.AddDate(0, 0, -30))

	idleBatches, idleInputs, idleMessages := keptOf(ctx, t, repository, idle)
	recentBatches, recentInputs, _ := keptOf(ctx, t, repository, recent)
	openBatches, openInputs, _ := keptOf(ctx, t, repository, open)
	if err != nil || removed != 1 || idleBatches != 0 || idleInputs != 0 || idleMessages != 0 || recentBatches != 1 || recentInputs != 1 || openBatches != 1 || openInputs != 1 {
		t.Fatalf("removed %d (%v), idle %d/%d/%d, recent %d/%d, open %d/%d", removed, err, idleBatches, idleInputs, idleMessages, recentBatches, recentInputs, openBatches, openInputs)
	}
}

// Feature: 主動建議清理
//
//	Scenario: 記錄新的討論訊息時，建議的 updated_at 在同一個交易內設為該訊息的時間；重複訊息不更新（inbox-proactive-advice: Duplicate message does not refresh）
//	  Given 一則 updated_at 在 10 天前的已送出建議
//	  When 記錄一則新訊息、再記錄同一則 Telegram 訊息一次（較晚的時間）
//	  Then 第一次後 updated_at 等於該訊息的 created_at；第二次回報未記錄，updated_at 與討論列數都不變
//
// spectra-scenario: inbox-proactive-advice / Duplicate message does not refresh
func Test_AdviceDiscussion_NewMessageRefreshesTheAdviceAndADuplicateDoesNot(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)
	id := sentBatch(ctx, t, repository, 1, 900)
	ageBatch(ctx, t, repository, id, adviceNow.AddDate(0, 0, -10), adviceNow.AddDate(0, 0, -10))
	first, again := adviceNow.Add(-2*time.Hour), adviceNow
	message := discussion(id, "user", "補一句", "telegram", 1001, nil, int64Pointer(5000))

	recorded, err := repository.RecordDiscussionMessage(ctx, message, first)
	afterFirst := statusOf(ctx, t, repository, id).UpdatedAt
	entries, listErr := repository.ListDiscussion(ctx, id)
	duplicate, duplicateErr := repository.RecordDiscussionMessage(ctx, message, again)
	afterDuplicate := statusOf(ctx, t, repository, id).UpdatedAt

	if !recorded || duplicate || err != nil || duplicateErr != nil || listErr != nil || len(entries) != 1 {
		t.Fatalf("recorded %v %v, errors %v %v %v, entries %+v", recorded, duplicate, err, duplicateErr, listErr, entries)
	}
	if !afterFirst.Equal(entries[0].CreatedAt) || !afterFirst.Equal(first) || !afterDuplicate.Equal(first) {
		t.Fatalf("updated_at after the message %v, after the duplicate %v, message created_at %v, want %v", afterFirst, afterDuplicate, entries[0].CreatedAt, first)
	}
}

// Feature: 建議討論訊息
//
//	Scenario: 對不存在的建議記錄訊息時回傳錯誤，不記錄任何列
//	  Given 沒有任何建議
//	  When 對建議 999 記錄一則訊息
//	  Then 回報未記錄並回傳錯誤
func Test_AdviceDiscussion_MessageOfAnUnknownAdviceIsRefused(t *testing.T) {
	ctx, _, repository := adviceDatabase(t)

	recorded, err := repository.RecordDiscussionMessage(ctx, discussion(999, "user", "補一句", "telegram", 1001, nil, int64Pointer(5000)), adviceNow)

	if recorded || err == nil {
		t.Fatalf("recorded %v, error %v", recorded, err)
	}
}
