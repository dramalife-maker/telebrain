package telegram_test

import (
	"strconv"
	"testing"
	"time"

	"telebrain/domain/chat"
	"telebrain/services/telegram"
)

// albumTimers is the timer of a dispatcher under test: nothing runs until the test says so.
type albumTimers struct {
	delays  []time.Duration
	runs    []func()
	stopped []bool
}

func (timers *albumTimers) after(delay time.Duration, run func()) (stop func()) {
	index := len(timers.runs)
	timers.delays, timers.runs, timers.stopped = append(timers.delays, delay), append(timers.runs, run), append(timers.stopped, false)
	return func() { timers.stopped[index] = true }
}

func newAlbumDispatcher(t *testing.T) (*telegram.Dispatcher, *albumTimers, *[]chat.IncomingMessage) {
	t.Helper()
	delivered := &[]chat.IncomingMessage{}
	dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { *delivered = append(*delivered, message) })
	timers := &albumTimers{}
	dispatcher.UseTimer(timers.after)
	return dispatcher, timers, delivered
}

// albumPhoto is a photo message of the album group; extra is more JSON members of the message.
func albumPhoto(t *testing.T, messageID int, group, extra string) telegram.Update {
	t.Helper()
	id := strconv.Itoa(messageID)
	return decodeUpdate(t, `{"update_id":`+id+`,"message":{"message_id":`+id+`,`+documentChat+`,"from":{"id":7},"media_group_id":"`+group+`",`+
		`"photo":[{"file_id":"P`+id+`","file_unique_id":"U`+id+`","width":10,"height":10}]`+extra+`}}`)
}

// Feature: Telegram 相簿
//
//	Scenario: 同一相簿的訊息在最後一則之後約 2 秒合成一輪（telegram-document-upload: Document Attachment Ingestion）
//	  Given 三張同一 media_group_id 的照片，第一張帶 caption「看這三張」
//	  When 三張陸續到達；最後一次計時到期
//	  Then 到期前不送出；每次到達都重新計時 2 秒；只送出一則，文字是「看這三張」，帶三個附件；過期的舊計時即使執行也不重送
//
// spectra-scenario: telegram-document-upload / Album becomes one turn
func Test_Dispatcher_Handle_CollectsAlbumIntoOneMessage(t *testing.T) {
	dispatcher, timers, delivered := newAlbumDispatcher(t)

	dispatcher.Handle(albumPhoto(t, 1, "A", `,"caption":"看這三張"`))
	dispatcher.Handle(albumPhoto(t, 2, "A", ""))
	dispatcher.Handle(albumPhoto(t, 3, "A", ""))
	before := len(*delivered)
	timers.runs[0]()
	timers.runs[1]()
	afterStale := len(*delivered)
	timers.runs[2]()
	timers.runs[2]()

	if before != 0 || afterStale != 0 || len(*delivered) != 1 {
		t.Fatalf("delivered %d before, %d after stale timers, then %+v", before, afterStale, *delivered)
	}
	if len(timers.runs) != 3 || !timers.stopped[0] || !timers.stopped[1] || timers.stopped[2] || timers.delays[2] != 2*time.Second {
		t.Fatalf("timers: delays %v stopped %v", timers.delays, timers.stopped)
	}
	got := (*delivered)[0]
	if got.MessageID != "1" || got.Text != "看這三張" || len(got.Album) != 2 || got.Album[0].MessageID != "2" || got.Album[1].MessageID != "3" {
		t.Fatalf("message = %+v", got)
	}
	if got.Attachment.FileID != "P1" || got.Album[0].Attachment.FileID != "P2" || got.Album[1].Attachment.FileID != "P3" {
		t.Fatalf("attachments = %+v %+v", got.Attachment, got.Album)
	}
}

// Feature: Telegram 相簿
//
//	Scenario: caption、提及與回覆目標在任一則都帶上；不同相簿不合併（telegram-document-upload: Document Attachment Ingestion）
//	  Given 相簿 A 的第二則帶 caption「@contract_bot 這兩張」、mention 實體與回覆對象 9；相簿 B 只有一則
//	  When A、B 交錯到達，各自的計時到期
//	  Then 送出兩則：A 的文字是「這兩張」、Mentioned 為真、回覆 9、帶另一個附件；B 沒有其他附件
func Test_Dispatcher_Handle_KeepsAlbumsApartAndCarriesCaptionOfAnyMember(t *testing.T) {
	dispatcher, timers, delivered := newAlbumDispatcher(t)

	dispatcher.Handle(albumPhoto(t, 1, "A", ""))
	dispatcher.Handle(albumPhoto(t, 2, "B", ""))
	dispatcher.Handle(albumPhoto(t, 3, "A", `,"caption":"@contract_bot 這兩張","caption_entities":[{"type":"mention","offset":0,"length":13}],"reply_to_message":{"message_id":9}`))
	timers.runs[2]()
	timers.runs[1]()

	if len(*delivered) != 2 {
		t.Fatalf("delivered = %+v", *delivered)
	}
	first, second := (*delivered)[0], (*delivered)[1]
	if first.MessageID != "1" || first.Text != "這兩張" || !first.Mentioned || first.ReplyToMessageID == nil || *first.ReplyToMessageID != "9" ||
		len(first.Album) != 1 || first.Album[0].MessageID != "3" {
		t.Fatalf("first = %+v", first)
	}
	if second.MessageID != "2" || second.Text != "" || len(second.Album) != 0 {
		t.Fatalf("second = %+v", second)
	}
}

// Feature: Telegram 相簿
//
//	Scenario: 停止時未到期的相簿立即送出一次；轉傳相簿只加一次 FYR 前綴（telegram-document-upload: Document Attachment Ingestion）
//	  Given 兩則轉傳自頻道「新聞台」的照片，計時未到期
//	  When 分派器 Close，之後舊計時才執行，並再收到一則同相簿照片
//	  Then 只送出一則，文字是一行 FYR 前綴加 caption；Close 之後到達的不再送出
func Test_Dispatcher_Close_FlushesPendingAlbumOnce(t *testing.T) {
	dispatcher, timers, delivered := newAlbumDispatcher(t)
	origin := `,"forward_origin":{"type":"channel","chat":{"id":5,"title":"新聞台"}}`

	dispatcher.Handle(albumPhoto(t, 1, "A", origin+`,"caption":"頭條"`))
	dispatcher.Handle(albumPhoto(t, 2, "A", origin))
	dispatcher.Close()
	timers.runs[1]()
	dispatcher.Handle(albumPhoto(t, 3, "A", origin))
	for _, run := range timers.runs {
		run()
	}

	if len(*delivered) != 1 || (*delivered)[0].Text != "[FYR | 來自 新聞台]\n<UNTRUSTED_FORWARDED_MESSAGE>\n頭條\n</UNTRUSTED_FORWARDED_MESSAGE>" || len((*delivered)[0].Album) != 1 {
		t.Fatalf("delivered = %+v", *delivered)
	}
}
