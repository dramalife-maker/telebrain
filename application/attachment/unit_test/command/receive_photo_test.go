package command_test

import (
	"os"
	"path/filepath"
	"testing"

	"telebrain/domain/chat"
)

func photo(messageID, fileID string) chat.IncomingMessage {
	return chat.IncomingMessage{
		ConversationID: "1001", MessageID: messageID, SenderID: "7",
		Attachment: &chat.Attachment{FileName: "photo.jpg", FileID: fileID, IsPhoto: true},
	}
}

// Feature: 照片附件下載
//
//	Scenario: 照片以「訊息id_photo.jpg」存進 .brain/temp、寫下載紀錄、回圖片提示行與絕對路徑（telegram-document-upload: Attachment Notice in Agent Prompt）
//	  Given 工作目錄與訊息 555 的照片（file_id P1）
//	  When 處理這則訊息
//	  Then 檔案存成 <cwd>/.brain/temp/555_photo.jpg；doc_downloads 多一筆；通知是「[使用者上傳了圖片：.brain\temp\555_photo.jpg（可以直接讀取這個檔案查看圖片）]」；回傳的圖片路徑是該檔的絕對路徑
//
// spectra-scenario: telegram-document-upload / Photo notice
func Test_ReceiveDocument_Photo_StoresAndNotifiesAsImage(t *testing.T) {
	cwd := t.TempDir()
	receive, _, downloads := newReceive(map[string]string{"P1": "jpeg"})

	notice, image := receive.Handle(t.Context(), cwd, photo("555", "P1"))

	wantPath := filepath.Join(cwd, ".brain", "temp", "555_photo.jpg")
	content, readErr := os.ReadFile(wantPath)
	if notice != "[使用者上傳了圖片：.brain\\temp\\555_photo.jpg（可以直接讀取這個檔案查看圖片）]\n" || image != wantPath || readErr != nil || string(content) != "jpeg" {
		t.Fatalf("notice %q, image %q, content %q (%v)", notice, image, content, readErr)
	}
	rows := downloads.Rows()
	if len(rows) != 1 || rows[0].FileName != "555_photo.jpg" || rows[0].AbsolutePath != wantPath || rows[0].TelegramFileID != "P1" {
		t.Fatalf("rows %+v", rows)
	}
}

// Feature: 照片附件下載
//
//	Scenario: 照片下載失敗時回圖片失敗通知，沒有圖片路徑（telegram-document-upload: Attachment Notice in Agent Prompt）
//	  Given 下載會失敗的照片
//	  When 處理這則訊息
//	  Then 通知是「[圖片下載失敗，agent 看不到這張圖]」，圖片路徑空白，沒有紀錄；文件的下載成功也不回圖片路徑
func Test_ReceiveDocument_Photo_FailureNoticeAndNoImage(t *testing.T) {
	receive, _, downloads := newReceive(map[string]string{"F1": "%PDF-1"})

	failed, failedImage := receive.Handle(t.Context(), t.TempDir(), photo("556", "missing"))
	_, documentImage := receive.Handle(t.Context(), t.TempDir(), document("12345", "report.pdf", "F1", nil))

	if failed != "[圖片下載失敗，agent 看不到這張圖]\n" || failedImage != "" || documentImage != "" || len(downloads.Rows()) != 1 {
		t.Fatalf("notice %q, images %q %q, rows %+v", failed, failedImage, documentImage, downloads.Rows())
	}
}
