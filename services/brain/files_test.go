package brain_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"telebrain/domain/chat"
	"telebrain/services/brain"
)

// recordingFiles is a chat.FileSender that records the files and refuses the paths in fail.
type recordingFiles struct {
	mutex sync.Mutex
	sent  []chat.SendFileRequest
	fail  map[string]bool
}

func (files *recordingFiles) SendFile(_ context.Context, request chat.SendFileRequest) (string, error) {
	files.mutex.Lock()
	defer files.mutex.Unlock()
	if files.fail[request.Path] {
		return "", errors.New("telegram error (HTTP 400): wrong file")
	}
	files.sent = append(files.sent, request)
	return "9", nil
}

func (files *recordingFiles) requests() []chat.SendFileRequest {
	files.mutex.Lock()
	defer files.mutex.Unlock()
	return append([]chat.SendFileRequest(nil), files.sent...)
}

// queueFiles makes every turn of the fake agent queue text and then the files, as send_message and send_file do.
func (fixture *fixture) queueFiles(text string, files ...[2]string) {
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if !strings.HasPrefix(prompt, "[chat_id=") {
			return nil
		}
		if text != "" {
			fixture.relay.Put("1001", nil, text, "plain")
		}
		for _, file := range files {
			fixture.relay.AppendFile("1001", nil, file[0], file[1])
		}
		return nil
	}
}

// Feature: 對話回覆帶檔案
//
//	Scenario: 回覆的文字先改寫佔位訊息，再把檔案依序送到同一個聊天，說明文字帶上（go-schedule-chat-guard: Chat replies deliver files）
//	  Given agent 排入文字「圖在這」與兩個檔案（第一個有說明「圖表」）
//	  When 使用者送出訊息
//	  Then 佔位訊息被改寫成「圖在這」；檔案依序送到 chat 1001，第一個帶說明「圖表」、第二個沒有說明；沒有多餘的文字訊息
func Test_Brain_Handle_Reply_SendsEachFileAfterTheText(t *testing.T) {
	files := &recordingFiles{}
	fixture := newFixture(t, func(options *brain.Options) { options.Files = files })
	fixture.queueFiles("圖在這", [2]string{`E:\work\chart.png`, "圖表"}, [2]string{`E:\work\data.csv`, ""})

	err := fixture.brain.Handle(t.Context(), message("給我圖"))

	sent := files.requests()
	operations := fixture.messenger.operations()
	if err != nil || len(operations) != 2 || operations[1].kind != "edit" || operations[1].text != "圖在這" {
		t.Fatalf("err %v, operations %+v", err, operations)
	}
	if len(sent) != 2 || sent[0].ChatID != "1001" || sent[0].ThreadID != nil || sent[0].Path != `E:\work\chart.png` || sent[0].Caption != "圖表" ||
		sent[1].Path != `E:\work\data.csv` || sent[1].Caption != "" {
		t.Fatalf("files %+v", sent)
	}
}

// Feature: 對話回覆帶檔案
//
//	Scenario: 只有檔案時佔位訊息改寫成「已傳送檔案」，檔案送到訊息所在的話題（go-schedule-chat-guard: Chat replies deliver files）
//	  Given 話題 55 的訊息，agent 只排入一個檔案
//	  When 使用者送出訊息
//	  Then 佔位訊息被改寫成「已傳送檔案」；檔案送到 chat 1001 話題 55
func Test_Brain_Handle_Reply_FilesOnly_InTheTopic(t *testing.T) {
	files := &recordingFiles{}
	fixture := newFixture(t, func(options *brain.Options) { options.Files = files })
	thread := "55"
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if strings.HasPrefix(prompt, "[chat_id=") {
			fixture.relay.AppendFile("1001", &thread, `E:\work\out.pdf`, "")
		}
		return nil
	}
	incoming := message("產報告")
	incoming.ThreadID = &thread

	err := fixture.brain.Handle(t.Context(), incoming)

	sent := files.requests()
	operations := fixture.messenger.operations()
	if err != nil || len(operations) != 2 || operations[1].text != "已傳送檔案" {
		t.Fatalf("err %v, operations %+v", err, operations)
	}
	if len(sent) != 1 || sent[0].ThreadID == nil || *sent[0].ThreadID != "55" || sent[0].Path != `E:\work\out.pdf` {
		t.Fatalf("files %+v", sent)
	}
}

// Feature: 對話回覆帶檔案
//
//	Scenario: 檔案送不出去時在聊天通知（只露檔名），其餘檔案照送（go-schedule-chat-guard: Chat replies deliver files）
//	  Given 兩個檔案，第一個（Windows 路徑）會被平台拒絕
//	  When 使用者送出訊息
//	  Then 聊天收到純文字「⚠️ 檔案送出失敗：report.pdf」，不含目錄；第二個檔案仍送出
func Test_Brain_Handle_Reply_FileFailureIsReportedByName(t *testing.T) {
	failing := `C:\secret\dir\report.pdf`
	files := &recordingFiles{fail: map[string]bool{failing: true}}
	fixture := newFixture(t, func(options *brain.Options) { options.Files = files })
	fixture.queueFiles("", [2]string{failing, ""}, [2]string{"/srv/ok.txt", ""})

	err := fixture.brain.Handle(t.Context(), message("給我"))

	sent := files.requests()
	operations := fixture.messenger.operations()
	if err != nil || len(operations) != 3 || operations[2].kind != "send" || operations[2].text != "⚠️ 檔案送出失敗：report.pdf" {
		t.Fatalf("err %v, operations %+v", err, operations)
	}
	if len(sent) != 1 || sent[0].Path != "/srv/ok.txt" {
		t.Fatalf("files %+v", sent)
	}
}

// Feature: 對話回覆帶檔案
//
//	Scenario: 沒有送檔能力時當作送檔失敗，agent 回合出錯時不送檔（go-schedule-chat-guard: Chat replies deliver files）
//	  Given 沒有設定檔案傳送的大腦；另一個大腦的 agent 回合出錯但留有檔案
//	  When 各送出一則訊息
//	  Then 前者聊天收到「⚠️ 檔案送出失敗：a.pdf」；後者沒有送出任何檔案
func Test_Brain_Handle_Reply_WithoutAFileSender_OrAfterAnError(t *testing.T) {
	withoutSender := newFixture(t, nil)
	withoutSender.queueFiles("", [2]string{"/srv/a.pdf", ""})
	files := &recordingFiles{}
	failed := newFixture(t, func(options *brain.Options) { options.Files = files })
	failed.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if !strings.HasPrefix(prompt, "[chat_id=") {
			return nil
		}
		failed.relay.AppendFile("1001", nil, "/srv/b.pdf", "")
		return errors.New("agent crashed")
	}

	firstErr := withoutSender.brain.Handle(t.Context(), message("給我"))
	secondErr := failed.brain.Handle(t.Context(), message("給我"))

	operations := withoutSender.messenger.operations()
	if firstErr != nil || secondErr != nil || len(operations) != 3 || operations[2].text != "⚠️ 檔案送出失敗：a.pdf" {
		t.Fatalf("errors %v %v, operations %+v", firstErr, secondErr, operations)
	}
	if len(files.requests()) != 0 {
		t.Fatalf("files after an error: %+v", files.requests())
	}
}
