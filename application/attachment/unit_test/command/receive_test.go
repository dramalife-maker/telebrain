package command_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"telebrain/application/attachment/command"
	"telebrain/application/attachment/unit_test/fake"
	"telebrain/domain/attachment"
	"telebrain/domain/chat"
)

var downloadedAt = time.Date(2026, 11, 22, 3, 0, 0, 0, time.FixedZone("CST", 8*3600))

func document(messageID, name, fileID string, thread *string) chat.IncomingMessage {
	return chat.IncomingMessage{
		ConversationID: "1001", MessageID: messageID, ThreadID: thread, Text: "幫我看",
		Attachment: &chat.Attachment{FileName: name, FileID: fileID},
	}
}

func newReceive(content map[string]string) (*command.ReceiveDocument, *fake.Fetcher, *fake.Downloads) {
	fetcher, downloads := fake.NewFetcher(content), fake.NewDownloads()
	return command.NewReceiveDocument(fetcher, downloads, func() time.Time { return downloadedAt }), fetcher, downloads
}

// Feature: 文件附件下載
//
//	Scenario: 下載成功時存進 .brain/temp、寫入 doc_downloads 並回傳通知（go-attachments: Document attachment parity）
//	  Given 工作目錄與 chat 1001 話題 55 的文件 report.pdf（訊息 12345，file_id F1）
//	  When 處理這則訊息
//	  Then 檔案存成 <cwd>/.brain/temp/12345_report.pdf 且內容正確；doc_downloads 多一筆（chat 1001、thread 55、message 12345、檔名、絕對路徑、F1、未刪除）；回傳通知「[使用者上傳了檔案：.brain\temp\12345_report.pdf]」
func Test_ReceiveDocument_StoresRecordsAndNotifies(t *testing.T) {
	cwd := t.TempDir()
	receive, fetcher, downloads := newReceive(map[string]string{"F1": "%PDF-1"})
	thread := "55"

	notice := receive.Handle(t.Context(), cwd, document("12345", "report.pdf", "F1", &thread))

	wantPath := filepath.Join(cwd, ".brain", "temp", "12345_report.pdf")
	content, readErr := os.ReadFile(wantPath)
	rows := downloads.Rows()
	if notice != "[使用者上傳了檔案：.brain\\temp\\12345_report.pdf]\n" || readErr != nil || string(content) != "%PDF-1" {
		t.Fatalf("notice %q, content %q (%v), fetched %v", notice, content, readErr, fetcher.Fetched())
	}
	if len(rows) != 1 {
		t.Fatalf("rows %+v", rows)
	}
	row := rows[0]
	if row.ChatID != 1001 || row.ThreadID == nil || *row.ThreadID != 55 || row.MessageID != "12345" || row.FileName != "12345_report.pdf" ||
		row.AbsolutePath != wantPath || row.TelegramFileID != "F1" || row.Deleted || !row.DownloadedAt.Equal(downloadedAt) {
		t.Fatalf("row %+v", row)
	}
}

// Feature: 文件附件下載
//
//	Scenario: 沒有附件的訊息不處理（go-attachments: Document attachment parity）
//	  Given 純文字訊息
//	  When 處理這則訊息
//	  Then 通知為空字串、沒有下載、沒有記錄
func Test_ReceiveDocument_TextMessage_DoesNothing(t *testing.T) {
	receive, fetcher, downloads := newReceive(nil)

	notice := receive.Handle(t.Context(), t.TempDir(), chat.IncomingMessage{ConversationID: "1001", MessageID: "1", Text: "hi"})

	if notice != "" || len(fetcher.Fetched()) != 0 || len(downloads.Rows()) != 0 {
		t.Fatalf("notice %q, fetched %v, rows %v", notice, fetcher.Fetched(), downloads.Rows())
	}
}

// Feature: 文件附件下載
//
//	Scenario: 下載失敗時回失敗通知、不寫紀錄（go-attachments: Document attachment parity）
//	  Given 下載會失敗的 fetcher
//	  When 處理文件訊息
//	  Then 通知是「[附件下載失敗，agent 看不到這份檔案]」，doc_downloads 沒有新紀錄
func Test_ReceiveDocument_DownloadFailure_GivesFailureNotice(t *testing.T) {
	receive, fetcher, downloads := newReceive(nil)
	fetcher.FailWith = errors.New("file is too big")

	notice := receive.Handle(t.Context(), t.TempDir(), document("7", "big.zip", "F9", nil))

	if notice != attachment.FailureNotice || len(downloads.Rows()) != 0 {
		t.Fatalf("notice %q, rows %v", notice, downloads.Rows())
	}
}

// Feature: 文件附件下載
//
//	Scenario: 紀錄寫入失敗不影響通知；目錄建不起來時回失敗通知（go-attachments: Document attachment parity）
//	  Given doc_downloads 寫入會失敗；另一個工作目錄其實是檔案
//	  When 各處理一則文件訊息
//	  Then 前者仍回成功通知且檔案已存；後者回失敗通知且沒有下載
func Test_ReceiveDocument_RecordFailureAndUnusableDirectory(t *testing.T) {
	receive, _, downloads := newReceive(map[string]string{"F1": "x"})
	downloads.FailAdd = errors.New("database is locked")
	cwd := t.TempDir()
	notFolder := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notFolder, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	blocked, blockedFetcher, _ := newReceive(map[string]string{"F1": "x"})

	stored := receive.Handle(t.Context(), cwd, document("1", "a.txt", "F1", nil))
	refused := blocked.Handle(t.Context(), notFolder, document("2", "a.txt", "F1", nil))

	_, statErr := os.Stat(filepath.Join(cwd, ".brain", "temp", "1_a.txt"))
	if stored != attachment.Notice("1_a.txt") || statErr != nil {
		t.Fatalf("stored notice %q, stat %v", stored, statErr)
	}
	if refused != attachment.FailureNotice || len(blockedFetcher.Fetched()) != 0 {
		t.Fatalf("refused notice %q, fetched %v", refused, blockedFetcher.Fetched())
	}
}

// Feature: 文件附件下載
//
//	Scenario: 惡意檔名的文件只會存進 .brain/temp（go-attachments: Document attachment parity）
//	  Given 檔名含上層目錄、絕對路徑、磁碟機代號的文件
//	  When 處理文件訊息
//	  Then 工作目錄外沒有任何新檔案；.brain/temp 內有一個檔案，紀錄的絕對路徑在 .brain/temp 之下
func Test_ReceiveDocument_MaliciousNames_StayInTempDirectory_Table(t *testing.T) {
	names := []string{"../../outside.txt", `..\..\outside.txt`, "/tmp/outside.txt", `C:\outside.txt`, "a/../../outside.txt", ".."}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			cwd := filepath.Join(parent, "work")
			if err := os.Mkdir(cwd, 0o700); err != nil {
				t.Fatal(err)
			}
			receive, _, downloads := newReceive(map[string]string{"F1": "payload"})

			notice := receive.Handle(t.Context(), cwd, document("5", name, "F1", nil))

			temp := filepath.Join(cwd, ".brain", "temp")
			inside, _ := os.ReadDir(temp)
			outside, _ := os.ReadDir(parent)
			rows := downloads.Rows()
			if !strings.HasPrefix(notice, "[使用者上傳了檔案：") || len(inside) != 1 || len(outside) != 1 || len(rows) != 1 || filepath.Dir(rows[0].AbsolutePath) != temp {
				t.Fatalf("notice %q, inside %v, outside %v, rows %+v", notice, inside, outside, rows)
			}
		})
	}
}
