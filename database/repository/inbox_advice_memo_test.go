package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/event"
	"telebrain/domain/inbox"
	"telebrain/domain/memory"
	"telebrain/domain/todo"

	"gorm.io/gorm"
)

const (
	fyiResultJSON    = `{"decision":"suggest","kind":"fyi","summary":"部署時間","facts":[],"questions":[],"next_step":"","memo":{"title":"草稿","content":"草稿內容"}}`
	actionResultJSON = `{"decision":"suggest","kind":"action","summary":"請確認","facts":[],"questions":["範圍？"],"next_step":"回覆"}`
)

type noticeRecorder struct{ added, updated []string }

func (recorder *noticeRecorder) Added(_ context.Context, content string, scope memory.Scope) {
	if scope.IsGlobal() {
		recorder.added = append(recorder.added, content)
	}
}

func (recorder *noticeRecorder) Updated(_ context.Context, content string, _ memory.Scope) {
	recorder.updated = append(recorder.updated, content)
}

type memoFixture struct {
	ctx       context.Context
	db        *gorm.DB
	advice    *InboxAdviceRepository
	memories  *MemoryRepository
	publisher *todofake.Publisher
	notices   *noticeRecorder
	save      *command.SaveAdviceMemo
}

func newMemoFixture(t *testing.T) *memoFixture {
	t.Helper()
	ctx, db, advice := adviceDatabase(t)
	fixture := &memoFixture{
		ctx: ctx, db: db, advice: advice, memories: NewMemoryRepository(db), publisher: &todofake.Publisher{}, notices: &noticeRecorder{},
	}
	fixture.save = command.NewSaveAdviceMemo(advice, fixture.publisher, fixture.notices, func() time.Time { return adviceNow })
	return fixture
}

// sent stores a delivered advice with resultJSON that owns the message.
func (fixture *memoFixture) sent(t *testing.T, message int64, resultJSON string) int64 {
	t.Helper()
	id := sentBatch(fixture.ctx, t, fixture.advice, message, 900+message)
	if err := fixture.db.Exec(`UPDATE inbox_advice_batches SET result_json = ? WHERE id = ?`, resultJSON, id).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

func (fixture *memoFixture) stored(t *testing.T) []memory.Memory {
	t.Helper()
	memories, err := fixture.memories.ListAll(fixture.ctx)
	if err != nil {
		t.Fatal(err)
	}
	return memories
}

var deployMemo = inbox.AdviceMemo{Title: "ProjectX v2.3 部署時間", Content: "2026-12-11 18:00 部署", Tag: "ProjectX", ExpiresAt: "2026-12-12"}

// Feature: 把建議的記憶草稿存進長期記憶
//
//	Scenario: 知會卡記下後寫全域記憶並略過；待辦卡保持開啟
//	  Given 一張知會卡與一張待辦卡
//	  When 各記下一次
//	  Then 寫入兩筆全域記憶（帶來源建議編號）；知會卡被略過、待辦卡仍開啟；各發布 memory 並通知全域新增
//
// spectra-scenario: inbox-http-api / Informational memo is saved and the Advice leaves the list
// spectra-scenario: inbox-http-api / Action memo keeps the Advice open
func Test_SaveAdviceMemo_AddsAGlobalMemory(t *testing.T) {
	fixture := newMemoFixture(t)
	informational := fixture.sent(t, 1, fyiResultJSON)
	action := fixture.sent(t, 2, actionResultJSON)

	first, firstErr := fixture.save.Handle(fixture.ctx, command.SaveMemoInput{AdviceID: informational, Memo: deployMemo})
	second, secondErr := fixture.save.Handle(fixture.ctx, command.SaveMemoInput{AdviceID: action, Memo: inbox.AdviceMemo{Content: " 只有內容 "}})

	if firstErr != nil || secondErr != nil || !first.Dismissed || second.Dismissed {
		t.Fatalf("first %+v %v, second %+v %v", first, firstErr, second, secondErr)
	}
	memories := fixture.stored(t)
	if len(memories) != 2 || !memories[0].IsGlobal() || memories[0].Title != deployMemo.Title || memories[0].Tag != "ProjectX" || memories[0].ExpiresAt != "2026-12-12" ||
		memories[0].SourceAdviceID == nil || *memories[0].SourceAdviceID != informational || memories[0].ID != first.MemoryID || memories[1].Content != "只有內容" {
		t.Fatalf("memories = %+v", memories)
	}
	if statusOf(fixture.ctx, t, fixture.advice, informational).DismissedAt == nil || !statusOf(fixture.ctx, t, fixture.advice, action).Open() {
		t.Fatal("only the informational advice must be dismissed")
	}
	if topics := fixture.publisher.Topics(); len(topics) != 2 || topics[0] != event.TopicMemory || len(fixture.notices.added) != 2 {
		t.Fatalf("published %v, notices %+v", topics, fixture.notices)
	}
}

// Feature: 把建議的記憶草稿存進長期記憶
//
//	Scenario: 指定要取代的記憶時改那一筆，範圍不變、不新增
//	  Given 一筆聊天範圍的記憶與一張知會卡
//	  When 以 replace_id 記下
//	  Then 該筆換成新內容、標題、標籤、有效期與來源建議；沒有新列；通知修改
//
// spectra-scenario: inbox-http-api / Memo replaces an existing memory
func Test_SaveAdviceMemo_ReplacesAMemory(t *testing.T) {
	fixture := newMemoFixture(t)
	scope := memory.Scope{ChatID: stringPointer("1001")}
	old, err := fixture.memories.Insert(fixture.ctx, memory.Memory{Content: "舊的", Scope: scope, Title: "舊標題", ExpiresAt: "2026-12-04"}, adviceNow)
	if err != nil {
		t.Fatal(err)
	}
	advice := fixture.sent(t, 1, fyiResultJSON)

	saved, err := fixture.save.Handle(fixture.ctx, command.SaveMemoInput{AdviceID: advice, Memo: deployMemo, ReplaceID: &old})

	memories := fixture.stored(t)
	if err != nil || saved.MemoryID != old || len(memories) != 1 || !memories[0].Scope.Equal(scope) || memories[0].Content != deployMemo.Content ||
		memories[0].Title != deployMemo.Title || memories[0].Tag != "ProjectX" || memories[0].ExpiresAt != "2026-12-12" || *memories[0].SourceAdviceID != advice {
		t.Fatalf("saved %+v %v, memories %+v", saved, err, memories)
	}
	if len(fixture.notices.updated) != 1 || len(fixture.notices.added) != 0 {
		t.Fatalf("notices = %+v", fixture.notices)
	}
}

// Feature: 把建議的記憶草稿存進長期記憶
//
//	Scenario: 不合法的草稿、不存在的取代目標、全域已滿都不寫入也不略過
//	  Given 一張知會卡
//	  When 以 61 字標題、空內容、不存在的 replace_id 記下；再把全域填滿後記下
//	  Then 各回對應錯誤；記憶不變、卡片仍開啟、不發布
//
// spectra-scenario: inbox-http-api / Invalid memo writes nothing
func Test_SaveAdviceMemo_RefusalWritesNothing(t *testing.T) {
	fixture := newMemoFixture(t)
	advice := fixture.sent(t, 1, fyiResultJSON)
	missing := int64(999)
	save := func(input command.SaveMemoInput) error {
		input.AdviceID = advice
		_, err := fixture.save.Handle(fixture.ctx, input)
		return err
	}

	longErr := save(command.SaveMemoInput{Memo: inbox.AdviceMemo{Title: strings.Repeat("字", 61), Content: "c"}})
	emptyErr := save(command.SaveMemoInput{Memo: inbox.AdviceMemo{Title: "t", Content: " "}})
	missingErr := save(command.SaveMemoInput{Memo: deployMemo, ReplaceID: &missing})
	before := len(fixture.stored(t))
	for range memory.MaxCount {
		if _, err := fixture.memories.Insert(fixture.ctx, memory.Memory{Content: "已滿"}, adviceNow); err != nil {
			t.Fatal(err)
		}
	}
	fullErr := save(command.SaveMemoInput{Memo: deployMemo})

	if !errors.Is(longErr, memory.ErrTitleTooLong) || !errors.Is(emptyErr, memory.ErrEmpty) || !errors.Is(missingErr, memory.ErrNotFound) || !errors.Is(fullErr, memory.ErrAtLimit) {
		t.Fatalf("errors: %v, %v, %v, %v", longErr, emptyErr, missingErr, fullErr)
	}
	if before != 0 || len(fixture.stored(t)) != memory.MaxCount || !statusOf(fixture.ctx, t, fixture.advice, advice).Open() || len(fixture.publisher.Topics()) != 0 {
		t.Fatalf("before %d, after %d, published %v", before, len(fixture.stored(t)), fixture.publisher.Topics())
	}
}

// Feature: 把建議的記憶草稿存進長期記憶
//
//	Scenario: 已略過、已解決、未送出與不存在的建議不能記；放超過 7 天的仍可記
//	  Given 已略過、已解決、尚未送出與送出超過 7 天的建議
//	  When 記下，另對不存在的編號記下
//	  Then 前三者回 ErrAdviceInvalidState、不存在回 ErrAdviceNotFound、超過 7 天的寫入成功
//
// spectra-scenario: inbox-http-api / Handled Advice rejects a memo
func Test_SaveAdviceMemo_RequiresAnOpenAdvice(t *testing.T) {
	fixture := newMemoFixture(t)
	dismissed, resolved, old := fixture.sent(t, 1, fyiResultJSON), fixture.sent(t, 2, fyiResultJSON), fixture.sent(t, 3, fyiResultJSON)
	unsent := readyBatch(fixture.ctx, t, fixture.advice, 4)
	for _, statement := range []struct {
		query string
		id    int64
	}{
		{`UPDATE inbox_advice_batches SET dismissed_at = sent_at WHERE id = ?`, dismissed},
		{`UPDATE inbox_advice_batches SET resolved_at = sent_at, resolved_by = 'reeval' WHERE id = ?`, resolved},
		{`UPDATE inbox_advice_batches SET sent_at = '2026-11-01 12:00:00+08:00' WHERE id = ?`, old},
	} {
		if err := fixture.db.Exec(statement.query, statement.id).Error; err != nil {
			t.Fatal(err)
		}
	}

	for _, id := range []int64{dismissed, resolved, unsent} {
		if _, err := fixture.save.Handle(fixture.ctx, command.SaveMemoInput{AdviceID: id, Memo: deployMemo}); !errors.Is(err, inbox.ErrAdviceInvalidState) {
			t.Fatalf("advice %d: %v", id, err)
		}
	}
	if _, err := fixture.save.Handle(fixture.ctx, command.SaveMemoInput{AdviceID: 9999, Memo: deployMemo}); !errors.Is(err, inbox.ErrAdviceNotFound) {
		t.Fatalf("unknown advice: %v", err)
	}
	if got := fixture.stored(t); len(got) != 0 {
		t.Fatalf("memories = %+v", got)
	}
	if _, err := fixture.save.Handle(fixture.ctx, command.SaveMemoInput{AdviceID: old, Memo: deployMemo}); err != nil || len(fixture.stored(t)) != 1 {
		t.Fatalf("an advice older than seven days: %v", err)
	}
}

func (fixture *memoFixture) kind(t *testing.T, id int64) inbox.AdviceKind {
	t.Helper()
	batch := statusOf(fixture.ctx, t, fixture.advice, id)
	var result inbox.AdviceAnalysisResult
	if batch.ResultJSON == nil || json.Unmarshal([]byte(*batch.ResultJSON), &result) != nil || result.Memo == nil {
		t.Fatalf("advice %d lost its result: %v", id, batch.ResultJSON)
	}
	return result.Kind
}

// Feature: 建議的卡片類型
//
//	Scenario: 連到待辦時同交易改成 action（加入待辦與 mytodo_add 兩條路）
//	  Given 兩張知會卡
//	  When 一張以 SetTodoRef 連待辦，另一張以帶 advice_id 的待辦建立連結，再記下其記憶
//	  Then 兩張都是 action 且 memo 保留；記下後不略過
//
// spectra-scenario: inbox-http-api / Adding an informational Advice to todos makes it an action
func Test_LinkingATodoMakesTheAdviceAnAction(t *testing.T) {
	fixture := newMemoFixture(t)
	added, created := fixture.sent(t, 1, fyiResultJSON), fixture.sent(t, 2, fyiResultJSON)

	_, reference := realTodo(fixture.ctx, t, fixture.db)
	linked, linkErr := fixture.advice.SetTodoRef(fixture.ctx, added, reference, "", adviceNow)
	_, createErr := NewTodoRepository(fixture.db).Create(fixture.ctx, todo.Draft{Title: "回覆", AdviceID: &created, At: adviceNow})
	saved, saveErr := fixture.save.Handle(fixture.ctx, command.SaveMemoInput{AdviceID: added, Memo: deployMemo})

	if !linked || linkErr != nil || createErr != nil || saveErr != nil {
		t.Fatal(linked, linkErr, createErr, saveErr)
	}
	if fixture.kind(t, added) != inbox.KindAction || fixture.kind(t, created) != inbox.KindAction {
		t.Fatalf("kinds %q %q", fixture.kind(t, added), fixture.kind(t, created))
	}
	if saved.Dismissed || !statusOf(fixture.ctx, t, fixture.advice, added).Open() || !statusOf(fixture.ctx, t, fixture.advice, created).HasTodo() {
		t.Fatalf("saved %+v", saved)
	}
}

// Feature: 建議的卡片類型
//
//	Scenario: 控制台與 Telegram 共用的加入待辦把知會卡轉成 action
//	  Given 一張持有來源訊息的知會卡
//	  When 以 AcceptAdvice 加入待辦
//	  Then kind 是 action、todo_ref 有值
//
// spectra-scenario: inbox-http-api / Adding an informational Advice to todos makes it an action
func Test_AcceptAdvice_MakesAnInformationalAdviceAnAction(t *testing.T) {
	fixture := newAcceptFixture(t)
	if ok, err := fixture.advice.CommitReevalUpdate(fixture.ctx, fixture.id, inbox.AdviceState{}, `{"decision":"suggest","summary":"s"}`, 10, nil, adviceNow); err != nil || !ok {
		t.Fatalf("prepare: %v %v", ok, err)
	}
	if err := fixture.advice.SetKind(fixture.ctx, fixture.id, inbox.KindFYI, adviceNow); err != nil {
		t.Fatal(err)
	}

	accepted, err := fixture.accept.Handle(fixture.ctx, fixture.id)

	batch, getErr := fixture.advice.Get(fixture.ctx, fixture.id)
	if err != nil || getErr != nil || accepted.Outcome != command.AdviceAdded || !batch.HasTodo() || !strings.Contains(*batch.ResultJSON, `"kind":"action"`) {
		t.Fatalf("accepted %+v %v, batch %+v %v", accepted, err, batch, getErr)
	}
}

// Feature: 提議修改記憶草稿與卡片類型
//
//	Scenario: 提議存下清理後的 memo 與 kind，採用後換掉建議內容但不寫長期記憶
//	  Given 一張知會卡
//	  When 提議新到期日與 kind action 並採用；另提議超長標題與未知 kind
//	  Then 建議的 memo 與 kind 換新、沒有任何記憶；不合法的提議回對應錯誤
//
// spectra-scenario: inbox-advice-thread / Discussion proposes a new expiry
// spectra-scenario: inbox-advice-thread / Discussion proposes turning an informational Advice into an action
func Test_ProposeAndAdoptMemo(t *testing.T) {
	fixture := newMemoFixture(t)
	advice := fixture.sent(t, 1, fyiResultJSON)
	propose := command.NewProposeAdvice(fixture.advice, func() time.Time { return adviceNow })
	adopt := command.NewAdoptAdviceDraft(fixture.advice, nil, noNotices{}, func() time.Time { return adviceNow })
	action, unknown := inbox.KindAction, inbox.AdviceKind("todo")

	proposeErr := propose.Handle(fixture.ctx, command.ProposeAdviceInput{AdviceID: advice, Kind: &action, Memo: &inbox.AdviceMemo{Title: " 新標題 ", Content: "新內容", ExpiresAt: "2026-12-13"}})
	adoptErr := adopt.Handle(fixture.ctx, advice)
	longErr := propose.Handle(fixture.ctx, command.ProposeAdviceInput{AdviceID: advice, Memo: &inbox.AdviceMemo{Title: strings.Repeat("字", 61), Content: "c"}})
	kindErr := propose.Handle(fixture.ctx, command.ProposeAdviceInput{AdviceID: advice, Kind: &unknown})

	if proposeErr != nil || adoptErr != nil {
		t.Fatal(proposeErr, adoptErr)
	}
	var result inbox.AdviceAnalysisResult
	if err := json.Unmarshal([]byte(*statusOf(fixture.ctx, t, fixture.advice, advice).ResultJSON), &result); err != nil {
		t.Fatal(err)
	}
	if result.Kind != inbox.KindAction || *result.Memo != (inbox.AdviceMemo{Title: "新標題", Content: "新內容", ExpiresAt: "2026-12-13"}) || len(fixture.stored(t)) != 0 {
		t.Fatalf("result %q %+v, memories %+v", result.Kind, result.Memo, fixture.stored(t))
	}
	if !errors.Is(longErr, memory.ErrTitleTooLong) || !errors.Is(kindErr, inbox.ErrAdviceKind) {
		t.Fatalf("refusals: %v, %v", longErr, kindErr)
	}
}

type noNotices struct{}

func (noNotices) RewriteNotice(context.Context, inbox.AdviceBatch, inbox.AdviceAnalysisResult) {}
