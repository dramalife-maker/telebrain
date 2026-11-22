package query_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"telebrain/application/inbox/query"
	"telebrain/application/userclient/unit_test/fake"
	"telebrain/domain/inbox"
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

type stateFake struct{ last *time.Time }

func (state stateFake) LastEnd(context.Context) (*time.Time, error) { return state.last, nil }

func (state stateFake) ImportOnce(context.Context, *time.Time) (bool, error) { return false, nil }

func loaded(configured bool) *fake.Settings {
	config := settingsdomain.NewFirstRunConfig()
	config.Scheduler.Timezone = "Asia/Taipei"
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

	listing, err := query.NewListInbox(loaded(true), candidates, stateFake{last: &last}, func() time.Time { return now }).Handle(t.Context())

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

	off, offErr := query.NewListInbox(loaded(false), broken, stateFake{}, now).Handle(t.Context())
	none, noneErr := query.NewListInbox(empty, broken, stateFake{}, now).Handle(t.Context())
	enabled, enabledErr := query.NewListInbox(unreadable, broken, stateFake{}, now).Enabled(t.Context())

	if offErr != nil || off.Enabled || noneErr != nil || none.Enabled || enabledErr == nil || enabled {
		t.Fatalf("off %+v %v, none %+v %v, enabled %v %v", off, offErr, none, noneErr, enabled, enabledErr)
	}
}
