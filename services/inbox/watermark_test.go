package inbox_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"telebrain/services/inbox"
)

// memoryState is a DigestStateRepository that keeps one watermark.
type memoryState struct {
	set     bool
	lastEnd *time.Time
	imports int
}

func (state *memoryState) LastEnd(context.Context) (*time.Time, error) { return state.lastEnd, nil }

func (state *memoryState) ImportOnce(_ context.Context, lastEnd *time.Time) (bool, error) {
	state.imports++
	if state.set {
		return false, nil
	}
	state.set, state.lastEnd = true, lastEnd
	return true, nil
}

// Feature: digest watermark 匯入
//
//	Scenario: Rust 的 last_digest_end.utc（UTC 無時區）第一次啟動時匯入一次，之後檔案改了也不再匯入（go-inbox-candidates: Candidate tables are migrated from Rust data）
//	  Given 內容為 2026-11-22 04:30:00 的 last_digest_end.utc
//	  When 匯入、改寫檔案、再匯入
//	  Then 第一次存下 2026-11-22 12:30:00+08:00；第二次不改變已存的值
func Test_ImportWatermark_OnlyOnce(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "last_digest_end.utc")
	if err := os.WriteFile(path, []byte("2026-11-22 04:30:00\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &memoryState{}

	firstErr := inbox.ImportWatermark(t.Context(), inbox.Root(root), state)
	_ = os.WriteFile(path, []byte("2026-11-30 00:00:00"), 0o600)
	secondErr := inbox.ImportWatermark(t.Context(), inbox.Root(root), state)

	want := time.Date(2026, 11, 22, 12, 30, 0, 0, time.FixedZone("+08", 8*3600))
	if firstErr != nil || secondErr != nil || state.lastEnd == nil || !state.lastEnd.Equal(want) || state.imports != 2 {
		t.Fatalf("errors %v %v, watermark %v, import calls %d", firstErr, secondErr, state.lastEnd, state.imports)
	}
}

// Feature: digest watermark 匯入
//
//	Scenario: 沒有檔案或內容壞掉時匯入「尚無 digest」（go-inbox-candidates: Candidate tables are migrated from Rust data）
//	  Given 沒有 last_digest_end.utc；內容不是時間的檔案
//	  When 匯入
//	  Then 都沒有錯誤，存下的 watermark 為 nil
func Test_ImportWatermark_MissingOrGarbled(t *testing.T) {
	missing := &memoryState{}
	missingErr := inbox.ImportWatermark(t.Context(), inbox.Root(t.TempDir()), missing)

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "last_digest_end.utc"), []byte("yesterday noon"), 0o600); err != nil {
		t.Fatal(err)
	}
	garbled := &memoryState{}
	garbledErr := inbox.ImportWatermark(t.Context(), inbox.Root(root), garbled)

	if missingErr != nil || garbledErr != nil || !missing.set || missing.lastEnd != nil || !garbled.set || garbled.lastEnd != nil {
		t.Fatalf("missing %v %+v, garbled %v %+v", missingErr, missing, garbledErr, garbled)
	}
}
