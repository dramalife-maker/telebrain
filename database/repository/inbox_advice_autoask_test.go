package repository

import (
	"testing"
	"time"

	"telebrain/domain/inbox"
)

func autoDraft(adviceID int64, chatID int64, text string) inbox.NewOutbound {
	return inbox.NewOutbound{AdviceID: adviceID, Origin: inbox.OutboundAuto, Kind: inbox.OutboundQuestion, Text: text, ChatID: chatID}
}

// sendAuto records an automatic send that went out at the time given.
func sendAuto(t *testing.T, outbound *InboxAdviceOutboundRepository, adviceID, chatID int64, at time.Time, messageID int64) {
	t.Helper()
	id, _, err := outbound.Begin(t.Context(), autoDraft(adviceID, chatID, "問題"), at)
	if err != nil || outbound.MarkSent(t.Context(), id, messageID) != nil {
		t.Fatalf("send: %v", err)
	}
}

// Feature: 自動詢問的上限查詢
//
//	Scenario: 今日、每聊天 60 分鐘與最後一筆只算 origin=auto 且 sent 的紀錄，用台灣時間的邊界
//	  Given 今天 00:00、今天 23:59、昨天 23:59 的自動送出，一筆失敗的自動、一筆手動，與另一聊天 20 分鐘前、前一個聊天 61 分鐘前的自動送出
//	  When 以 2026-12-07 12:00 為現在查詢
//	  Then 今日只算前兩筆；聊天 -100 的 60 分鐘內只算 12:00 前 59 分鐘那一筆；最後一筆是最晚的自動送出
//
// spectra-scenario: advice-auto-ask / Daily limit stops sending
func Test_AutoSends_CountsAreBoundedByTaiwanDayAndWindow(t *testing.T) {
	ctx, db, advice := adviceDatabase(t)
	outbound := NewInboxAdviceOutboundRepository(db)
	id := sentBatch(ctx, t, advice, 1, 900)
	taipei := time.FixedZone("+08", 8*3600)
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, taipei)
	sendAuto(t, outbound, id, -100, time.Date(2026, 12, 7, 0, 0, 0, 0, taipei), 1)
	sendAuto(t, outbound, id, -100, time.Date(2026, 12, 7, 11, 1, 0, 0, taipei), 2)
	sendAuto(t, outbound, id, -200, time.Date(2026, 12, 7, 11, 40, 0, 0, taipei), 3)
	sendAuto(t, outbound, id, -100, time.Date(2026, 12, 6, 23, 59, 0, 0, taipei), 4)
	sendAuto(t, outbound, id, -300, time.Date(2026, 12, 7, 23, 59, 0, 0, taipei), 5)
	failed, _, _ := outbound.Begin(ctx, autoDraft(id, -100, "失敗"), now.Add(-time.Minute))
	_ = outbound.MarkFailed(ctx, failed, "send_failed")
	manual, _, _ := outbound.Begin(ctx, manualDraft(id, "手動", "k1"), now.Add(-time.Minute))
	_ = outbound.MarkSent(ctx, manual, 99)
	startOfDay, endOfDay := time.Date(2026, 12, 7, 0, 0, 0, 0, taipei), time.Date(2026, 12, 8, 0, 0, 0, 0, taipei)

	today, todayErr := outbound.AutoSentBetween(ctx, startOfDay, endOfDay)
	inChat, chatErr := outbound.AutoSentInChatSince(ctx, -100, now.Add(-60*time.Minute))
	last, found, lastErr := outbound.LastAutoSentAt(ctx)
	listed, listErr := outbound.ListAutoSent(ctx, startOfDay, endOfDay)

	if todayErr != nil || chatErr != nil || lastErr != nil || today != 4 || inChat != 1 || !found || !last.Equal(time.Date(2026, 12, 7, 23, 59, 0, 0, taipei)) || listErr != nil || len(listed) != 4 || listed[0].ChatID != -100 || listed[3].ChatID != -300 {
		t.Fatalf("today %d (%v), in chat %d (%v), last %v %v (%v)", today, todayErr, inChat, chatErr, last, found, lastErr)
	}
}

// Feature: 自動詢問的卡片事實
//
//	Scenario: 內容時間取送出與最新輸入較晚者；介入時間取討論訊息、手動代發與改種類、採用或保留提議最晚的；記憶與自動送出次數照實計算
//	  Given 一則已送出的建議、之後又認領了新輸入，並依序有擁有者的討論訊息、手動代發與改種類，一則助理訊息與自動送出，一筆存下的記憶
//	  When 讀事實
//	  Then ContentAt 是新輸入的時間；OwnerActedAt 是三者中最晚的（不含助理訊息與自動送出）；HasMemory 為真；AutoSent 為 1
//
// spectra-scenario: advice-auto-ask / Owner acted, so no automatic question
func Test_AutoAskFacts_TellWhatTheOwnerDidAndWhenTheContentWasMade(t *testing.T) {
	ctx, db, advice := adviceDatabase(t)
	outbound := NewInboxAdviceOutboundRepository(db)
	id := sentBatch(ctx, t, advice, 1, 900)
	base := adviceNow
	claim := base.Add(30 * time.Minute)
	if err := db.WithContext(ctx).Exec(`INSERT INTO inbox_advice_inputs (batch_id, source_chat_id, source_thread_key, source_message_id, created_at) VALUES (?, -100, '42', 77, ?)`, id, stamp(claim)).Error; err != nil {
		t.Fatal(err)
	}
	first, _ := advice.RecordDiscussionMessage(ctx, discussion(id, "user", "我想想", "console", 1001, nil, nil), claim.Add(time.Minute))
	_, _, _ = outbound.Begin(ctx, manualDraft(id, "好的", "k1"), claim.Add(2*time.Minute))
	kindErr := advice.SetKind(ctx, id, inbox.KindAction, claim.Add(5*time.Minute))
	_, _ = advice.RecordDiscussionMessage(ctx, discussion(id, "brain", "助理回覆", "console", 1001, nil, nil), claim.Add(9*time.Minute))
	sendAuto(t, outbound, id, -100, claim.Add(10*time.Minute), 5)
	if err := db.WithContext(ctx).Exec(`INSERT INTO memories (content, source_advice_id) VALUES ('記憶', ?)`, id).Error; err != nil {
		t.Fatal(err)
	}

	facts, err := advice.ListAutoAskFacts(ctx)

	if err != nil || !first || kindErr != nil || len(facts) != 1 {
		t.Fatalf("err %v, first %v, kind %v, facts %d", err, first, kindErr, len(facts))
	}
	fact := facts[0]
	if fact.Batch.ID != id || !fact.ContentAt.Equal(claim) || fact.OwnerActedAt == nil || !fact.OwnerActedAt.Equal(claim.Add(5*time.Minute)) || !fact.HasMemory || fact.AutoSent != 1 || len(fact.InputIDs) != 2 || fact.InputIDs[0] != 1 || fact.InputIDs[1] != 77 {
		t.Fatalf("facts %+v (acted %v)", fact, fact.OwnerActedAt)
	}
}

// Feature: 自動詢問的卡片事實
//
//	Scenario: 沒有新輸入時內容時間是送出時間，沒有介入時間；已略過與已結案的建議不列；採用提議與保留提議也是介入
//	  Given 一則剛送出的建議、一則已略過的建議，與一則有提議的建議
//	  When 讀事實，再採用提議、讀事實，然後保留另一則的提議
//	  Then 只列出開啟中的兩則；ContentAt 為送出時間、OwnerActedAt 為空；採用或保留之後 OwnerActedAt 是那一刻
func Test_AutoAskFacts_AdoptingOrKeepingAProposalIsOwnerAction(t *testing.T) {
	ctx, _, advice := adviceDatabase(t)
	sentBatch(ctx, t, advice, 1, 900)
	dismissed := sentBatch(ctx, t, advice, 2, 901)
	proposed := sentBatch(ctx, t, advice, 3, 902)
	other := sentBatch(ctx, t, advice, 4, 903)
	if err := advice.Dismiss(ctx, dismissed, nil, adviceNow); err != nil {
		t.Fatal(err)
	}
	proposal := `{"reply_draft":"新"}`
	for _, id := range []int64{proposed, other} {
		if ok, err := advice.SetProposal(ctx, id, &proposal, nil, adviceNow); err != nil || !ok {
			t.Fatalf("propose: %v %v", ok, err)
		}
	}

	before, err := advice.ListAutoAskFacts(ctx)
	adopted, adoptErr := advice.AdoptDraft(ctx, proposed, `{"decision":"suggest","summary":"s","reply_draft":"新"}`, false, nil, adviceNow.Add(time.Hour))
	cleared, clearErr := advice.ClearProposal(ctx, other, adviceNow.Add(2*time.Hour))
	after, afterErr := advice.ListAutoAskFacts(ctx)

	if err != nil || adoptErr != nil || clearErr != nil || afterErr != nil || !adopted || !cleared || len(before) != 3 || len(after) != 3 {
		t.Fatalf("errors %v %v %v %v, %d facts before, %d after", err, adoptErr, clearErr, afterErr, len(before), len(after))
	}
	for _, fact := range before {
		if fact.OwnerActedAt != nil || fact.Batch.ID == dismissed || !fact.ContentAt.Equal(adviceNow) {
			t.Fatalf("before: %+v", fact)
		}
	}
	acted := map[int64]time.Time{}
	for _, fact := range after {
		if fact.OwnerActedAt != nil {
			acted[fact.Batch.ID] = *fact.OwnerActedAt
		}
	}
	if len(acted) != 2 || !acted[proposed].Equal(adviceNow.Add(time.Hour)) || !acted[other].Equal(adviceNow.Add(2*time.Hour)) {
		t.Fatalf("acted %v", acted)
	}
}

// Feature: 自動詢問的卡片事實
//
//	Scenario: 標記嘗試後卡片帶著那個內容指紋
//	  Given 一則已送出的建議
//	  When 標記指紋 abc123 為已嘗試
//	  Then 讀回的建議帶 abc123，且 updated_at 沒變
//
// spectra-scenario: advice-auto-ask / Question with a number run is rejected and not retried
func Test_MarkAutoAskAttempt_RecordsTheFingerprintWithoutTouchingTheAdvice(t *testing.T) {
	ctx, _, advice := adviceDatabase(t)
	id := sentBatch(ctx, t, advice, 1, 900)
	before := statusOf(ctx, t, advice, id)

	err := advice.MarkAutoAskAttempt(ctx, id, "abc123")

	after := statusOf(ctx, t, advice, id)
	if err != nil || after.AutoAskFingerprint == nil || *after.AutoAskFingerprint != "abc123" || !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("err %v, fingerprint %v", err, after.AutoAskFingerprint)
	}
}

// Feature: 自動送過的建議不由重新評估結案
//
//	Scenario: 判定對話結束時，有自動送出的建議留在開啟狀態並標記等擁有者；沒有成功自動送出的照舊結案
//	  Given 一則有成功自動送出的建議、一則沒有自動送出的、一則只有失敗自動送出的
//	  When 單則與整組的重新評估都判 resolved，之後再更新內容
//	  Then 第一則沒有 resolved_at、watermark 前進、帶標記且更新後仍在；另外兩則結案且沒有標記
//
// spectra-scenario: advice-auto-ask / Finished conversation stays in the inbox
// spectra-scenario: inbox-proactive-advice / Finished conversation after an automatic send is marked, not resolved
func Test_ReevalResolved_AnAutomaticallyAnsweredAdviceStaysOpenForTheOwner(t *testing.T) {
	for _, grouped := range []bool{false, true} {
		ctx, db, advice := adviceDatabase(t)
		outbound := NewInboxAdviceOutboundRepository(db)
		sent := sentBatch(ctx, t, advice, 1, 900)
		quiet := sentBatch(ctx, t, advice, 2, 901)
		failedOnly := sentBatch(ctx, t, advice, 3, 902)
		sendAuto(t, outbound, sent, -100, adviceNow, 5)
		failed, _, _ := outbound.Begin(ctx, autoDraft(failedOnly, -100, "失敗"), adviceNow)
		if err := outbound.MarkFailed(ctx, failed, "send_failed"); err != nil {
			t.Fatal(err)
		}
		at := adviceNow.Add(time.Hour)
		ids := []int64{sent, quiet, failedOnly}

		if grouped {
			_, committed, err := advice.CommitGroupReeval(ctx, inbox.GroupCommit{MemberIDs: ids, Watermark: 50, Resolutions: ids, ResolvedAt: at}, at)
			if err != nil || !committed {
				t.Fatalf("group: %v %v", committed, err)
			}
		} else {
			for _, id := range ids {
				if committed, err := advice.CommitReevalResolved(ctx, id, inbox.AdviceState{}, at, 50, nil); err != nil || !committed {
					t.Fatalf("single: %v %v", committed, err)
				}
			}
		}

		held := statusOf(ctx, t, advice, sent)
		if held.ResolvedAt != nil || !held.AwaitingOwner() || held.ReevalWatermark == nil || *held.ReevalWatermark != 50 {
			t.Fatalf("grouped %v: held resolved %v, awaiting %v, watermark %v", grouped, held.ResolvedAt, held.AwaitingOwner(), held.ReevalWatermark)
		}
		for _, id := range []int64{quiet, failedOnly} {
			if other := statusOf(ctx, t, advice, id); other.ResolvedAt == nil || other.AwaitingOwner() {
				t.Fatalf("grouped %v: advice %d resolved %v, awaiting %v", grouped, id, other.ResolvedAt, other.AwaitingOwner())
			}
		}
		committed, err := advice.CommitReevalUpdate(ctx, sent, inbox.AdviceState{}, `{"decision":"suggest","summary":"s","reply_draft":"新的？"}`, 60, nil, at.Add(time.Minute))
		listed, listErr := advice.ListAwaitingOwner(ctx, ids)
		if err != nil || !committed || listErr != nil || !statusOf(ctx, t, advice, sent).AwaitingOwner() || len(listed) != 1 || !listed[sent] {
			t.Fatalf("grouped %v: after update %v %v, listed %v (%v)", grouped, committed, err, listed, listErr)
		}
	}
}

// Feature: 「對方已回覆，等你確認」標記
//
//	Scenario: 擁有者在標記之後做任何事就不再顯示，之前做的不算
//	  Given 數則在標記前已有擁有者討論訊息、等待擁有者的建議
//	  When 擁有者分別留討論訊息、手動代發、改種類、存記憶，或什麼都不做
//	  Then 只有什麼都沒做的那一則仍列為等待擁有者
//
// spectra-scenario: advice-auto-ask / Finished conversation stays in the inbox
func Test_ListAwaitingOwner_EndsWithWhatTheOwnerDoesNext(t *testing.T) {
	ctx, db, advice := adviceDatabase(t)
	outbound := NewInboxAdviceOutboundRepository(db)
	var ids []int64
	for index := int64(1); index <= 5; index++ {
		id := sentBatch(ctx, t, advice, index, 899+index)
		_, _ = advice.RecordDiscussionMessage(ctx, discussion(id, "user", "之前", "console", 1000+index, nil, nil), adviceNow)
		sendAuto(t, outbound, id, -100, adviceNow, index)
		if committed, err := advice.CommitReevalResolved(ctx, id, inbox.AdviceState{}, adviceNow.Add(time.Hour), 50, nil); err != nil || !committed {
			t.Fatalf("resolve: %v %v", committed, err)
		}
		ids = append(ids, id)
	}
	later := adviceNow.Add(2 * time.Hour)

	_, discussErr := advice.RecordDiscussionMessage(ctx, discussion(ids[1], "user", "我看看", "console", 2000, nil, nil), later)
	_, _, sendErr := outbound.Begin(ctx, manualDraft(ids[2], "好", "k9"), later)
	kindErr := advice.SetKind(ctx, ids[3], inbox.KindAction, later)
	memoryErr := db.WithContext(ctx).Exec(`INSERT INTO memories (content, source_advice_id, created_at) VALUES ('記憶', ?, ?)`, ids[4], stamp(later)).Error
	waiting, err := advice.ListAwaitingOwner(ctx, ids)

	if discussErr != nil || sendErr != nil || kindErr != nil || memoryErr != nil || err != nil || len(waiting) != 1 || !waiting[ids[0]] {
		t.Fatalf("waiting %v (%v %v %v %v %v)", waiting, discussErr, sendErr, kindErr, memoryErr, err)
	}
}
