package homemessage_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"telebrain/domain/homemessage"
)

// Feature: 主場訊息
//
//	Scenario: 抄給工作室的文字不超過上限：4096 字的訊息加附件時，訊息截短並以 … 結尾、附件行完整留著；附件名稱截到 100 字
//	  Given 4096 字的訊息帶兩個附件，其中一個名稱 300 字
//	  When 整理後取抄寫的文字
//	  Then 文字剛好 4096 字，最後兩行是附件，訊息部分以 … 結尾；長名稱截到 100 字；沒有附件的 4096 字訊息原樣
//
// spectra-scenario: home-message-ids / Long message with attachments still fits a copy
func Test_Message_TextFitsACopy(t *testing.T) {
	long := strings.Repeat("字", homemessage.MaxBodyChars)
	message, ok := homemessage.Message{ChatID: "-100", PlatformMessageID: "1", Body: long, Attachments: []homemessage.Attachment{
		{Name: "a.png", Photo: true}, {Name: strings.Repeat("名", 300)},
	}}.Clean()
	if !ok {
		t.Fatal("the message was refused")
	}

	text := message.Text()

	lines := strings.Split(text, "\n")
	if utf8.RuneCountInString(text) != homemessage.MaxTextChars || len(lines) != 3 || !strings.HasSuffix(lines[0], "…") ||
		lines[1] != "（附件：圖片 a.png，工作室看不到）" || !strings.HasPrefix(lines[2], "（附件：檔案 ") {
		t.Fatalf("text has %d characters, lines %d, tail %q", utf8.RuneCountInString(text), len(lines), lines[1:])
	}
	if name := message.Attachments[1].Name; utf8.RuneCountInString(name) != homemessage.MaxAttachmentNameChars {
		t.Errorf("name has %d characters", utf8.RuneCountInString(name))
	}
	if plain := (homemessage.Message{Body: long}).Text(); plain != long {
		t.Errorf("a message without attachments changed")
	}
}
