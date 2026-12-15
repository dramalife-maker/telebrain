package repository

import (
	"slices"
	"testing"
	"time"

	"telebrain/domain/inbox"
)

// Feature: 近 24 小時略過的建議
//
//	Scenario: 列出略過時間在近 24 小時內（含剛好 24 小時）的建議，最新略過在前，同時間 id 大的在前；超過 24 小時與沒略過的不列
//	  Given 現在往前 2 小時、剛好 24 小時、24 小時又 1 秒、30 小時各略過一則，兩則同一時間略過，一則沒略過
//	  When 讀近期略過清單
//	  Then 依序是 2 小時前、同時間的兩則（id 大者先）、剛好 24 小時；帶來源聊天、話題與 summary
//
// spectra-scenario: inbox-proactive-advice / Skipped Advice is listed for the next analysis
func Test_ListRecentlyDismissed_WindowAndOrder(t *testing.T) {
	ctx, db, advice := adviceDatabase(t)
	now := adviceNow.Add(48 * time.Hour)
	dismiss := func(message int64, ago time.Duration) int64 {
		id := sentBatch(ctx, t, advice, message, 900+message)
		if err := advice.Dismiss(ctx, id, nil, now.Add(-ago)); err != nil {
			t.Fatal(err)
		}
		return id
	}
	recent := dismiss(1, 2*time.Hour)
	edge := dismiss(2, 24*time.Hour)
	dismiss(3, 24*time.Hour+time.Second)
	dismiss(4, 30*time.Hour)
	sameFirst, sameSecond := dismiss(5, 5*time.Hour), dismiss(6, 5*time.Hour)
	sentBatch(ctx, t, advice, 7, 907)
	if err := db.WithContext(ctx).Exec(`UPDATE inbox_advice_batches SET source_chat_title = '業務群', source_thread_title = '報價', result_json = '{"summary":"要報價單"}' WHERE id = ?`, recent).Error; err != nil {
		t.Fatal(err)
	}

	skipped, err := advice.ListRecentlyDismissed(ctx, now, nil)

	if err != nil || len(skipped) != 4 {
		t.Fatalf("err %v, skipped %+v", err, skipped)
	}
	if skipped[0].ID != recent || skipped[1].ID != sameSecond || skipped[2].ID != sameFirst || skipped[3].ID != edge {
		t.Fatalf("order %+v", skipped)
	}
	first := skipped[0]
	if first.SourceChatTitle == nil || *first.SourceChatTitle != "業務群" || first.SourceThreadTitle == nil || *first.SourceThreadTitle != "報價" || first.Summary != "要報價單" {
		t.Fatalf("first %+v", first)
	}
}

// Feature: 近 24 小時略過的建議
//
//	Scenario: 最多 10 筆
//	  Given 近 24 小時內略過 12 則
//	  When 讀清單
//	  Then 只有最新略過的 10 則
//
// spectra-scenario: inbox-proactive-advice / Skipped Advice is listed for the next analysis
func Test_ListRecentlyDismissed_AtMostTen(t *testing.T) {
	ctx, _, advice := adviceDatabase(t)
	now := adviceNow.Add(24 * time.Hour)
	var ids []int64
	for message := int64(1); message <= 12; message++ {
		id := sentBatch(ctx, t, advice, message, 900+message)
		if err := advice.Dismiss(ctx, id, nil, now.Add(-time.Duration(message)*time.Hour)); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}

	skipped, err := advice.ListRecentlyDismissed(ctx, now, nil)

	if err != nil || len(skipped) != 10 || skipped[0].ID != ids[0] || skipped[9].ID != ids[9] {
		t.Fatalf("err %v, skipped %+v", err, skipped)
	}
}

// Feature: 只列一個聊天的建議
//
//	Scenario: 指定來源聊天時，上限套在那個聊天上，其他聊天再多、再新也不擠掉它
//	  Given 聊天 -100 一則未結建議，之後另一聊天有 11 則更新的未結建議
//	  When 指定 -100 讀未結清單，以及不指定
//	  Then 指定時只有那一則；不指定時是 10 則且不含它
//
// spectra-scenario: advice-auto-ask / Other chats' suggestions are left out
func Test_ListOpenSuggestions_OfOneChatKeepsItsLimitToItself(t *testing.T) {
	ctx, db, advice := adviceDatabase(t)
	own := sentBatch(ctx, t, advice, 1, 901)
	for message := int64(2); message <= 12; message++ {
		id := sentBatch(ctx, t, advice, message, 900+message)
		if err := db.WithContext(ctx).Exec(`UPDATE inbox_advice_batches SET source_chat_id = -200 WHERE id = ?`, id).Error; err != nil {
			t.Fatal(err)
		}
	}
	chat := int64(-100)

	scoped, err := advice.ListOpenSuggestions(ctx, adviceNow, &chat)
	all, allErr := advice.ListOpenSuggestions(ctx, adviceNow, nil)

	if err != nil || allErr != nil || len(scoped) != 1 || scoped[0].ID != own || len(all) != 10 || slices.ContainsFunc(all, func(one inbox.OpenSuggestion) bool { return one.ID == own }) {
		t.Fatalf("scoped %+v (%v), all %d (%v)", scoped, err, len(all), allErr)
	}
}

// Feature: 近 24 小時略過的建議
//
//	Scenario: 每則帶最近那次略過的原因；還原後再略過，以新的那次為準；沒帶原因的是原因不明
//	  Given 一則按「已處理」略過；一則先按「已處理」略過、還原、再按「不需要」略過；一則略過時沒帶原因
//	  When 讀近期略過清單
//	  Then 原因依序是 handled、not_needed、不明（nil）
//
// spectra-scenario: inbox-proactive-advice / Skipped Advice carries the reason of its dismissal
func Test_ListRecentlyDismissed_CarriesTheReason(t *testing.T) {
	ctx, _, advice := adviceDatabase(t)
	now := adviceNow.Add(24 * time.Hour)
	handled, notNeeded := inbox.DismissHandled, inbox.DismissNotNeeded
	dismiss := func(id int64, reason *inbox.DismissReason, at time.Time) {
		t.Helper()
		if err := advice.Dismiss(ctx, id, reason, at); err != nil {
			t.Fatal(err)
		}
	}
	handledID := sentBatch(ctx, t, advice, 1, 901)
	dismiss(handledID, &handled, now.Add(-3*time.Hour))
	changedID := sentBatch(ctx, t, advice, 2, 902)
	dismiss(changedID, &handled, now.Add(-5*time.Hour))
	if err := advice.Restore(ctx, changedID, now.Add(-4*time.Hour)); err != nil {
		t.Fatal(err)
	}
	dismiss(changedID, &notNeeded, now.Add(-2*time.Hour))
	unknownID := sentBatch(ctx, t, advice, 3, 903)
	dismiss(unknownID, nil, now.Add(-time.Hour))

	skipped, err := advice.ListRecentlyDismissed(ctx, now, nil)

	if err != nil || len(skipped) != 3 {
		t.Fatalf("err %v, skipped %+v", err, skipped)
	}
	reasons := map[int64]*inbox.DismissReason{}
	for _, item := range skipped {
		reasons[item.ID] = item.Reason
	}
	if reason := reasons[handledID]; reason == nil || *reason != inbox.DismissHandled {
		t.Errorf("handled advice reason %v", reason)
	}
	if reason := reasons[changedID]; reason == nil || *reason != inbox.DismissNotNeeded {
		t.Errorf("re-dismissed advice reason %v", reason)
	}
	if reason := reasons[unknownID]; reason != nil {
		t.Errorf("advice dismissed without a reason has reason %v", *reason)
	}
}

// Feature: 近 24 小時略過的建議
//
//	Scenario: 最新一筆處理紀錄不是略過時，原因不明；知會類先略過、還原、再存成備忘就是這種情況
//	  Given 一則知會類建議先以「不需要」略過、還原，再存成備忘（備忘會讓它被略過）
//	  When 讀近期略過清單
//	  Then 這則在清單裡，原因是 nil，不是更早那次略過的 not_needed
//
// spectra-scenario: inbox-proactive-advice / Skipped Advice carries the reason of its dismissal
func Test_ListRecentlyDismissed_UnknownWhenTheLatestRecordIsNotADismissal(t *testing.T) {
	ctx, db, advice := adviceDatabase(t)
	now := adviceNow.Add(24 * time.Hour)
	id := sentBatch(ctx, t, advice, 1, 901)
	if err := db.WithContext(ctx).Exec(`UPDATE inbox_advice_batches SET result_json = ? WHERE id = ?`, fyiResultJSON, id).Error; err != nil {
		t.Fatal(err)
	}
	notNeeded := inbox.DismissNotNeeded
	if err := advice.Dismiss(ctx, id, &notNeeded, now.Add(-3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := advice.Restore(ctx, id, now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if saved, err := advice.SaveMemo(ctx, id, inbox.MemoSave{Memo: deployMemo}, now.Add(-time.Hour)); err != nil || !saved.Dismissed {
		t.Fatalf("save memo: %+v, %v", saved, err)
	}

	skipped, err := advice.ListRecentlyDismissed(ctx, now, nil)

	if err != nil || len(skipped) != 1 || skipped[0].ID != id {
		t.Fatalf("err %v, skipped %+v", err, skipped)
	}
	if skipped[0].Reason != nil {
		t.Errorf("reason %v, want none", *skipped[0].Reason)
	}
}
