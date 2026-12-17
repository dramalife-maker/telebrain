package repository

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	todocommand "telebrain/application/todo/command"
	"telebrain/domain/inbox"
	"telebrain/domain/todo"

	"gorm.io/gorm"
)

const (
	decisionResult = `{"decision":"suggest","kind":"action","title":"確認範圍","summary":"請確認","facts":[],"questions":["範圍？","期限？"],"next_step":"回覆","reply_draft":"原草稿"}`
	decisionFYI    = `{"decision":"suggest","kind":"fyi","summary":"請確認","facts":[],"questions":["範圍？"],"next_step":"回覆"}`
)

type decisionFixture struct {
	ctx    context.Context
	db     *gorm.DB
	advice *InboxAdviceRepository
}

func newDecisionFixture(t *testing.T) decisionFixture {
	t.Helper()
	ctx, db, advice := adviceDatabase(t)
	return decisionFixture{ctx: ctx, db: db, advice: advice}
}

// sent stores a delivered advice with the result.
func (fixture decisionFixture) sent(t *testing.T, message int64, result string) int64 {
	t.Helper()
	id := sentBatch(fixture.ctx, t, fixture.advice, message, 900+message)
	if err := fixture.db.Exec(`UPDATE inbox_advice_batches SET result_json = ?, source_chat_title = '客服群' WHERE id = ?`, result, id).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

// records lists the decisions as "advice action detail", oldest first.
func (fixture decisionFixture) records(t *testing.T) []string {
	t.Helper()
	var lines []string
	err := fixture.db.Raw(`SELECT ifnull(advice_id, 0) || ' ' || action || ' ' || ifnull(detail, '-') FROM inbox_owner_decisions ORDER BY id`).Scan(&lines).Error
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

func line(id int64, action, detail string) string { return fmt.Sprintf("%d %s %s", id, action, detail) }

// Feature: 記錄擁有者對建議的決定
//
//	Scenario: 略過、復原各記一筆，帶建議 id、來源聊天與時間；被拒絕的動作不記
//	  Given 一張已送出的建議
//	  When 略過、再略過一次、復原、對不存在的建議略過
//	  Then 只有成功的兩次各有一筆紀錄
//
// spectra-scenario: habit-learning / Dismiss is recorded
func Test_Decisions_DismissAndRestore(t *testing.T) {
	fixture := newDecisionFixture(t)
	id := fixture.sent(t, 1, decisionResult)

	first := fixture.advice.Dismiss(fixture.ctx, id, nil, adviceNow)
	second := fixture.advice.Dismiss(fixture.ctx, id, nil, adviceNow)
	missing := fixture.advice.Dismiss(fixture.ctx, 999, nil, adviceNow)
	restored := fixture.advice.Restore(fixture.ctx, id, adviceNow.Add(time.Minute))

	var rows []string
	if err := fixture.db.Raw(`SELECT source_chat_id || ' ' || source_chat_title || ' ' || created_at FROM inbox_owner_decisions ORDER BY id`).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	want := []string{line(id, "dismiss", "-"), line(id, "restore", "-")}
	if first != nil || second == nil || missing == nil || restored != nil || !slices.Equal(fixture.records(t), want) ||
		!slices.Equal(rows, []string{"-100 客服群 " + stamp(adviceNow), "-100 客服群 " + stamp(adviceNow.Add(time.Minute))}) {
		t.Fatalf("errors %v %v %v %v, records %v, rows %v", first, second, missing, restored, fixture.records(t), rows)
	}
}

// Feature: 記錄擁有者對建議的決定
//
//	Scenario: 改分類記舊值與新值，分類沒變不記
//	  Given 一張待辦分類的建議
//	  When 改成知會、再改成知會
//	  Then 只有一筆 {"from":"action","to":"fyi"}
func Test_Decisions_ChangeOfKind(t *testing.T) {
	fixture := newDecisionFixture(t)
	id := fixture.sent(t, 1, decisionResult)

	first := fixture.advice.SetKind(fixture.ctx, id, inbox.KindFYI, adviceNow)
	again := fixture.advice.SetKind(fixture.ctx, id, inbox.KindFYI, adviceNow)

	if first != nil || again != nil || !slices.Equal(fixture.records(t), []string{line(id, "kind", `{"from":"action","to":"fyi"}`)}) {
		t.Fatalf("errors %v %v, records %v", first, again, fixture.records(t))
	}
}

// Feature: 記錄擁有者對建議的決定
//
//	Scenario: 採用草稿提議時改了分類也記一筆，沒改分類不記
//	  Given 兩張有提議的建議
//	  When 一張採用改分類的內容、一張採用只改草稿的內容
//	  Then 只有改分類的那張有紀錄
func Test_Decisions_AdoptedProposalThatChangesKind(t *testing.T) {
	fixture := newDecisionFixture(t)
	moved, kept := fixture.sent(t, 1, decisionResult), fixture.sent(t, 2, decisionResult)
	proposal := `{"reply_draft":"新"}`
	for _, id := range []int64{moved, kept} {
		if ok, err := fixture.advice.SetProposal(fixture.ctx, id, &proposal, nil, adviceNow); err != nil || !ok {
			t.Fatalf("propose: %v %v", ok, err)
		}
	}

	_, movedErr := fixture.advice.AdoptDraft(fixture.ctx, moved, strings.Replace(decisionResult, `"action"`, `"fyi"`, 1), false, nil, adviceNow)
	_, keptErr := fixture.advice.AdoptDraft(fixture.ctx, kept, strings.Replace(decisionResult, "原草稿", "新", 1), false, nil, adviceNow)

	if movedErr != nil || keptErr != nil || !slices.Equal(fixture.records(t), []string{line(moved, "kind", `{"from":"action","to":"fyi"}`)}) {
		t.Fatalf("errors %v %v, records %v", movedErr, keptErr, fixture.records(t))
	}
}

// Feature: 記錄擁有者對建議的決定
//
//	Scenario: 轉待辦記連結的待辦編號；沒連上不記；建立待辦時自動帶上的連結不記
//	  Given 兩張建議
//	  When 一張連結待辦兩次，另一張由建立待辦帶 advice id 連結
//	  Then 只有第一次連結有紀錄
//
// spectra-scenario: habit-learning / Automatic actions are not recorded
func Test_Decisions_AddToTodos(t *testing.T) {
	fixture := newDecisionFixture(t)
	owned, automatic := fixture.sent(t, 1, decisionResult), fixture.sent(t, 2, decisionResult)

	_, first := realTodo(fixture.ctx, t, fixture.db)
	_, second := realTodo(fixture.ctx, t, fixture.db)
	linked, err := fixture.advice.SetTodoRef(fixture.ctx, owned, first, "", adviceNow)
	again, againErr := fixture.advice.SetTodoRef(fixture.ctx, owned, second, "", adviceNow)
	todoID, createErr := NewTodoRepository(fixture.db).Create(fixture.ctx, todo.Draft{Title: "自動", AdviceID: &automatic, At: adviceNow})

	if err != nil || againErr != nil || createErr != nil || !linked || again ||
		!slices.Equal(statusOf(fixture.ctx, t, fixture.advice, automatic).TodoIDs, []int64{todoID}) ||
		!slices.Equal(fixture.records(t), []string{line(owned, "todo", `{"ref":"`+first+`"}`)}) {
		t.Fatalf("errors %v %v %v, records %v", err, againErr, createErr, fixture.records(t))
	}
}

// Feature: 記錄擁有者對建議的決定
//
//	Scenario: 記下來記記憶編號；知會卡同時略過時不另記略過
//	  Given 一張知會分類的建議
//	  When 記下來
//	  Then 只有一筆 memo
func Test_Decisions_SaveAMemory(t *testing.T) {
	fixture := newDecisionFixture(t)
	id := fixture.sent(t, 1, decisionFYI)

	saved, err := fixture.advice.SaveMemo(fixture.ctx, id, inbox.MemoSave{Memo: inbox.AdviceMemo{Title: "t", Content: "c"}}, adviceNow)

	if err != nil || !saved.Dismissed || !slices.Equal(fixture.records(t), []string{line(id, "memo", fmt.Sprintf(`{"memory_id":%d}`, saved.MemoryID))}) {
		t.Fatalf("saved %+v %v, records %v", saved, err, fixture.records(t))
	}
}

// Feature: 記錄擁有者對建議的決定
//
//	Scenario: 手動送出成功記草稿與送出文字（各截 500 字）；自動代問、失敗、重複標記不記
//	  Given 一張建議的三筆待送出
//	  When 手動的標記送出兩次、自動的標記送出、另一筆手動的標記失敗
//	  Then 只有一筆 send 紀錄，時間是送出紀錄的時間
//
// spectra-scenario: habit-learning / Automatic actions are not recorded
func Test_Decisions_ManualSend(t *testing.T) {
	fixture := newDecisionFixture(t)
	outbound := NewInboxAdviceOutboundRepository(fixture.db)
	id := fixture.sent(t, 1, decisionResult)
	begin := func(origin, text string) int64 {
		send, _, err := outbound.Begin(fixture.ctx, inbox.NewOutbound{AdviceID: id, Origin: origin, Kind: inbox.OutboundDraft, Text: text, ChatID: -100}, adviceNow)
		if err != nil {
			t.Fatal(err)
		}
		return send
	}
	manual := begin(inbox.OutboundManual, strings.Repeat("字", 501))
	first := outbound.MarkSent(fixture.ctx, manual, 71)
	second := outbound.MarkSent(fixture.ctx, manual, 72)
	automatic := outbound.MarkSent(fixture.ctx, begin(inbox.OutboundAuto, "自動問"), 73)
	failed := outbound.MarkFailed(fixture.ctx, begin(inbox.OutboundManual, "沒送出"), "stale")

	var at []string
	if err := fixture.db.Raw(`SELECT created_at FROM inbox_owner_decisions`).Scan(&at).Error; err != nil {
		t.Fatal(err)
	}
	want := []string{line(id, "send", `{"draft":"原草稿","sent":"`+strings.Repeat("字", 500)+`"}`)}
	if first != nil || second != nil || automatic != nil || failed != nil || !slices.Equal(fixture.records(t), want) || !slices.Equal(at, []string{stamp(adviceNow)}) {
		t.Fatalf("errors %v %v %v %v, records %v at %v", first, second, automatic, failed, fixture.records(t), at)
	}
}

// Feature: 記錄擁有者對建議的決定
//
//	Scenario: 回答問題只記實際改變的題目，問題與回答各截 300 字
//	  Given 一張有兩個問題的建議
//	  When 先回答第一題，再把第一題原樣帶上並回答第二題，最後只提草稿
//	  Then 兩筆 answer，各是當次改變的題目
func Test_Decisions_AnswersThatChanged(t *testing.T) {
	fixture := newDecisionFixture(t)
	id := fixture.sent(t, 1, decisionResult)
	long := strings.Repeat("答", 301)
	set := func(proposal, answers *string) {
		if ok, err := fixture.advice.SetProposal(fixture.ctx, id, proposal, answers, adviceNow); err != nil || !ok {
			t.Fatalf("set: %v %v", ok, err)
		}
	}
	one, two, proposal := `{"0":"全部"}`, `{"0":"全部","1":"`+long+`"}`, `{"reply_draft":"新"}`

	set(nil, &one)
	set(nil, &two)
	set(&proposal, &two)

	want := []string{
		line(id, "answer", `{"answer":"全部","question":"範圍？"}`),
		line(id, "answer", `{"answer":"`+strings.Repeat("答", 300)+`","question":"期限？"}`),
	}
	if !slices.Equal(fixture.records(t), want) {
		t.Fatalf("records %v", fixture.records(t))
	}
}

// Feature: 記錄擁有者對建議的決定
//
//	Scenario: 重新評估結案與待辦連動結案不記
//	  Given 一張連著待辦的建議
//	  When 待辦完成使建議結案
//	  Then 沒有紀錄
//
// spectra-scenario: habit-learning / Automatic actions are not recorded
func Test_Decisions_ClosedByTodoIsNotRecorded(t *testing.T) {
	fixture := newDecisionFixture(t)
	todos := NewTodoRepository(fixture.db)
	id := fixture.sent(t, 1, decisionResult)
	todoID, err := todos.Create(fixture.ctx, todo.Draft{Title: "自動", AdviceID: &id, At: adviceNow})
	if err != nil {
		t.Fatal(err)
	}

	_, err = todocommand.NewSetTodoStatus(todos, silentPublisher{}, func() time.Time { return adviceNow }).Handle(fixture.ctx, todoID, todo.StatusDone)

	if err != nil || statusOf(fixture.ctx, t, fixture.advice, id).ResolvedAt == nil || len(fixture.records(t)) != 0 {
		t.Fatalf("err %v, records %v", err, fixture.records(t))
	}
}

// Feature: 記錄擁有者對建議的決定
//
//	Scenario: 既有清理刪掉過期的紀錄與已處理的舊提議，pending 與新的留下
//	  Given 31 天前與今天的紀錄、各種狀態的舊提議
//	  When 以 30 天前為界清理
//	  Then 只剩今天的紀錄、舊的 pending 提議與新的提議
func Test_Decisions_PrunedWithTheAdvice(t *testing.T) {
	fixture := newDecisionFixture(t)
	old, recent := stamp(adviceNow.AddDate(0, 0, -31)), stamp(adviceNow)
	for _, statement := range []string{
		`INSERT INTO inbox_owner_decisions (source_chat_id, action, created_at) VALUES (-100, 'dismiss', '` + old + `'), (-200, 'dismiss', '` + recent + `')`,
		`INSERT INTO inbox_habit_proposals (run_date, slot, text, reason, status, decided_at, created_at) VALUES
			('2026-10-01', 1, '舊的待定', '', 'pending', NULL, '` + old + `'),
			('2026-10-01', 2, '舊的拒絕', '', 'rejected', '` + old + `', '` + old + `'),
			('2026-10-01', 3, '舊的過期', '', 'expired', NULL, '` + old + `'),
			('2026-11-22', 1, '新的拒絕', '', 'rejected', '` + recent + `', '` + recent + `')`,
	} {
		if err := fixture.db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}

	_, err := fixture.advice.Prune(fixture.ctx, adviceNow.AddDate(0, 0, -30))

	var chats []int64
	var texts []string
	scanErr := fixture.db.Raw(`SELECT source_chat_id FROM inbox_owner_decisions`).Scan(&chats).Error
	textErr := fixture.db.Raw(`SELECT text FROM inbox_habit_proposals ORDER BY id`).Scan(&texts).Error
	if err != nil || scanErr != nil || textErr != nil || !slices.Equal(chats, []int64{-200}) || !slices.Equal(texts, []string{"舊的待定", "新的拒絕"}) {
		t.Fatalf("errors %v %v %v, decisions %v, proposals %v", err, scanErr, textErr, chats, texts)
	}
}

// Feature: 記錄擁有者對建議的決定
//
//	Scenario: 略過帶原因時記在 detail，還原帶回最新一次略過的原因；沒有原因的略過與它的還原都是 NULL
//	  Given 兩張已送出的建議
//	  When 第一張標為不需要後還原、再標為已處理；第二張不帶原因略過後還原
//	  Then 第一張依序是 {"reason":"not_needed"}、還原 {"reason":"not_needed"}、{"reason":"handled"}；第二張的略過與還原都沒有 detail
//
// spectra-scenario: habit-learning / Dismiss records its reason
// spectra-scenario: habit-learning / Restore carries the reason it undoes
// spectra-scenario: habit-learning / Dismiss without a reason
func Test_Decisions_DismissReason(t *testing.T) {
	fixture := newDecisionFixture(t)
	first := fixture.sent(t, 1, decisionResult)
	second := fixture.sent(t, 2, decisionResult)
	handled, notNeeded := inbox.DismissHandled, inbox.DismissNotNeeded

	errs := []error{
		fixture.advice.Dismiss(fixture.ctx, first, &notNeeded, adviceNow),
		fixture.advice.Restore(fixture.ctx, first, adviceNow.Add(time.Minute)),
		fixture.advice.Dismiss(fixture.ctx, first, &handled, adviceNow.Add(2*time.Minute)),
		fixture.advice.Dismiss(fixture.ctx, second, nil, adviceNow),
		fixture.advice.Restore(fixture.ctx, second, adviceNow.Add(time.Minute)),
	}

	want := []string{
		line(first, "dismiss", `{"reason":"not_needed"}`), line(first, "restore", `{"reason":"not_needed"}`),
		line(first, "dismiss", `{"reason":"handled"}`), line(second, "dismiss", "-"), line(second, "restore", "-"),
	}
	if slices.ContainsFunc(errs, func(err error) bool { return err != nil }) || !slices.Equal(fixture.records(t), want) {
		t.Fatalf("errors %v, records %v", errs, fixture.records(t))
	}
}

// Feature: 每天整理習慣
//
//	Scenario: 每日整理只讀不需要的略過與還原，已處理與原因不明的在 50 筆上限之前就排除
//	  Given 今天依序有一筆不需要的略過、一筆加入待辦，之後是 3 筆已處理的略過、1 筆原因不明的略過、1 筆原因不明的還原與 1 筆已處理的還原
//	  When 以上限 2 讀今天的紀錄
//	  Then 讀到的是不需要的略過與加入待辦，被排除的紀錄不佔上限
//
// spectra-scenario: habit-learning / Handled dismissals are not analysed
func Test_Decisions_SinceLeavesOutHandledAndUnknownDismissals(t *testing.T) {
	fixture := newDecisionFixture(t)
	insert := func(minute int, action, detail string) {
		t.Helper()
		var stored any
		if detail != "" {
			stored = detail
		}
		err := fixture.db.Exec(`INSERT INTO inbox_owner_decisions (source_chat_id, action, detail, created_at) VALUES (-100, ?, ?, ?)`,
			action, stored, stamp(adviceNow.Add(time.Duration(minute)*time.Minute))).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	insert(1, "dismiss", `{"reason":"not_needed"}`)
	insert(2, "todo", `{"ref":"12"}`)
	for minute := 3; minute <= 5; minute++ {
		insert(minute, "dismiss", `{"reason":"handled"}`)
	}
	insert(6, "dismiss", "")
	insert(7, "restore", "")
	insert(8, "restore", `{"reason":"handled"}`)

	decisions, err := NewInboxHabitRepository(fixture.db).DecisionsSince(fixture.ctx, adviceNow, 2)

	var got []string
	for _, decision := range decisions {
		got = append(got, string(decision.Action)+" "+*decision.Detail)
	}
	if err != nil || !slices.Equal(got, []string{`dismiss {"reason":"not_needed"}`, `todo {"ref":"12"}`}) {
		t.Fatalf("err %v, decisions %v", err, got)
	}
}

// Feature: 記錄擁有者對建議的決定
//
//	Scenario: 還原只帶它所還原的那次略過的原因；記下來收起的建議再還原沒有原因
//	  Given 一張已送出的知會建議
//	  When 標為不需要後還原，再記下來（收起建議），然後還原
//	  Then 第一次還原是 {"reason":"not_needed"}，第二次還原沒有 detail
//
// spectra-scenario: habit-learning / Restore carries the reason it undoes
// spectra-scenario: habit-learning / Restore after a memory has no reason
func Test_Decisions_RestoreAfterAMemoHasNoReason(t *testing.T) {
	fixture := newDecisionFixture(t)
	id := fixture.sent(t, 1, decisionFYI)
	notNeeded := inbox.DismissNotNeeded

	dismissErr := fixture.advice.Dismiss(fixture.ctx, id, &notNeeded, adviceNow)
	firstErr := fixture.advice.Restore(fixture.ctx, id, adviceNow.Add(time.Minute))
	saved, memoErr := fixture.advice.SaveMemo(fixture.ctx, id, inbox.MemoSave{Memo: inbox.AdviceMemo{Title: "t", Content: "c"}}, adviceNow.Add(2*time.Minute))
	secondErr := fixture.advice.Restore(fixture.ctx, id, adviceNow.Add(3*time.Minute))

	want := []string{
		line(id, "dismiss", `{"reason":"not_needed"}`), line(id, "restore", `{"reason":"not_needed"}`),
		line(id, "memo", fmt.Sprintf(`{"memory_id":%d}`, saved.MemoryID)), line(id, "restore", "-"),
	}
	if errs := []error{dismissErr, firstErr, memoErr, secondErr}; slices.ContainsFunc(errs, func(err error) bool { return err != nil }) || !saved.Dismissed || !slices.Equal(fixture.records(t), want) {
		t.Fatalf("errors %v, saved %+v, records %v", errs, saved, fixture.records(t))
	}
}
