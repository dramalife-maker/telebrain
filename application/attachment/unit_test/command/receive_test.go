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
		ConversationID: "1001", MessageID: messageID, SenderID: "7", ThreadID: thread, Text: "幫我看",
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
//	  Then 檔案存成 <cwd>/.brain/temp/12345_report.pdf 且內容正確；doc_downloads 多一筆（chat 1001、thread 55、message 12345、檔名、絕對路徑、F1、未刪除）；回傳通知「[使用者上傳了檔案：<cwd 的絕對路徑>\.brain\temp\12345_report.pdf]」
//
// spectra-scenario: telegram-document-upload / Successful download notice
func Test_ReceiveDocument_StoresRecordsAndNotifies(t *testing.T) {
	cwd := t.TempDir()
	receive, fetcher, downloads := newReceive(map[string]string{"F1": "%PDF-1"})
	thread := "55"

	notice, _ := receive.Handle(t.Context(), cwd, document("12345", "report.pdf", "F1", &thread))

	wantPath := filepath.Join(cwd, ".brain", "temp", "12345_report.pdf")
	content, readErr := os.ReadFile(wantPath)
	rows := downloads.Rows()
	if notice != "[使用者上傳了檔案："+wantPath+"]\n" || readErr != nil || string(content) != "%PDF-1" {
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

	notice, _ := receive.Handle(t.Context(), t.TempDir(), chat.IncomingMessage{ConversationID: "1001", MessageID: "1", Text: "hi"})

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
//
// spectra-scenario: telegram-document-upload / Failed download notice
func Test_ReceiveDocument_DownloadFailure_GivesFailureNotice(t *testing.T) {
	receive, fetcher, downloads := newReceive(nil)
	fetcher.FailWith = errors.New("file is too big")

	notice, _ := receive.Handle(t.Context(), t.TempDir(), document("7", "big.zip", "F9", nil))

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

	stored, _ := receive.Handle(t.Context(), cwd, document("1", "a.txt", "F1", nil))
	refused, _ := blocked.Handle(t.Context(), notFolder, document("2", "a.txt", "F1", nil))

	_, statErr := os.Stat(filepath.Join(cwd, ".brain", "temp", "1_a.txt"))
	if stored != attachment.Notice(filepath.Join(cwd, ".brain", "temp", "1_a.txt")) || statErr != nil {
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

			notice, _ := receive.Handle(t.Context(), cwd, document("5", name, "F1", nil))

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

func newReceiveWithFallback(fetchError error, fallback *fake.Fallback) (*command.ReceiveDocument, *fake.Fetcher, *fake.Downloads) {
	receive, fetcher, downloads := newReceive(nil)
	fetcher.FailWith = fetchError
	if fallback != nil {
		receive = receive.WithFallback(fallback)
	}
	return receive, fetcher, downloads
}

// Feature: 文件附件下載
//
//	Scenario: Bot API 說檔案過大且有 user client 時，改抓同一則訊息並寫到原本的路徑（go-remaining-parity: Oversized documents fall back to the user client）
//	  Given Bot API 回報 file is too big；fallback 回傳文件內容；群組 -1001 話題 55 的訊息 12345
//	  When 處理文件訊息
//	  Then fallback 以 chat -1001、群組、訊息 12345、寄件人 7、傳送時間、原檔名與大小，加上 <cwd>/.brain/temp/12345_big.zip 被呼叫；檔案內容正確；回成功通知；doc_downloads 多一筆
func Test_ReceiveDocument_TooBig_FallsBackToTheUserClient(t *testing.T) {
	cwd := t.TempDir()
	fallback := &fake.Fallback{Content: "BIG"}
	receive, fetcher, downloads := newReceiveWithFallback(errors.New("getFile: telegram error (HTTP 400): Bad Request: file is too big"), fallback)
	thread := "55"
	message := document("12345", "big.zip", "F1", &thread)
	message.ConversationID, message.IsGroup = "-1001", true
	message.SentAt = time.Date(2026, 11, 24, 2, 0, 0, 0, time.UTC)
	message.Attachment.OriginalName, message.Attachment.Size = "big.zip", 3_000_000_000

	notice, _ := receive.Handle(t.Context(), cwd, message)

	wantPath := filepath.Join(cwd, ".brain", "temp", "12345_big.zip")
	content, readErr := os.ReadFile(wantPath)
	calls := downloads.Rows()
	if notice != attachment.Notice(wantPath) || readErr != nil || string(content) != "BIG" || len(calls) != 1 || calls[0].AbsolutePath != wantPath {
		t.Fatalf("notice %q, content %q (%v), rows %+v", notice, content, readErr, calls)
	}
	want := fake.FallbackCall{Path: wantPath, Source: attachment.Source{
		ChatID: -1001, IsGroup: true, MessageID: 12345, SenderID: 7, SentAt: message.SentAt, FileName: "big.zip", Size: 3_000_000_000,
	}}
	if len(fallback.Calls()) != 1 || fallback.Calls()[0] != want || len(fetcher.Fetched()) != 1 {
		t.Fatalf("fallback calls %+v, fetched %v", fallback.Calls(), fetcher.Fetched())
	}
}

// Feature: 文件附件下載
//
//	Scenario: 私聊的過大文件以 isGroup=false 交給 fallback（go-remaining-parity: Oversized documents fall back to the user client）
//	  Given Bot API 回報 file is too big；私聊 1001 的訊息 7
//	  When 處理文件訊息
//	  Then fallback 以 chat 1001、非群組、訊息 7 被呼叫
func Test_ReceiveDocument_TooBig_PrivateChatIsNotAGroup(t *testing.T) {
	fallback := &fake.Fallback{Content: "x"}
	receive, _, _ := newReceiveWithFallback(errors.New("file is too big"), fallback)

	receive.Handle(t.Context(), t.TempDir(), document("7", "a.bin", "F1", nil))

	calls := fallback.Calls()
	if len(calls) != 1 || calls[0].Source.ChatID != 1001 || calls[0].Source.IsGroup || calls[0].Source.MessageID != 7 {
		t.Fatalf("calls %+v", calls)
	}
}

// Feature: 文件附件下載
//
//	Scenario: 沒有 user client、fallback 失敗、或不是檔案過大時，維持原本的失敗通知（go-remaining-parity: Oversized documents fall back to the user client）
//	  Given 下載失敗的原因與 fallback 各種組合
//	  When 處理文件訊息
//	  Then 過大但無 fallback、過大但 fallback 失敗、非過大的錯誤都回失敗通知且沒有紀錄；非過大的錯誤不呼叫 fallback
func Test_ReceiveDocument_FallbackNotUsedOrFailed_KeepsTheFailureNotice(t *testing.T) {
	tests := []struct {
		name         string
		fetchError   error
		fallback     *fake.Fallback
		wantFallback int
	}{
		{name: "too big without a user client", fetchError: errors.New("file is too big")},
		{name: "too big and the fetch fails", fetchError: errors.New("file is too big"), fallback: &fake.Fallback{FailWith: errors.New("peer unknown")}, wantFallback: 1},
		{name: "another error", fetchError: errors.New("HTTP 502"), fallback: &fake.Fallback{Content: "x"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			receive, _, downloads := newReceiveWithFallback(testCase.fetchError, testCase.fallback)

			notice, _ := receive.Handle(t.Context(), t.TempDir(), document("7", "a.bin", "F1", nil))

			calls := 0
			if testCase.fallback != nil {
				calls = len(testCase.fallback.Calls())
			}
			if notice != attachment.FailureNotice || len(downloads.Rows()) != 0 || calls != testCase.wantFallback {
				t.Fatalf("notice %q, rows %v, fallback calls %d", notice, downloads.Rows(), calls)
			}
		})
	}
}
