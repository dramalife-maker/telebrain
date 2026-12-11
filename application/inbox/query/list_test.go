package query_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"telebrain/application/inbox/query"
	"telebrain/application/userclient/unit_test/fake"
	"telebrain/domain/inbox"
	"telebrain/domain/memory"
	settingsdomain "telebrain/domain/settings"
)

var taipei = time.FixedZone("+08", 8*3600)

type candidatesFake struct {
	inbox.CandidateRepository
	pending []inbox.Candidate
	err     error
}

func (repository candidatesFake) ListPending(context.Context) ([]inbox.Candidate, error) {
	return repository.pending, repository.err
}

// adviceFake lists a fixed set of advice and the sources they own.
type adviceFake struct {
	inbox.AdviceRepository
	active   []inbox.AdviceBatch
	surfaced map[inbox.SourceRef]struct{}
	waiting  map[int64]bool
}

func (repository adviceFake) ListAwaitingOwner(context.Context, []int64) (map[int64]bool, error) {
	return repository.waiting, nil
}

func (repository adviceFake) ListActive(context.Context) ([]inbox.AdviceBatch, error) {
	return repository.active, nil
}

func (repository adviceFake) SurfacedSources(context.Context) (map[inbox.SourceRef]struct{}, error) {
	return repository.surfaced, nil
}

// memoriesFake has saved no memory.
type memoriesFake struct{}

func (memoriesFake) ListBySourceAdvice(context.Context, []int64) ([]memory.Memory, error) {
	return nil, nil
}

type stateFake struct{ last *time.Time }

func (state stateFake) LastEnd(context.Context) (*time.Time, error) { return state.last, nil }

func (state stateFake) ImportOnce(context.Context, *time.Time) (bool, error) { return false, nil }

func loaded(configured bool) *fake.Settings {
	config := settingsdomain.NewFirstRunConfig()
	config.Inbox.UserClientConfigured = configured
	return &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
}

// Feature: 收件匣列表
//
//	Scenario: 列出待處理候選（新的在前），超過 7 天的標為過期且不計入 pending_count；附上上次與下次 digest 時間（go-inbox-candidates: Digest and inbox API parity）
//	  Given 現在是 2026-11-22 14:20（+08:00），兩筆候選：8 天前建立與剛建立；上次 digest 結束在 12:30
//	  When 列出
//	  Then 兩筆都列出、順序照 repository；只有 8 天前那筆 Expired；PendingCount 為 1；LastDigestAt 為 12:30、NextDigestAt 為當天 20:00
func Test_ListInbox_FlagsExpiredCandidates(t *testing.T) {
	now := time.Date(2026, 11, 22, 14, 20, 0, 0, taipei)
	last := time.Date(2026, 11, 22, 12, 30, 0, 0, taipei)
	candidates := candidatesFake{pending: []inbox.Candidate{
		{ID: 2, CreatedAt: now.Add(-time.Minute)},
		{ID: 1, CreatedAt: now.AddDate(0, 0, -8)},
	}}

	listing, err := query.NewListInbox(loaded(true), candidates, stateFake{last: &last}, adviceFake{}, memoriesFake{}, func() time.Time { return now }).Handle(t.Context())

	if err != nil || !listing.Enabled || len(listing.Candidates) != 2 || listing.Candidates[0].ID != 2 || listing.Candidates[0].Expired || !listing.Candidates[1].Expired || listing.PendingCount != 1 ||
		listing.LastDigestAt == nil || !listing.LastDigestAt.Equal(last) || listing.NextDigestAt == nil || !listing.NextDigestAt.Equal(time.Date(2026, 11, 22, 20, 0, 0, 0, taipei)) {
		t.Fatalf("listing %+v, err %v", listing, err)
	}
}

// Feature: 收件匣列表
//
//	Scenario: 使用者帳號未設定、設定尚未建立時列表為停用；讀取失敗回錯誤（go-inbox-candidates: Digest and inbox API parity）
//	  Given user_client_configured 為假、尚未存設定、設定讀取失敗
//	  When 列出與查啟用狀態
//	  Then 前兩者 Enabled 為假且不讀候選；最後一個回錯誤
func Test_ListInbox_DisabledWithoutConfiguration(t *testing.T) {
	broken := candidatesFake{err: errors.New("candidates must not be read")}
	now := func() time.Time { return time.Date(2026, 11, 22, 14, 20, 0, 0, taipei) }
	empty := &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}}
	unreadable := &fake.Settings{LoadError: errors.New("database is locked")}

	off, offErr := query.NewListInbox(loaded(false), broken, stateFake{}, adviceFake{}, memoriesFake{}, now).Handle(t.Context())
	none, noneErr := query.NewListInbox(empty, broken, stateFake{}, adviceFake{}, memoriesFake{}, now).Handle(t.Context())
	enabled, enabledErr := query.NewListInbox(unreadable, broken, stateFake{}, adviceFake{}, memoriesFake{}, now).Enabled(t.Context())

	if offErr != nil || off.Enabled || noneErr != nil || none.Enabled || enabledErr == nil || enabled {
		t.Fatalf("off %+v %v, none %+v %v, enabled %v %v", off, offErr, none, noneErr, enabled, enabledErr)
	}
}

// Feature: 收件匣列表
//
//	Scenario: 建議持有來源的候選不列出；列出進行中的建議與它的結構化內容，超過 7 天的建議標為過期且不計入 pending_count（go-inbox-advice: The digest excludes advice-owned sources）
//	  Given 兩筆候選（其中訊息 1 由建議持有），兩則建議：剛送出（結果可讀）與 8 天前送出（結果無法解析）
//	  When 列出
//	  Then 只列出訊息 2 的候選；兩則建議照 repository 順序列出，第一則帶摘要與下一步、第二則 Expired 且內容為空；PendingCount 為 2（候選 1 加剛送出的建議）
func Test_ListInbox_ListsAdviceAndHidesItsSources(t *testing.T) {
	now := time.Date(2026, 11, 22, 14, 20, 0, 0, taipei)
	fresh, old := now.Add(-time.Hour), now.AddDate(0, 0, -8)
	readable := `{"decision":"suggest","summary":"對方請確認範圍","facts":["f"],"questions":["q"],"next_step":"回覆釐清","reply_draft":null}`
	garbled := "not json"
	candidates := candidatesFake{pending: []inbox.Candidate{
		{ID: 1, ChatID: -100, ThreadKey: "42", MessageID: 1, CreatedAt: now.Add(-time.Minute)},
		{ID: 2, ChatID: -100, ThreadKey: "42", MessageID: 2, CreatedAt: now.Add(-time.Minute)},
	}}
	advice := adviceFake{
		surfaced: map[inbox.SourceRef]struct{}{{ChatID: -100, ThreadKey: "42", MessageID: 1}: {}},
		active: []inbox.AdviceBatch{
			{ID: 10, Status: inbox.AdviceSent, SentAt: &fresh, ResultJSON: &readable},
			{ID: 11, Status: inbox.AdviceSent, SentAt: &old, ResultJSON: &garbled},
		},
	}

	listing, err := query.NewListInbox(loaded(true), candidates, stateFake{}, advice, memoriesFake{}, func() time.Time { return now }).Handle(t.Context())

	if err != nil || len(listing.Candidates) != 1 || listing.Candidates[0].MessageID != 2 || len(listing.Advice) != 2 || listing.PendingCount != 2 {
		t.Fatalf("listing %+v, err %v", listing, err)
	}
	first, second := listing.Advice[0], listing.Advice[1]
	if first.ID != 10 || first.Expired || first.Suggestion.Summary != "對方請確認範圍" || first.Suggestion.NextStep != "回覆釐清" || second.ID != 11 || !second.Expired || second.Suggestion.Summary != "" {
		t.Fatalf("advice %+v", listing.Advice)
	}
}

// Feature: 收件匣列表
//
//	Scenario: 已加入待辦的建議照樣列出但不計入 pending_count（inbox-http-api: Inbox listing API）
//	  Given 一則今天送出、連著待辦 58 的開啟中建議
//	  When 列出
//	  Then 清單帶著它與 todo_ref，PendingCount 為 0
//
// spectra-scenario: inbox-http-api / Advice added to todos is not pending
func Test_ListInbox_AdviceAddedToTodosIsNotPending(t *testing.T) {
	now := time.Date(2026, 11, 22, 14, 20, 0, 0, taipei)
	sent := now.Add(-time.Hour)
	advice := adviceFake{active: []inbox.AdviceBatch{{ID: 197, SentAt: &sent, TodoIDs: []int64{58}}}}

	listing, err := query.NewListInbox(loaded(true), candidatesFake{}, stateFake{}, advice, memoriesFake{}, func() time.Time { return now }).Handle(t.Context())

	if err != nil || len(listing.Advice) != 1 || !listing.Advice[0].HasTodo() || listing.PendingCount != 0 {
		t.Fatalf("listing %+v, err %v", listing, err)
	}
}

// Feature: 收件匣列表
//
//	Scenario: 標記等擁有者的建議為 Waiting；已加入待辦的不帶
//	  Given 兩則帶標記的建議，其中一則連著待辦
//	  When 列出
//	  Then 只有沒連待辦的那則 Waiting
func Test_ListInbox_AdviceAddedToTodosNoLongerWaits(t *testing.T) {
	now := time.Date(2026, 11, 22, 14, 20, 0, 0, taipei)
	sent := now.Add(-time.Hour)
	result := `{"decision":"suggest","summary":"s","awaiting_owner_since":"2026-11-22 13:00:00+08:00"}`
	advice := adviceFake{
		active:  []inbox.AdviceBatch{{ID: 1, SentAt: &sent, ResultJSON: &result}, {ID: 2, SentAt: &sent, ResultJSON: &result, TodoIDs: []int64{58}}},
		waiting: map[int64]bool{1: true, 2: true},
	}

	listing, err := query.NewListInbox(loaded(true), candidatesFake{}, stateFake{}, advice, memoriesFake{}, func() time.Time { return now }).Handle(t.Context())

	if err != nil || len(listing.Advice) != 2 || !listing.Advice[0].Waiting || listing.Advice[1].Waiting {
		t.Fatalf("listing %+v, err %v", listing, err)
	}
}
