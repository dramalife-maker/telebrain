package repository

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/domain/attachment"

	"pkg/rdbms"
	"pkg/taipei"
)

func newDownloadRepository(t *testing.T) (*DownloadRepository, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "downloads.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	return NewDownloadRepository(db), ctx
}

func sampleDownload(messageID string, thread *int64, at time.Time) attachment.Download {
	return attachment.Download{
		ChatID: 1001, ThreadID: thread, MessageID: messageID, FileName: messageID + "_report.pdf",
		AbsolutePath: `E:\work\.brain\temp\` + messageID + "_report.pdf", TelegramFileID: "file-" + messageID, DownloadedAt: at,
	}
}

// Feature: doc_downloads 資料表
//
//	Scenario: 新增的紀錄可依期限查回，欄位原樣保存（go-attachments: Document attachment parity）
//	  Given 台灣時間 2026-11-22 10:00 下載的一筆（話題 55）與 11-10 下載的一筆（主聊天）
//	  When 以 2026-11-15 為期限查過期紀錄
//	  Then 只回 11-10 那筆，欄位（chat、thread 為空、message、檔名、路徑、file id、下載時間）與寫入一致且未刪除
func Test_DownloadRepository_AddAndExpired(t *testing.T) {
	repository, ctx := newDownloadRepository(t)
	thread := int64(55)
	recent := time.Date(2026, 11, 22, 10, 0, 0, 0, taipei.Location)
	old := time.Date(2026, 11, 10, 9, 30, 0, 0, taipei.Location)
	if err := repository.Add(ctx, sampleDownload("100", &thread, recent)); err != nil {
		t.Fatal(err)
	}
	if err := repository.Add(ctx, sampleDownload("90", nil, old)); err != nil {
		t.Fatal(err)
	}

	expired, err := repository.Expired(ctx, time.Date(2026, 11, 15, 0, 0, 0, 0, taipei.Location))

	if err != nil || len(expired) != 1 {
		t.Fatalf("expired %+v, %v", expired, err)
	}
	got := expired[0]
	if got.ID == 0 || got.ChatID != 1001 || got.ThreadID != nil || got.MessageID != "90" || got.FileName != "90_report.pdf" ||
		got.AbsolutePath != `E:\work\.brain\temp\90_report.pdf` || got.TelegramFileID != "file-90" || !got.DownloadedAt.Equal(old) || got.Deleted || got.DeletedAt != nil {
		t.Fatalf("download %+v", got)
	}
}

// Feature: doc_downloads 資料表
//
//	Scenario: 標記刪除後記下刪除時間、紀錄保留，之後不再列為過期（go-attachments: Download retention cleanup parity）
//	  Given 一筆 11-10 下載的紀錄
//	  When 在 2026-11-22 12:00 標記刪除，再查過期紀錄
//	  Then 查不到；資料列仍在且 deleted=1、deleted_at 是 2026-11-22 12:00:00+08:00
func Test_DownloadRepository_MarkDeleted(t *testing.T) {
	repository, ctx := newDownloadRepository(t)
	old := time.Date(2026, 11, 10, 9, 30, 0, 0, taipei.Location)
	if err := repository.Add(ctx, sampleDownload("90", nil, old)); err != nil {
		t.Fatal(err)
	}
	listed, _ := repository.Expired(ctx, time.Date(2026, 11, 15, 0, 0, 0, 0, taipei.Location))
	at := time.Date(2026, 11, 22, 12, 0, 0, 0, taipei.Location)

	err := repository.MarkDeleted(ctx, listed[0].ID, at)

	expired, expiredErr := repository.Expired(ctx, time.Date(2026, 12, 1, 0, 0, 0, 0, taipei.Location))
	var row struct {
		Deleted   int
		DeletedAt string
	}
	rowErr := repository.db.WithContext(ctx).Raw("SELECT deleted, deleted_at FROM doc_downloads").Scan(&row).Error
	if err != nil || expiredErr != nil || rowErr != nil || len(expired) != 0 || row.Deleted != 1 || row.DeletedAt != "2026-11-22 12:00:00+08:00" {
		t.Fatalf("err %v, expired %+v (%v), row %+v (%v)", err, expired, expiredErr, row, rowErr)
	}
}
