package rdbms

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
)

// Feature: 資料庫連線
//
//	Scenario: SQL log 不含綁定參數（settings-sqlite-store: Provider environment variables are secrets）
//	  Given 開啟的資料庫打開 GORM 的 debug log，log 導到記憶體
//	  When 寫入、查詢與一次失敗的寫入都帶秘密值當參數
//	  Then log 有 SQL 敘述，沒有任何參數值
func Test_Open_SQLLog_HidesBoundValues(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Close(db) })
	debug := db.Debug()
	if err := debug.Exec("CREATE TABLE secrets (value TEXT UNIQUE)").Error; err != nil {
		t.Fatal(err)
	}

	writeErr := debug.Exec("INSERT INTO secrets (value) VALUES (?)", "sk-bound-value").Error
	var found []string
	readErr := debug.Raw("SELECT value FROM secrets WHERE value = ?", "sk-bound-value").Scan(&found).Error
	duplicateErr := debug.Exec("INSERT INTO secrets (value) VALUES (?)", "sk-bound-value").Error

	if writeErr != nil || readErr != nil || duplicateErr == nil || len(found) != 1 {
		t.Fatalf("write %v read %v duplicate %v found %v", writeErr, readErr, duplicateErr, found)
	}
	if !strings.Contains(logged.String(), "INSERT INTO secrets (value) VALUES (?)") {
		t.Fatalf("the statements are not logged: %q", logged.String())
	}
	if strings.Contains(logged.String(), "sk-bound-value") {
		t.Fatalf("a bound value is logged: %q", logged.String())
	}
}
