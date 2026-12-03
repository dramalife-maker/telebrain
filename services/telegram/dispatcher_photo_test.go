package telegram_test

import (
	"testing"

	"telebrain/domain/chat"
)

// Feature: Telegram 照片訊息
//
//	Scenario: 沒有文字的照片也送出，附件是最大尺寸的那一張（telegram-document-upload: Document Attachment Ingestion）
//	  Given 只允許 chat 1001 的使用者 7
//	  When 使用者 7 傳一張沒有 caption 的照片（訊息 555，三種尺寸，最大的排在中間）
//	  Then 送出一則訊息：文字空白，附件是最大尺寸的 file_id 與大小、檔名 photo.jpg、標為圖片
//
// spectra-scenario: telegram-document-upload / Photo without text starts a turn
func Test_Dispatcher_Handle_DeliversLargestPhoto(t *testing.T) {
	var delivered []chat.IncomingMessage
	dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { delivered = append(delivered, message) })

	dispatcher.Handle(decodeUpdate(t, `{"update_id":1,"message":{"message_id":555,`+documentChat+`,"from":{"id":7},"photo":[`+
		`{"file_id":"S","file_unique_id":"US","width":90,"height":90,"file_size":10},`+
		`{"file_id":"L","file_unique_id":"UL","width":1280,"height":960,"file_size":300},`+
		`{"file_id":"M","file_unique_id":"UM","width":320,"height":240,"file_size":40}]}}`))

	if len(delivered) != 1 || delivered[0].MessageID != "555" || delivered[0].Text != "" || delivered[0].Attachment == nil {
		t.Fatalf("delivered = %+v", delivered)
	}
	want := chat.Attachment{FileName: "photo.jpg", FileID: "L", Size: 300, IsPhoto: true}
	if got := *delivered[0].Attachment; got != want {
		t.Fatalf("attachment = %+v, want %+v", got, want)
	}
}

// Feature: Telegram 照片訊息
//
//	Scenario: 貼圖、影片與名單外的照片不送出（telegram-document-upload: Document Attachment Ingestion）
//	  Given 只允許 chat 1001 的使用者 7
//	  When 貼圖、影片，以及名單外使用者的照片各來一則
//	  Then 都不送出
//
// spectra-scenario: telegram-document-upload / Sticker is still discarded
func Test_Dispatcher_Handle_DropsOtherMediaAndOutsiderPhotos_Table(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "sticker", body: `"from":{"id":7},"sticker":{"file_id":"S","file_unique_id":"US"}`},
		{name: "video", body: `"from":{"id":7},"video":{"file_id":"V","file_unique_id":"UV"},"caption":"看影片"`},
		{name: "photo of a stranger", body: `"from":{"id":99},"photo":[{"file_id":"P","file_unique_id":"UP","width":1,"height":1}]`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var delivered []chat.IncomingMessage
			dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { delivered = append(delivered, message) })

			dispatcher.Handle(decodeUpdate(t, `{"update_id":1,"message":{"message_id":1,`+documentChat+`,`+testCase.body+`}}`))

			if len(delivered) != 0 {
				t.Fatalf("delivered = %+v", delivered)
			}
		})
	}
}

// Feature: Telegram 照片訊息
//
//	Scenario: 同時帶 document 的 GIF 照舊當檔案收（telegram-document-upload: Document Attachment Ingestion）
//	  Given 只允許 chat 1001 的使用者 7
//	  When 使用者 7 傳一則 GIF（Telegram 同時帶 animation 與 document）
//	  Then 送出一則訊息，附件是該文件，不是圖片
func Test_Dispatcher_Handle_DeliversAnimationAsDocument(t *testing.T) {
	var delivered []chat.IncomingMessage
	dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { delivered = append(delivered, message) })

	dispatcher.Handle(decodeUpdate(t, `{"update_id":1,"message":{"message_id":1,`+documentChat+`,"from":{"id":7},`+
		`"animation":{"file_id":"G","file_unique_id":"UG"},"document":{"file_id":"G","file_unique_id":"UG","file_name":"a.mp4","file_size":9}}}`))

	if len(delivered) != 1 || delivered[0].Attachment == nil {
		t.Fatalf("delivered = %+v", delivered)
	}
	want := chat.Attachment{FileName: "a.mp4", FileID: "G", OriginalName: "a.mp4", Size: 9}
	if got := *delivered[0].Attachment; got != want {
		t.Fatalf("attachment = %+v, want %+v", got, want)
	}
}
