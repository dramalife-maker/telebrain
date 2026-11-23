package telegram_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"telebrain/domain/attachment"
	"telebrain/domain/chat"
	"telebrain/services/telegram"
)

const fileToken = "123456:SECRET-token"

// fileAPI is a Bot API stub with getFile, the /file/ download route and sendDocument.
type fileAPI struct {
	server *httptest.Server

	mutex     sync.Mutex
	getFile   string
	download  int
	downloads []string
	forms     []map[string]string
	uploads   map[string]string
}

func newFileAPI(t *testing.T, getFile string, download int) *fileAPI {
	t.Helper()
	api := &fileAPI{getFile: getFile, download: download, uploads: map[string]string{}}
	api.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		api.mutex.Lock()
		defer api.mutex.Unlock()
		switch {
		case strings.HasPrefix(request.URL.Path, "/file/bot"+fileToken+"/"):
			api.downloads = append(api.downloads, strings.TrimPrefix(request.URL.Path, "/file/bot"+fileToken+"/"))
			writer.WriteHeader(api.download)
			_, _ = io.WriteString(writer, "file content")
		case strings.HasSuffix(request.URL.Path, "/getFile"):
			_, _ = io.WriteString(writer, api.getFile)
		case strings.HasSuffix(request.URL.Path, "/sendDocument"):
			if err := request.ParseMultipartForm(1 << 20); err != nil {
				http.Error(writer, err.Error(), http.StatusBadRequest)
				return
			}
			form := map[string]string{}
			for key, values := range request.MultipartForm.Value {
				form[key] = values[0]
			}
			for key, headers := range request.MultipartForm.File {
				opened, _ := headers[0].Open()
				content, _ := io.ReadAll(opened)
				_ = opened.Close()
				form[key] = headers[0].Filename + "=" + string(content)
			}
			api.forms = append(api.forms, form)
			_, _ = io.WriteString(writer, `{"ok":true,"result":{"message_id":88}}`)
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(api.server.Close)
	return api
}

// Feature: Telegram 檔案下載
//
//	Scenario: 以 getFile 取得路徑再下載到指定位置（go-attachments: Document attachment parity）
//	  Given getFile 回 documents/file-1 的 Bot API，下載路徑回 200 與檔案內容
//	  When 下載 file-1 到暫存目錄的 a.pdf
//	  Then a.pdf 內容是檔案內容，且下載請求打在 /file/bot<token>/documents/file-1
func Test_Client_DownloadFile_WritesFile(t *testing.T) {
	api := newFileAPI(t, `{"ok":true,"result":{"file_id":"file-1","file_path":"documents/file-1"}}`, http.StatusOK)
	client := telegram.NewClient(api.server.URL, fileToken)
	destination := filepath.Join(t.TempDir(), "a.pdf")

	err := client.DownloadFile(t.Context(), "file-1", destination)

	content, readErr := os.ReadFile(destination)
	if err != nil || readErr != nil || string(content) != "file content" || len(api.downloads) != 1 || api.downloads[0] != "documents/file-1" {
		t.Fatalf("err %v, read %v, content %q, downloads %v", err, readErr, content, api.downloads)
	}
}

// Feature: Telegram 檔案下載
//
//	Scenario: getFile 失敗或下載失敗時回錯誤、不留下檔案，錯誤不含 token（go-attachments: Document attachment parity）
//	  Given getFile 被拒絕（檔案過大）的 Bot API，或下載路徑回 404 的 Bot API
//	  When 下載到暫存目錄的 a.pdf
//	  Then 回傳錯誤、a.pdf 不存在、錯誤文字不含 token
func Test_Client_DownloadFile_FailureLeavesNoFile_Table(t *testing.T) {
	tests := []struct {
		name     string
		getFile  string
		download int
	}{
		{name: "getFile refused", getFile: `{"ok":false,"description":"Bad Request: file is too big"}`, download: http.StatusOK},
		{name: "download not found", getFile: `{"ok":true,"result":{"file_id":"f","file_path":"documents/f"}}`, download: http.StatusNotFound},
		{name: "no file path", getFile: `{"ok":true,"result":{"file_id":"f"}}`, download: http.StatusOK},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			api := newFileAPI(t, testCase.getFile, testCase.download)
			client := telegram.NewClient(api.server.URL, fileToken)
			destination := filepath.Join(t.TempDir(), "a.pdf")

			err := client.DownloadFile(t.Context(), "f", destination)

			_, statErr := os.Stat(destination)
			if err == nil || !os.IsNotExist(statErr) || strings.Contains(err.Error(), "SECRET") {
				t.Fatalf("err %v, stat %v", err, statErr)
			}
		})
	}
}

// Feature: Telegram 送檔
//
//	Scenario: 以 multipart 上傳本機檔案並帶 caption 與話題（go-attachments: Document attachment parity）
//	  Given 接受 sendDocument 的 Bot API 與本機檔案 out.pdf
//	  When 對 chat 1001 話題 55 送檔並帶 caption，再對 General（thread 1）不帶 caption 送檔
//	  Then 第一次表單有 chat_id、message_thread_id、caption 與檔案 out.pdf 內容；第二次沒有 message_thread_id 與 caption；回傳 message id 88
func Test_Messenger_SendFile_UploadsDocument(t *testing.T) {
	api := newFileAPI(t, "", http.StatusOK)
	messenger := telegram.NewMessenger(telegram.NewClient(api.server.URL, fileToken))
	path := filepath.Join(t.TempDir(), "out.pdf")
	if err := os.WriteFile(path, []byte("pdf bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	thread, general := "55", "1"

	first, firstErr := messenger.SendFile(t.Context(), chat.SendFileRequest{ChatID: "1001", ThreadID: &thread, Path: path, Caption: "圖表"})
	_, secondErr := messenger.SendFile(t.Context(), chat.SendFileRequest{ChatID: "1001", ThreadID: &general, Path: path})

	if firstErr != nil || secondErr != nil || first != "88" || len(api.forms) != 2 {
		t.Fatalf("first %q %v, second %v, forms %v", first, firstErr, secondErr, api.forms)
	}
	one, two := api.forms[0], api.forms[1]
	if one["chat_id"] != "1001" || one["message_thread_id"] != "55" || one["caption"] != "圖表" || one["document"] != "out.pdf=pdf bytes" {
		t.Fatalf("first form %v", one)
	}
	if _, has := two["message_thread_id"]; has {
		t.Fatalf("second form %v", two)
	}
	if _, has := two["caption"]; has {
		t.Fatalf("second form %v", two)
	}
}

// Feature: Telegram 送檔
//
//	Scenario: 檔案不存在時回錯誤且不呼叫 Bot API（go-attachments: Document attachment parity）
//	  Given 不存在的本機路徑
//	  When 送檔
//	  Then 回傳錯誤，Bot API 沒有收到 sendDocument
func Test_Messenger_SendFile_MissingFile(t *testing.T) {
	api := newFileAPI(t, "", http.StatusOK)
	messenger := telegram.NewMessenger(telegram.NewClient(api.server.URL, fileToken))

	_, err := messenger.SendFile(context.Background(), chat.SendFileRequest{ChatID: "1001", Path: filepath.Join(t.TempDir(), "missing.pdf")})

	if err == nil || len(api.forms) != 0 {
		t.Fatalf("err %v, forms %v", err, api.forms)
	}
}

// Feature: Telegram 檔案下載
//
//	Scenario: Bot API 說檔案過大時，下載的錯誤被認得是過大，其他失敗不是（go-remaining-parity: Oversized documents fall back to the user client）
//	  Given getFile 回 file is too big 的 Bot API，另一個 getFile 回其他錯誤
//	  When 各下載一次
//	  Then 前者的錯誤 attachment.IsTooBig 為真且沒有留下檔案；後者為假
func Test_Client_DownloadFile_RecognizesATooBigFile(t *testing.T) {
	tests := []struct {
		name    string
		getFile string
		want    bool
	}{
		{name: "too big", getFile: `{"ok":false,"error_code":400,"description":"Bad Request: file is too big"}`, want: true},
		{name: "another error", getFile: `{"ok":false,"error_code":400,"description":"Bad Request: wrong file_id"}`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			api := newFileAPI(t, testCase.getFile, http.StatusOK)
			destination := filepath.Join(t.TempDir(), "big.zip")

			err := telegram.NewClient(api.server.URL, fileToken).DownloadFile(context.Background(), "F1", destination)

			_, statErr := os.Stat(destination)
			if err == nil || attachment.IsTooBig(err) != testCase.want || !os.IsNotExist(statErr) {
				t.Fatalf("err %v, too big %v, want %v, stat %v", err, attachment.IsTooBig(err), testCase.want, statErr)
			}
		})
	}
}
