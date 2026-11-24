package telegram_test

import (
	"testing"

	"telebrain/domain/chat"
)

const documentChat = `"chat":{"id":1001,"type":"private"}`

// Feature: Telegram 文件訊息
//
//	Scenario: 允許的使用者傳文件，caption 當文字、檔名與 file_id 帶進訊息（go-attachments: Document attachment parity）
//	  Given 只允許 chat 1001 的使用者 7
//	  When 使用者 7 傳帶 caption 的文件，另一則沒有 file_name 的文件
//	  Then 兩則都被送出；文字是 caption；附件檔名是 file_name，沒有 file_name 時是 file_unique_id；SourceID 是 file_id
func Test_Dispatcher_Handle_DeliversDocument(t *testing.T) {
	var delivered []chat.IncomingMessage
	dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { delivered = append(delivered, message) })

	dispatcher.Handle(decodeUpdate(t, `{"update_id":1,"message":{"message_id":10,`+documentChat+`,"from":{"id":7},"caption":"幫我看","document":{"file_id":"F1","file_unique_id":"U1","file_name":"report.pdf"}}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":2,"message":{"message_id":11,`+documentChat+`,"from":{"id":7},"document":{"file_id":"F2","file_unique_id":"U2"}}}`))

	if len(delivered) != 2 {
		t.Fatalf("delivered %d: %+v", len(delivered), delivered)
	}
	first, second := delivered[0], delivered[1]
	if first.Text != "幫我看" || first.Attachment == nil || first.Attachment.FileName != "report.pdf" || first.Attachment.FileID != "F1" {
		t.Fatalf("first = %+v attachment %+v", first, first.Attachment)
	}
	if second.Text != "" || second.Attachment == nil || second.Attachment.FileName != "U2" || second.Attachment.FileID != "F2" {
		t.Fatalf("second = %+v attachment %+v", second, second.Attachment)
	}
}

// Feature: Telegram 文件訊息
//
//	Scenario: 名單外的文件與純圖片不送出（go-attachments: Document attachment parity）
//	  Given 只允許 chat 1001 的使用者 7，chat -100 只允許話題 42
//	  When 名單外使用者、名單外 chat、不在允許話題的文件，以及沒有文字與文件的 photo 各來一則
//	  Then 都不送出
func Test_Dispatcher_Handle_DropsDocumentsOutsideAllowlistAndPhotos(t *testing.T) {
	var delivered []chat.IncomingMessage
	dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { delivered = append(delivered, message) })

	dispatcher.Handle(decodeUpdate(t, `{"update_id":1,"message":{"message_id":1,`+documentChat+`,"from":{"id":99},"document":{"file_id":"F","file_unique_id":"U","file_name":"a.pdf"}}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":2,"message":{"message_id":2,"chat":{"id":2002,"type":"private"},"from":{"id":7},"document":{"file_id":"F","file_unique_id":"U","file_name":"a.pdf"}}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":3,"message":{"message_id":3,"message_thread_id":99,"chat":{"id":-100,"type":"supergroup"},"from":{"id":7},"document":{"file_id":"F","file_unique_id":"U","file_name":"a.pdf"}}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":4,"message":{"message_id":4,`+documentChat+`,"from":{"id":7},"photo":[{"file_id":"P","file_unique_id":"PU","width":1,"height":1}]}}`))

	if len(delivered) != 0 {
		t.Fatalf("delivered = %+v", delivered)
	}
}

// Feature: Telegram 文件訊息
//
//	Scenario: caption 裡的提及與開頭的 @BotName 與文字訊息一樣處理（go-attachments: Document attachment parity）
//	  Given 機器人 @contract_bot
//	  When 文件的 caption 以 @contract_bot 開頭並帶 mention 實體
//	  Then 訊息文字剝除開頭的提及，Mentioned 為真
func Test_Dispatcher_Handle_DocumentCaptionMention(t *testing.T) {
	var delivered []chat.IncomingMessage
	dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { delivered = append(delivered, message) })

	dispatcher.Handle(decodeUpdate(t, `{"update_id":1,"message":{"message_id":1,"chat":{"id":1001,"type":"group"},"from":{"id":7},"caption":"@contract_bot 看這個","caption_entities":[{"type":"mention","offset":0,"length":13}],"document":{"file_id":"F","file_unique_id":"U","file_name":"a.pdf"}}}`))

	if len(delivered) != 1 || delivered[0].Text != "看這個" || !delivered[0].Mentioned {
		t.Fatalf("delivered = %+v", delivered)
	}
}

// Feature: Telegram 文件訊息
//
//	Scenario: 訊息的傳送時間、檔案原名與大小帶進訊息，供過大文件在 user client 找回同一則（go-remaining-parity: Fallback only fetches a document proven to be the same message）
//	  Given 使用者 7 傳 date 1700000000、file_name report.pdf、file_size 3000000000 的文件；另一則沒有 file_name 與 date
//	  When 處理兩則
//	  Then 前者 SentAt 是該時間、附件的原名與大小是 report.pdf 與 3000000000；後者沒有 SentAt，原名空、大小 0
func Test_Dispatcher_Handle_CarriesWhatIdentifiesTheDocument(t *testing.T) {
	var delivered []chat.IncomingMessage
	dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { delivered = append(delivered, message) })

	dispatcher.Handle(decodeUpdate(t, `{"update_id":1,"message":{"message_id":10,"date":1700000000,`+documentChat+`,"from":{"id":7},"document":{"file_id":"F1","file_unique_id":"U1","file_name":"report.pdf","file_size":3000000000}}}`))
	dispatcher.Handle(decodeUpdate(t, `{"update_id":2,"message":{"message_id":11,`+documentChat+`,"from":{"id":7},"document":{"file_id":"F2","file_unique_id":"U2"}}}`))

	if len(delivered) != 2 {
		t.Fatalf("delivered %d", len(delivered))
	}
	first, second := delivered[0], delivered[1]
	if first.SentAt.Unix() != 1700000000 || first.Attachment.OriginalName != "report.pdf" || first.Attachment.Size != 3000000000 {
		t.Fatalf("first = %+v attachment %+v", first, first.Attachment)
	}
	if !second.SentAt.IsZero() || second.Attachment.OriginalName != "" || second.Attachment.Size != 0 {
		t.Fatalf("second = %+v attachment %+v", second, second.Attachment)
	}
}
