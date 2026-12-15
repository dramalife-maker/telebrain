package repository

import (
	"strings"
	"testing"
	"time"

	"telebrain/domain/heartbeat"
	"telebrain/domain/schedule"
	"telebrain/domain/todo"

	"pkg/taipei"
)

var heartbeatDay = time.Date(2026, 12, 7, 0, 0, 0, 0, taipei.Location)

func heartbeatClock(hour, minute int) time.Time {
	return heartbeatDay.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
}

// Feature: 心跳已提過的紀錄
//
//	Scenario: 送出一則訊息時，發現的 (subject, kind) 與當次發送一起寫入；同一個 (subject, kind) 再寫只更新時間；不帶發現的訊息也算一則
//	  Given 空的紀錄
//	  When 10:00 送出帶兩個發現的訊息，11:00 再送出帶其中一個的訊息，12:00 送出沒有發現的訊息
//	  Then 有兩筆 notices，重複的那筆時間是 11:00；有三筆 delivery；時間讀回與寫入相同
//
// spectra-scenario: heartbeat / Heartbeat reports each finding once per state
func Test_HeartbeatNotices_RecordDeliveryUpsertsTheNotices(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	notices := NewHeartbeatNoticeRepository(db)

	first := notices.RecordDelivery(ctx, []heartbeat.Finding{{Kind: heartbeat.DueSoon, Subject: "todo:1"}, {Kind: heartbeat.InboxStale, Subject: "advice:2"}}, heartbeatClock(10, 0))
	second := notices.RecordDelivery(ctx, []heartbeat.Finding{{Kind: heartbeat.DueSoon, Subject: "todo:1"}}, heartbeatClock(11, 0))
	third := notices.RecordDelivery(ctx, nil, heartbeatClock(12, 0))

	stored, err := notices.Notices(ctx)
	count, countErr := notices.CountDelivered(ctx, heartbeatClock(23, 59))
	if first != nil || second != nil || third != nil || err != nil || countErr != nil || len(stored) != 2 || count != 3 {
		t.Fatalf("errors %v %v %v %v %v, notices %+v, deliveries %d", first, second, third, err, countErr, stored, count)
	}
	for _, notice := range stored {
		wantAt := heartbeatClock(10, 0)
		if notice.Subject == "todo:1" {
			wantAt = heartbeatClock(11, 0)
		}
		if !notice.NotifiedAt.Equal(wantAt) {
			t.Errorf("%s notified at %v, want %v", notice.Subject, notice.NotifiedAt, wantAt)
		}
	}
}

// Feature: 心跳已提過的紀錄
//
//	Scenario: 今日筆數以台灣的一天計：前一天 23:59:59 與隔天 00:00 不算
//	  Given 前一天 23:59:59、今天 00:00、今天 23:59:59、隔天 00:00 各送出一則
//	  When 數今天
//	  Then 是 2
//
// spectra-scenario: heartbeat / Daily cap stops turns
func Test_HeartbeatNotices_CountsDeliveriesOfTheTaiwanDay(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	notices := NewHeartbeatNoticeRepository(db)
	for _, at := range []time.Time{heartbeatDay.Add(-time.Second), heartbeatDay, heartbeatDay.Add(24*time.Hour - time.Second), heartbeatDay.Add(24 * time.Hour)} {
		if err := notices.RecordDelivery(ctx, nil, at); err != nil {
			t.Fatal(err)
		}
	}

	count, err := notices.CountDelivered(ctx, heartbeatClock(15, 0).UTC())

	if err != nil || count != 2 {
		t.Fatalf("count %d, err %v", count, err)
	}
}

// Feature: 心跳已提過的紀錄
//
//	Scenario: 清理刪除 30 天前的 notices 與 deliveries，之後的保留
//	  Given 31 天前、29 天前各一個發現與一則訊息
//	  When 清理 30 天前
//	  Then 只剩 29 天前的 notice 與 delivery
func Test_HeartbeatNotices_PruneDropsOldRows(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	notices := NewHeartbeatNoticeRepository(db)
	now := heartbeatClock(10, 0)
	old, recent := now.AddDate(0, 0, -31), now.AddDate(0, 0, -29)
	for subject, at := range map[string]time.Time{"todo:1": old, "todo:2": recent} {
		if err := notices.RecordDelivery(ctx, []heartbeat.Finding{{Kind: heartbeat.Overdue, Subject: subject}}, at); err != nil {
			t.Fatal(err)
		}
	}

	pruneErr := notices.Prune(ctx, now.AddDate(0, 0, -heartbeat.NoticeRetentionDays))

	stored, err := notices.Notices(ctx)
	var deliveries int
	countErr := db.WithContext(ctx).Raw(`SELECT count(*) FROM heartbeat_deliveries`).Scan(&deliveries).Error
	if pruneErr != nil || err != nil || countErr != nil || len(stored) != 1 || stored[0].Subject != "todo:2" || deliveries != 1 {
		t.Fatalf("errors %v %v %v, notices %+v, deliveries %d", pruneErr, err, countErr, stored, deliveries)
	}
}

// Feature: 心跳預設檢查的資料
//
//	Scenario: 待辦的到期有日期與日期時間兩種寫法，各自讀成日期與時間；只讀未開始與進行中的待辦
//	  Given 一個只有日期、一個有時間、一個沒有到期、一個已完成的待辦
//	  When 讀快照
//	  Then 只有日期的待辦只帶日期、有時間的帶日期與時間、沒有到期的兩者皆空、已完成的不在內；更新時間讀回
//
// spectra-scenario: heartbeat / Todo due soon is found
func Test_HeartbeatSource_ReadsBothDueForms(t *testing.T) {
	ctx, db, todos, _ := newTodoFixture(t)
	create := func(title, due string) int64 {
		var when *todo.When
		if due != "" {
			when = whenOf(due)
		}
		id, err := todos.Create(ctx, todo.Draft{Title: title, DueAt: when, At: heartbeatClock(9, 0)})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	dayOnly, withClock, undated, closed := create("日期", "2026-12-07"), create("時間", "2026-12-07 17:00"), create("沒到期", ""), create("完成", "2026-12-07")
	done := todo.StatusDone
	patchTodo(ctx, t, todos, closed, todo.Patch{Status: &done, Completed: todo.CompletedNow, At: heartbeatClock(9, 5)})
	source := NewHeartbeatSource(db, NewScheduleRepository(db))

	snapshot, err := source.Snapshot(ctx, heartbeatClock(15, 0))

	byID := map[int64]heartbeat.TodoItem{}
	for _, item := range snapshot.Todos {
		byID[item.ID] = item
	}
	if err != nil || len(byID) != 3 {
		t.Fatalf("err %v, todos %+v", err, snapshot.Todos)
	}
	if item := byID[dayOnly]; item.DueDate != "2026-12-07" || item.DueAt != nil || !item.UpdatedAt.Equal(heartbeatClock(9, 0)) {
		t.Errorf("date only %+v", item)
	}
	if item := byID[withClock]; item.DueDate != "2026-12-07" || item.DueAt == nil || !item.DueAt.Equal(heartbeatClock(17, 0)) {
		t.Errorf("with a time %+v", item)
	}
	if item := byID[undated]; item.DueDate != "" || item.DueAt != nil {
		t.Errorf("without a due %+v", item)
	}
}

// Feature: 心跳預設檢查的資料
//
//	Scenario: 建議只讀已送出且未略過未結案的；種類與是否連到待辦、聊天名稱與送出時間讀回，結果沒有 kind 的讀成空
//	  Given 一張 action、一張 fyi、一張已略過的建議，與一張結果沒有 kind 的建議
//	  When 讀快照
//	  Then 三張未略過的建議在內，種類各為 action、fyi 與空；已略過的不在內
//
// spectra-scenario: heartbeat / Informational and todo-linked Advice are not stale
func Test_HeartbeatSource_ReadsOpenSentAdvice(t *testing.T) {
	ctx, db, advice := adviceDatabase(t)
	action, informational, dismissed, unkinded := sentBatch(ctx, t, advice, 1, 901), sentBatch(ctx, t, advice, 2, 902), sentBatch(ctx, t, advice, 3, 903), sentBatch(ctx, t, advice, 4, 904)
	for _, statement := range []struct {
		query string
		id    int64
	}{
		{`UPDATE inbox_advice_batches SET result_json = '{"kind":"action","summary":"s"}', source_chat_title = '業務群' WHERE id = ?`, action},
		{`UPDATE inbox_advice_batches SET result_json = '{"kind":"fyi","summary":"s"}' WHERE id = ?`, informational},
		{`UPDATE inbox_advice_batches SET dismissed_at = sent_at WHERE id = ?`, dismissed},
		{`UPDATE inbox_advice_batches SET result_json = '{"summary":"s"}' WHERE id = ?`, unkinded},
	} {
		if err := db.WithContext(ctx).Exec(statement.query, statement.id).Error; err != nil {
			t.Fatal(err)
		}
	}
	if _, reference := realTodo(ctx, t, db); true {
		if linked, err := advice.SetTodoRef(ctx, action, reference, "", adviceNow); err != nil || !linked {
			t.Fatalf("link: %v %v", linked, err)
		}
	}
	source := NewHeartbeatSource(db, NewScheduleRepository(db))

	snapshot, err := source.Snapshot(ctx, adviceNow.Add(time.Hour))

	byID := map[int64]heartbeat.AdviceItem{}
	for _, item := range snapshot.Advice {
		byID[item.ID] = item
	}
	if err != nil || len(byID) != 3 {
		t.Fatalf("err %v, Advice %+v", err, snapshot.Advice)
	}
	if item := byID[action]; item.Kind != "action" || !item.HasTodo || item.ChatTitle != "業務群" || !item.SentAt.Equal(adviceNow) {
		t.Errorf("action %+v", item)
	}
	if item := byID[informational]; item.Kind != "fyi" || item.HasTodo {
		t.Errorf("informational %+v", item)
	}
	if item := byID[unkinded]; item.Kind != "" {
		t.Errorf("unkinded %+v", item)
	}
}

// Feature: 心跳預設檢查的資料
//
//	Scenario: 簡報用的排程是今天會跑的、啟用且沒暫停的排程，含今天已過的時間
//	  Given 每天 09:00 的排程、暫停中的排程與一個只在別天執行的單次排程
//	  When 在今天 15:00 讀快照
//	  Then 只有每天 09:00 的排程在內，時間為 09:00
//
// spectra-scenario: heartbeat / Schedules come only with the briefing
func Test_HeartbeatSource_ListsTodaysSchedules(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	schedules := NewScheduleRepository(db)
	daily := schedule.Draft{Title: "晨會", Kind: "static", Prompt: "x", Cron: "0 9 * * *", IsRecurring: true, NextRun: heartbeatClock(9, 0).Add(24 * time.Hour), Sphere: "work", ChatID: 1001}
	paused := daily
	paused.Title = "暫停的"
	elsewhere := schedule.Draft{Title: "別天", Kind: "static", Prompt: "x", Cron: "2026-12-20 09:00", NextRun: heartbeatClock(9, 0), Sphere: "work", ChatID: 1001}
	if _, err := schedules.Add(ctx, daily, heartbeatClock(8, 0)); err != nil {
		t.Fatal(err)
	}
	pausedID, err := schedules.Add(ctx, paused, heartbeatClock(8, 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := schedules.Pause(ctx, pausedID, heartbeatClock(8, 5)); err != nil {
		t.Fatal(err)
	}
	if _, err := schedules.Add(ctx, elsewhere, heartbeatClock(8, 0)); err != nil {
		t.Fatal(err)
	}
	source := NewHeartbeatSource(db, schedules)

	snapshot, snapshotErr := source.Snapshot(ctx, heartbeatClock(15, 0))

	if snapshotErr != nil || len(snapshot.Schedules) != 1 || snapshot.Schedules[0] != (heartbeat.AgendaItem{Time: "09:00", Title: "晨會"}) {
		t.Fatalf("err %v, schedules %+v", snapshotErr, snapshot.Schedules)
	}
}

// Feature: 心跳每日簡報的資料
//
//	Scenario: 待確認的收件匣請求依聊天與話題分組計數，只算 pending；followup 只讀 active
//	  Given 業務群兩則 pending、業務群「報價」話題一則 pending、一則已確認；兩個 followup，一個 active、一個 done
//	  When 讀快照
//	  Then 兩組：業務群 2 則、業務群 › 報價 1 則；followup 只有 active 那個，含檢查次數
//
// spectra-scenario: heartbeat / Briefing lists what may need the owner today
func Test_HeartbeatSource_ReadsPendingCandidatesAndActiveFollowups(t *testing.T) {
	ctx, db, _ := adviceDatabase(t)
	for _, statement := range []string{
		`INSERT INTO inbox_candidates (chat_id, thread_key, message_id, label, chat_title, text, status) VALUES (1, '', 1, 'request', '業務群', '請把報價單寄給我', 'pending')`,
		`INSERT INTO inbox_candidates (chat_id, thread_key, message_id, label, chat_title, status) VALUES (1, '', 2, 'request', '業務群', 'pending')`,
		`INSERT INTO inbox_candidates (chat_id, thread_key, message_id, label, chat_title, thread_title, status) VALUES (1, '9', 3, 'request', '業務群', '報價', 'pending')`,
		`INSERT INTO inbox_candidates (chat_id, thread_key, message_id, label, chat_title, status) VALUES (2, '', 4, 'request', '別的群', 'dismissed')`,
		`INSERT INTO followups (title, prompt, chat_id, agent_type, next_run, attempt_count, status) VALUES ('等部署完成', 'p', 1, 'claude', '2026-12-07 16:00:00+08:00', 4, 'active')`,
		`INSERT INTO followups (title, prompt, chat_id, agent_type, next_run, status) VALUES ('已完成', 'p', 1, 'claude', '2026-12-07 16:00:00+08:00', 'done')`,
	} {
		if err := db.WithContext(ctx).Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	source := NewHeartbeatSource(db, NewScheduleRepository(db))

	snapshot, err := source.Snapshot(ctx, heartbeatClock(15, 0))

	if err != nil || len(snapshot.Candidates) != 2 || len(snapshot.Followups) != 1 {
		t.Fatalf("err %v, candidates %+v, followups %+v", err, snapshot.Candidates, snapshot.Followups)
	}
	groups := map[string]int{}
	for _, group := range snapshot.Candidates {
		groups[group.Source] = group.Count
	}
	if groups["業務群"] != 2 || groups["業務群 › 報價"] != 1 {
		t.Errorf("candidates %+v", snapshot.Candidates)
	}
	if item := snapshot.Followups[0]; item.Title != "等部署完成" || item.Attempts != 4 {
		t.Errorf("followup %+v", item)
	}
	if briefing, found := heartbeat.EvaluateBriefing(heartbeatClock(15, 0), snapshot, nil); !found || strings.Contains(briefing.Facts, "報價單") || !strings.Contains(briefing.Facts, "收件匣抓到 2 則請求") {
		t.Errorf("found %v, facts:\n%s", found, briefing.Facts)
	}
}
