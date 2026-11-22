package inbox

import (
	"os"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
)

// Feature: JSONL 寫入安全
//
//	Scenario: prune 寫好暫存檔、尚未取代原檔時有新訊息 append，append 等 prune 結束，之後兩邊的紀錄都在（go-inbox-capture: JSONL writes do not lose records）
//	  Given 含一則過期與一則新紀錄的檔案，prune 停在「暫存檔已同步、取代原檔之前」
//	  When 此時為同一聊天 append 新訊息，之後放行 prune
//	  Then prune 在放行前沒有被 append 超前（append 尚未完成）；兩者結束後，檔案含原本新的紀錄與新 append 的紀錄、不含過期紀錄；沒有暫存檔
func Test_Prune_HoldsTheFileLockUntilTheRename(t *testing.T) {
	store := NewStore(Root(t.TempDir()))
	old := domain.Record{MessageID: 1, ChatID: 111, Direction: domain.In, Date: "2026-01-01T00:00:00+08:00", Text: ptr("過期")}
	fresh := domain.Record{MessageID: 2, ChatID: 111, Direction: domain.In, Date: "2026-11-21T00:00:00+08:00", Text: ptr("新")}
	for _, record := range []domain.Record{old, fresh} {
		if _, err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	staged, release := make(chan struct{}), make(chan struct{})
	store.beforeRename = func() {
		close(staged)
		<-release
	}
	pruned := make(chan error, 1)
	cutoff := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	go func() {
		_, err := store.Prune(111, cutoff, cutoff, nil)
		pruned <- err
	}()
	<-staged

	appended := make(chan error, 1)
	go func() {
		_, err := store.Append(domain.Record{MessageID: 3, ChatID: 111, Direction: domain.In, Date: "2026-11-22T00:00:00+08:00", Text: ptr("途中")})
		appended <- err
	}()
	select {
	case err := <-appended:
		t.Fatalf("append finished while the prune held the file (err %v)", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)

	if err := <-pruned; err != nil {
		t.Fatal(err)
	}
	if err := <-appended; err != nil {
		t.Fatal(err)
	}
	rows, err := store.Read(111)
	entries, _ := os.ReadDir(store.root + "/chats")
	if err != nil || len(rows) != 2 || rows[0].MessageID != 2 || rows[1].MessageID != 3 || len(entries) != 1 {
		t.Fatalf("rows %+v, err %v, entries %d", rows, err, len(entries))
	}
}

func ptr(value string) *string { return &value }
