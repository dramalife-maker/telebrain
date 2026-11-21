package brain_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/attachment"
	"telebrain/domain/chat"
	"telebrain/domain/session"
	"telebrain/services/brain"
)

// recordingReceiver is a brain.AttachmentReceiver that returns notice and remembers the working directories.
type recordingReceiver struct {
	mutex   sync.Mutex
	notice  string
	cwds    []string
	message []chat.IncomingMessage
}

func (receiver *recordingReceiver) Handle(_ context.Context, cwd string, message chat.IncomingMessage) string {
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	receiver.cwds = append(receiver.cwds, cwd)
	receiver.message = append(receiver.message, message)
	if message.Attachment == nil {
		return ""
	}
	return receiver.notice
}

func documentMessage(text string) chat.IncomingMessage {
	incoming := message(text)
	incoming.Attachment = &chat.Attachment{FileName: "report.pdf", FileID: "F1"}
	return incoming
}

// Feature: 文件附件通知
//
//	Scenario: 附件通知接在對話標頭之後、使用者文字之前，下載在 session 的工作目錄進行（go-attachments: Document attachment parity）
//	  Given 主對話的新 session；附件處理回傳「[使用者上傳了檔案：.brain\temp\5_report.pdf]」
//	  When 使用者傳 caption「幫我看」的文件，再傳一則純文字
//	  Then 第一則 prompt 是「[chat_id=1001 thread=]\n[使用者上傳了檔案：.brain\temp\5_report.pdf]\n幫我看」；附件處理收到大腦工作目錄；第二則 prompt 沒有通知
func Test_Brain_Handle_Document_PutsNoticeBeforeText(t *testing.T) {
	receiver := &recordingReceiver{notice: attachment.Notice("5_report.pdf")}
	workdir := t.TempDir()
	fixture := newFixture(t, func(options *brain.Options) {
		options.Attachments = receiver
		options.Workdir = workdir
	})
	fixture.queueReply("看過了", "plain")

	first := fixture.brain.Handle(t.Context(), documentMessage("幫我看"))
	second := fixture.brain.Handle(t.Context(), message("謝謝"))

	prompts := fixture.backend.snapshotPrompts()
	wantFirst := "[chat_id=1001 thread=]\n[使用者上傳了檔案：.brain\\temp\\5_report.pdf]\n幫我看"
	if first != nil || second != nil || len(prompts) != 3 || prompts[1] != wantFirst || prompts[2] != "[chat_id=1001 thread=]\n謝謝" {
		t.Fatalf("errors %v %v, prompts %q", first, second, prompts)
	}
	if len(receiver.cwds) != 1 || receiver.cwds[0] != workdir {
		t.Fatalf("working directories %q, want %q", receiver.cwds, workdir)
	}
}

// Feature: 文件附件通知
//
//	Scenario: 下載失敗時前置失敗通知（go-attachments: Document attachment parity）
//	  Given 附件處理回傳失敗通知
//	  When 使用者傳文件
//	  Then prompt 是「[chat_id=1001 thread=]\n[附件下載失敗，agent 看不到這份檔案]\n幫我看」
func Test_Brain_Handle_Document_FailureNotice(t *testing.T) {
	receiver := &recordingReceiver{notice: attachment.FailureNotice}
	fixture := newFixture(t, func(options *brain.Options) { options.Attachments = receiver })
	fixture.queueReply("好", "plain")

	err := fixture.brain.Handle(t.Context(), documentMessage("幫我看"))

	prompts := fixture.backend.snapshotPrompts()
	if err != nil || len(prompts) != 2 || prompts[1] != "[chat_id=1001 thread=]\n[附件下載失敗，agent 看不到這份檔案]\n幫我看" {
		t.Fatalf("err %v, prompts %q", err, prompts)
	}
}

// Feature: 文件附件通知
//
//	Scenario: 綁定專案的對話把檔案存到專案路徑，沒有附件處理時不影響一般訊息（go-attachments: Document attachment parity）
//	  Given 綁定專案 alpha 的主聊天；另一個大腦沒有設定附件處理
//	  When 使用者傳文件；另一個大腦收到一則帶文件的訊息
//	  Then 附件處理收到的工作目錄是 alpha 的路徑；沒有附件處理的大腦照常送出使用者文字而沒有通知
func Test_Brain_Handle_Document_UsesProjectPath(t *testing.T) {
	receiver := &recordingReceiver{notice: attachment.Notice("5_report.pdf")}
	bound := newProjectFixture(t, func(options *brain.Options) { options.Attachments = receiver })
	_ = bound.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", Agent: text("fake"), ProjectID: &bound.alpha.ID}, time.Now())
	plain := newFixture(t, nil)

	boundErr := bound.brain.Handle(t.Context(), documentMessage("幫我看"))
	plainErr := plain.brain.Handle(t.Context(), documentMessage("幫我看"))

	plainPrompts := plain.backend.snapshotPrompts()
	if boundErr != nil || plainErr != nil || len(receiver.cwds) != 1 || receiver.cwds[0] != bound.alpha.Path {
		t.Fatalf("errors %v %v, working directories %q, want %q", boundErr, plainErr, receiver.cwds, bound.alpha.Path)
	}
	if len(plainPrompts) != 2 || plainPrompts[1] != "[chat_id=1001 thread=]\n幫我看" || strings.Contains(plainPrompts[1], "上傳") {
		t.Fatalf("plain prompts %q", plainPrompts)
	}
}
