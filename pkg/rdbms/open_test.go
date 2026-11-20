package rdbms

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// Feature: SQLite 連線
//
//	Scenario: 開啟不存在的檔案
//	  Given 暫存目錄下尚未存在的資料庫路徑
//	  When 呼叫 Open
//	  Then 建立檔案，並對每條連線啟用 WAL、foreign_keys 與 busy_timeout
func Test_Open_CreatesFileWithPragmas_MissingFile(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "new.db")

	db, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = Close(db) })

	tests := []struct {
		pragma string
		want   string
	}{
		{pragma: "journal_mode", want: "wal"},
		{pragma: "foreign_keys", want: "1"},
		{pragma: "busy_timeout", want: "5000"},
	}
	for _, testCase := range tests {
		t.Run(testCase.pragma, func(t *testing.T) {
			var got string
			if err := db.WithContext(ctx).Raw("PRAGMA " + testCase.pragma).Scan(&got).Error; err != nil {
				t.Fatal(err)
			}
			if got != testCase.want {
				t.Fatalf("PRAGMA %s = %q, want %q", testCase.pragma, got, testCase.want)
			}
		})
	}
}
