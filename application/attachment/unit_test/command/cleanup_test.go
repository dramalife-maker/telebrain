package command_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"telebrain/application/attachment/command"
	"telebrain/application/attachment/unit_test/fake"
	"telebrain/domain/attachment"
)

var now = time.Date(2026, 11, 22, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))

func addDownload(t *testing.T, downloads *fake.Downloads, path string, age time.Duration) {
	t.Helper()
	err := downloads.Add(t.Context(), attachment.Download{
		ChatID: 1001, MessageID: "1", FileName: filepath.Base(path), AbsolutePath: path, TelegramFileID: "F", DownloadedAt: now.Add(-age),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, directory, name string) string {
	t.Helper()
	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newCleanup(downloads *fake.Downloads) *command.CleanupDownloads {
	return command.NewCleanupDownloads(downloads, func() time.Time { return now })
}

// Feature: 下載檔案清理
//
//	Scenario: 過期的檔案被刪、已不存在的檔案算成功、未過期的不動（go-attachments: Download retention cleanup parity）
//	  Given 保留 168 小時；一筆 8 天前且檔案存在、一筆 8 天前但檔案已不存在、一筆 1 天前且檔案存在
//	  When 清理
//	  Then 第一筆檔案被刪並標記 deleted 與刪除時間；第二筆標記 deleted；第三筆檔案與紀錄都不動；紀錄全部保留；沒有錯誤
func Test_CleanupDownloads_DeletesExpiredAndTreatsMissingAsDone(t *testing.T) {
	directory := t.TempDir()
	downloads := fake.NewDownloads()
	old, fresh := writeFile(t, directory, "old.pdf"), writeFile(t, directory, "fresh.pdf")
	addDownload(t, downloads, old, 8*24*time.Hour)
	addDownload(t, downloads, filepath.Join(directory, "gone.pdf"), 8*24*time.Hour)
	addDownload(t, downloads, fresh, 24*time.Hour)

	cleaned, err := newCleanup(downloads).Handle(t.Context(), 168*time.Hour)

	rows := downloads.Rows()
	_, oldErr := os.Stat(old)
	_, freshErr := os.Stat(fresh)
	if err != nil || cleaned != 2 || len(rows) != 3 {
		t.Fatalf("cleaned %d, err %v, rows %d", cleaned, err, len(rows))
	}
	if !os.IsNotExist(oldErr) || freshErr != nil {
		t.Fatalf("old %v, fresh %v", oldErr, freshErr)
	}
	if !rows[0].Deleted || rows[0].DeletedAt == nil || !rows[0].DeletedAt.Equal(now) || !rows[1].Deleted || rows[2].Deleted || rows[2].DeletedAt != nil {
		t.Fatalf("rows %+v", rows)
	}
}

// Feature: 下載檔案清理
//
//	Scenario: 保留期限變更在下一輪生效（go-attachments: Download retention cleanup parity）
//	  Given 一筆 5 天前下載的檔案
//	  When 先以 168 小時清理，再以 24 小時清理
//	  Then 第一次不動（0 筆）；第二次刪檔並標記 deleted（1 筆）
func Test_CleanupDownloads_RetentionChangeAppliesNextSweep(t *testing.T) {
	downloads := fake.NewDownloads()
	path := writeFile(t, t.TempDir(), "a.pdf")
	addDownload(t, downloads, path, 5*24*time.Hour)
	cleanup := newCleanup(downloads)

	first, firstErr := cleanup.Handle(t.Context(), 168*time.Hour)
	_, keptErr := os.Stat(path)
	second, secondErr := cleanup.Handle(t.Context(), 24*time.Hour)

	_, goneErr := os.Stat(path)
	if firstErr != nil || secondErr != nil || first != 0 || second != 1 || keptErr != nil || !os.IsNotExist(goneErr) || !downloads.Rows()[0].Deleted {
		t.Fatalf("first %d (%v), second %d (%v), kept %v, gone %v", first, firstErr, second, secondErr, keptErr, goneErr)
	}
}

// Feature: 下載檔案清理
//
//	Scenario: 刪不掉的檔案本輪跳過，其他紀錄照常處理，下一輪再試（go-attachments: Download retention cleanup parity）
//	  Given 兩筆過期紀錄：第一筆的路徑是非空目錄（刪除會失敗），第二筆是一般檔案
//	  When 清理
//	  Then 沒有錯誤；第一筆沒有標記 deleted；第二筆被刪並標記 deleted
func Test_CleanupDownloads_UndeletableFileIsSkipped(t *testing.T) {
	directory := t.TempDir()
	stuck := filepath.Join(directory, "stuck")
	if err := os.Mkdir(stuck, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, stuck, "child")
	downloads := fake.NewDownloads()
	addDownload(t, downloads, stuck, 10*24*time.Hour)
	addDownload(t, downloads, writeFile(t, directory, "ok.pdf"), 10*24*time.Hour)

	cleaned, err := newCleanup(downloads).Handle(t.Context(), 168*time.Hour)

	rows := downloads.Rows()
	if err != nil || cleaned != 1 || rows[0].Deleted || !rows[1].Deleted {
		t.Fatalf("cleaned %d, err %v, rows %+v", cleaned, err, rows)
	}
}

// Feature: 下載檔案清理
//
//	Scenario: 查詢失敗回傳錯誤，已清理過的紀錄不再處理（go-attachments: Download retention cleanup parity）
//	  Given 查詢會失敗的資料庫；另一個已清理過的紀錄
//	  When 清理
//	  Then 前者回傳錯誤；後者清理 0 筆
func Test_CleanupDownloads_ReadFailureAndAlreadyDeleted(t *testing.T) {
	failing := fake.NewDownloads()
	failing.FailExpired = errors.New("database is locked")
	done := fake.NewDownloads()
	addDownload(t, done, filepath.Join(t.TempDir(), "gone.pdf"), 10*24*time.Hour)
	cleanup := newCleanup(done)
	_, _ = cleanup.Handle(t.Context(), 168*time.Hour)

	_, failure := newCleanup(failing).Handle(context.Background(), 168*time.Hour)
	again, againErr := cleanup.Handle(t.Context(), 168*time.Hour)

	if failure == nil || againErr != nil || again != 0 {
		t.Fatalf("failure %v, again %d (%v)", failure, again, againErr)
	}
}
