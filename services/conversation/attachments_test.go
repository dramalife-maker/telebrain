package conversation

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"telebrain/application/attachment/unit_test/fake"
	"telebrain/domain/attachment"
	"telebrain/domain/chat"
	"telebrain/services/telegram"
)

// oversized is the OversizedFallback of the test: it hands out one fake fallback and remembers the bot id it was given.
type oversized struct {
	fallback *fake.Fallback
	botID    int64
}

func (provider *oversized) For(botUserID func() int64) attachment.Fallback {
	provider.botID = botUserID()
	return provider.fallback
}

// Feature: 文件附件下載
//
//	Scenario: 服務把 Bot API 回報過大的文件交給 user client fallback，並帶上 bot 帳號 id；沒有 fallback 時維持失敗通知（go-remaining-parity: Oversized documents fall back to the user client）
//	  Given 回報 file is too big 的假 Bot API（getMe 回 id 900001），有或沒有 fallback 的服務
//	  When 取得附件接收器並處理一則群組文件訊息
//	  Then 有 fallback 時檔案寫入 .brain/temp、回成功通知、fallback 拿到 bot id 900001；沒有 fallback 時回失敗通知
func Test_Service_AttachmentReceiver_UsesTheOversizedFallback(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = io.Copy(io.Discard, request.Body)
		if filepath.Base(request.URL.Path) == "getMe" {
			_, _ = io.WriteString(writer, `{"ok":true,"result":{"id":900001,"is_bot":true,"first_name":"B","username":"bot"}}`)
			return
		}
		_, _ = io.WriteString(writer, `{"ok":false,"error_code":400,"description":"Bad Request: file is too big"}`)
	}))
	t.Cleanup(api.Close)
	client := telegram.NewClient(api.URL, "123:TOKEN")
	if _, err := client.GetMe(context.Background()); err != nil {
		t.Fatal(err)
	}
	message := chat.IncomingMessage{ConversationID: "-1001", MessageID: "5", SenderID: "7", IsGroup: true, Attachment: &chat.Attachment{FileName: "big.zip", FileID: "F1"}}
	tests := []struct {
		name       string
		oversized  OversizedFallback
		wantNotice string
	}{
		{name: "with a fallback", oversized: &oversized{fallback: &fake.Fallback{Content: "BIG"}}},
		{name: "without a fallback", wantNotice: attachment.FailureNotice},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			service := &Service{downloads: Downloads{Records: fake.NewDownloads(), Oversized: testCase.oversized}}
			cwd := t.TempDir()

			notice, _ := service.attachmentReceiver(client).Handle(t.Context(), cwd, message)

			_, statErr := os.Stat(filepath.Join(cwd, ".brain", "temp", "5_big.zip"))
			stored := statErr == nil
			want := testCase.wantNotice
			if testCase.oversized != nil {
				want = attachment.Notice(filepath.Join(cwd, ".brain", "temp", "5_big.zip"))
			}
			if notice != want || stored != (testCase.oversized != nil) {
				t.Fatalf("notice %q, stored %v", notice, stored)
			}
			if provided, ok := testCase.oversized.(*oversized); ok && provided.botID != 900001 {
				t.Fatalf("the fallback got bot id %d", provided.botID)
			}
		})
	}
}
