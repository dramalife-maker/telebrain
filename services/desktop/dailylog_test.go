package desktop_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"telebrain/services/desktop"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// Feature: 系統匣模式的日誌
//
//	Scenario: 日誌依台灣日期每日輪替，檔名與 /api/logs 讀的一致（go-desktop-shell: Tray-mode logs and failures）
//	  Given 資料庫旁尚不存在的 logs 目錄與可調的時鐘（UTC 17:30 已是台灣隔天）
//	  When 寫兩行，時鐘過了台灣午夜再寫一行
//	  Then 目錄被建立；前兩行在 telebrain.log.2026-11-22，第三行在 telebrain.log.2026-11-23
func Test_DailyLog_RotatesByTaiwanDate(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "logs")
	clock := time.Date(2026, 11, 21, 17, 30, 0, 0, time.UTC)
	log, err := desktop.OpenDailyLog(directory, func() time.Time { return clock })
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()

	_, _ = log.Write([]byte("one\n"))
	_, _ = log.Write([]byte("two\n"))
	clock = clock.Add(23 * time.Hour)
	_, _ = log.Write([]byte("three\n"))

	if got := readFile(t, filepath.Join(directory, "telebrain.log.2026-11-22")); got != "one\ntwo\n" {
		t.Fatalf("first day = %q", got)
	}
	if got := readFile(t, filepath.Join(directory, "telebrain.log.2026-11-23")); got != "three\n" {
		t.Fatalf("second day = %q", got)
	}
}

// Feature: 系統匣模式的日誌
//
//	Scenario: 日誌目錄建不起來時回錯誤（go-desktop-shell: Tray-mode logs and failures）
//	  Given 預定的 logs 路徑被一個檔案佔住
//	  When 開啟日誌
//	  Then 回傳錯誤
func Test_OpenDailyLog_UncreatableDirectory_IsAnError(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "logs")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	log, err := desktop.OpenDailyLog(blocker, time.Now)

	if err == nil {
		_ = log.Close()
		t.Fatal("expected an error")
	}
}

// Feature: 系統匣模式的日誌
//
//	Scenario: 清掉滿 7 天的舊日誌，其他檔案不動（go-desktop-shell: Tray-mode logs and failures）
//	  Given 今天 2026-11-21（台灣）與 11-21、11-15、11-14、11-01 的日誌，另有 notes.txt 與日期格式錯誤的日誌檔
//	  When 保留 7 天地清理
//	  Then 11-14 與 11-01 被刪（共 2 個），11-21、11-15、notes.txt 與格式錯誤的檔案都在
func Test_PurgeOldLogs(t *testing.T) {
	directory := t.TempDir()
	names := []string{"telebrain.log.2026-11-21", "telebrain.log.2026-11-15", "telebrain.log.2026-11-14", "telebrain.log.2026-11-01", "notes.txt", "telebrain.log.2026-1-2"}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	today := time.Date(2026, 11, 21, 3, 0, 0, 0, time.UTC)

	deleted, err := desktop.PurgeOldLogs(directory, today, 7)

	if err != nil || deleted != 2 {
		t.Fatalf("deleted %d, err %v", deleted, err)
	}
	for _, kept := range []string{"telebrain.log.2026-11-21", "telebrain.log.2026-11-15", "notes.txt", "telebrain.log.2026-1-2"} {
		if _, statErr := os.Stat(filepath.Join(directory, kept)); statErr != nil {
			t.Fatalf("%s was removed", kept)
		}
	}
}
