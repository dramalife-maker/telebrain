package brain_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/application/attachment/command"
	"telebrain/application/attachment/unit_test/fake"
	"telebrain/domain/agenthome"
	"telebrain/domain/attachment"
	"telebrain/domain/chat"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/brain"
)

// recordingReceiver is a brain.AttachmentReceiver that returns notice and remembers the working directories.
type recordingReceiver struct {
	mutex   sync.Mutex
	notice  string
	cwds    []string
	message []chat.IncomingMessage
}

func (receiver *recordingReceiver) Handle(_ context.Context, cwd string, message chat.IncomingMessage) (string, string) {
	receiver.mutex.Lock()
	defer receiver.mutex.Unlock()
	receiver.cwds = append(receiver.cwds, cwd)
	receiver.message = append(receiver.message, message)
	if message.Attachment == nil {
		return "", ""
	}
	return receiver.notice, ""
}

func documentMessage(text string) chat.IncomingMessage {
	incoming := message(text)
	incoming.Attachment = &chat.Attachment{FileName: "report.pdf", FileID: "F1"}
	return incoming
}

// Feature: 文件附件通知
//
//	Scenario: 附件通知接在對話標頭之後、使用者文字之前，下載在 session 的工作目錄進行（go-attachments: Document attachment parity）
//	  Given 主對話的新 session；附件處理回傳「[使用者上傳了檔案：C:\work\.brain\temp\5_report.pdf]」
//	  When 使用者傳 caption「幫我看」的文件，再傳一則純文字
//	  Then 第一則 prompt 是「[chat_id=1001 thread=]\n[使用者上傳了檔案：C:\work\.brain\temp\5_report.pdf]\n幫我看」；附件處理收到大腦工作目錄；第二則 prompt 沒有通知
func Test_Brain_Handle_Document_PutsNoticeBeforeText(t *testing.T) {
	receiver := &recordingReceiver{notice: attachment.Notice(`C:\work\.brain\temp\5_report.pdf`)}
	workdir := t.TempDir()
	fixture := newFixture(t, func(options *brain.Options) {
		options.Attachments = receiver
		options.Home = fixedHome(workdir)
	})
	fixture.queueReply("看過了", "plain")

	first := fixture.brain.Handle(t.Context(), documentMessage("幫我看"))
	second := fixture.brain.Handle(t.Context(), message("謝謝"))

	prompts := fixture.backend.snapshotPrompts()
	wantFirst := "[chat_id=1001 thread=]\n[使用者上傳了檔案：C:\\work\\.brain\\temp\\5_report.pdf]\n幫我看"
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
//	Scenario: 附件存進這個 agent 家裡的 .brain\temp；沒有附件處理時不影響一般訊息（agent-session-home: Conversation sessions run in the agent home）
//	  Given 家在自訂資料夾的 agent，接實際的附件接收（假的下載）；另一個大腦沒有設定附件處理
//	  When 使用者傳文件；另一個大腦收到一則帶文件的訊息
//	  Then 檔案在 <家>\.brain\temp；沒有附件處理的大腦照常送出使用者文字而沒有通知
func Test_Brain_Handle_Document_LandsInTheAgentHome(t *testing.T) {
	home := t.TempDir()
	agents := map[string]settingsdomain.AgentConfig{"fake": homeAgent(7, home)}
	receive := command.NewReceiveDocument(fake.NewFetcher(map[string]string{"F1": "pdf"}), fake.NewDownloads(), time.Now)
	rooted := newFixture(t, func(options *brain.Options) {
		options.Attachments, options.Agents = receive, agents
		options.Home = brain.AgentHomes(agenthome.Homes{DatabasePath: filepath.Join(t.TempDir(), "telebrain.db")}, agents)
	})
	plain := newFixture(t, nil)

	rootedErr := rooted.brain.Handle(t.Context(), documentMessage("幫我看"))
	plainErr := plain.brain.Handle(t.Context(), documentMessage("幫我看"))

	_, statErr := os.Stat(filepath.Join(home, ".brain", "temp", message("").MessageID+"_report.pdf"))
	plainPrompts := plain.backend.snapshotPrompts()
	if rootedErr != nil || plainErr != nil || statErr != nil {
		t.Fatalf("errors %v %v, stored file %v", rootedErr, plainErr, statErr)
	}
	if len(plainPrompts) != 2 || plainPrompts[1] != "[chat_id=1001 thread=]\n幫我看" {
		t.Fatalf("plain prompts %q", plainPrompts)
	}
}

// Feature: 照片附件通知
//
//	Scenario: 只有照片、下載失敗也照常開一輪（telegram-document-upload: Attachment Notice in Agent Prompt）
//	  Given 附件處理回傳圖片失敗通知
//	  When 使用者傳一張沒有文字的照片
//	  Then prompt 是「[chat_id=1001 thread=]\n[圖片下載失敗，agent 看不到這張圖]\n」
func Test_Brain_Handle_PhotoWithoutText_FailureStillRunsTurn(t *testing.T) {
	receiver := &recordingReceiver{notice: attachment.PhotoFailureNotice}
	fixture := newFixture(t, func(options *brain.Options) { options.Attachments = receiver })
	fixture.queueReply("好", "plain")
	incoming := message("")
	incoming.Attachment = &chat.Attachment{FileName: "photo.jpg", FileID: "P1", IsPhoto: true}

	err := fixture.brain.Handle(t.Context(), incoming)

	prompts := fixture.backend.snapshotPrompts()
	if err != nil || len(prompts) != 2 || prompts[1] != "[chat_id=1001 thread=]\n[圖片下載失敗，agent 看不到這張圖]\n" {
		t.Fatalf("err %v, prompts %q", err, prompts)
	}
}

// albumReceiver gives every photo its own notice and image path.
type albumReceiver struct{}

func (albumReceiver) Handle(_ context.Context, _ string, message chat.IncomingMessage) (string, string) {
	return attachment.PhotoNotice(`C:\work\.brain\temp\` + message.MessageID + "_photo.jpg"), message.MessageID + "_photo.jpg"
}

// Feature: 照片附件通知
//
//	Scenario: 相簿是一輪、一個回覆，帶每張的提示行與相簿文字（telegram-document-upload: Document Attachment Ingestion）
//	  Given 帶另外兩則的照片訊息，caption「看這三張」
//	  When 大腦處理
//	  Then 只有一個使用者回合：三行圖片提示（依到達順序）接「看這三張」
//
// spectra-scenario: telegram-document-upload / Album becomes one turn
func Test_Brain_Handle_Album_OneTurnWithEveryNotice(t *testing.T) {
	fixture := newFixture(t, func(options *brain.Options) { options.Attachments = albumReceiver{} })
	fixture.queueReply("看過了", "plain")
	photo := func(id string) chat.IncomingMessage {
		incoming := message("")
		incoming.MessageID = id
		incoming.Attachment = &chat.Attachment{FileName: "photo.jpg", FileID: "P" + id, IsPhoto: true}
		return incoming
	}
	incoming := photo("1")
	incoming.Text = "看這三張"
	incoming.Album = []chat.IncomingMessage{photo("2"), photo("3")}

	err := fixture.brain.Handle(t.Context(), incoming)

	prompts := fixture.backend.snapshotPrompts()
	want := "[chat_id=1001 thread=]\n[使用者上傳了圖片：C:\\work\\.brain\\temp\\1_photo.jpg（可以直接讀取這個檔案查看圖片）]\n[使用者上傳了圖片：C:\\work\\.brain\\temp\\2_photo.jpg（可以直接讀取這個檔案查看圖片）]\n[使用者上傳了圖片：C:\\work\\.brain\\temp\\3_photo.jpg（可以直接讀取這個檔案查看圖片）]\n看這三張"
	if err != nil || len(prompts) != 2 || prompts[1] != want {
		t.Fatalf("err %v, prompts %q", err, prompts)
	}
}

// Feature: 附件提示行的路徑
//
//	Scenario: 提示行帶工作目錄的絕對路徑，agent 不必猜相對路徑的基準（telegram-document-upload: Attachment Notice in Agent Prompt）
//	  Given 以實際的附件接收（假的下載）接上大腦
//	  When 使用者傳一張照片與一份文件
//	  Then 兩個 prompt 的提示行都是大腦工作目錄下該檔的絕對路徑，該檔存在
//
// spectra-scenario: telegram-document-upload / Successful download notice
// spectra-scenario: telegram-document-upload / Photo notice
func Test_Brain_Handle_AttachmentNotice_IsTheAbsolutePath(t *testing.T) {
	workdir := t.TempDir()
	receive := command.NewReceiveDocument(fake.NewFetcher(map[string]string{"P1": "jpeg", "F1": "pdf"}), fake.NewDownloads(), time.Now)
	fixture := newFixture(t, func(options *brain.Options) {
		options.Attachments = receive
		options.Home = fixedHome(workdir)
	})
	fixture.queueReply("好", "plain")
	photo := message("")
	photo.Attachment = &chat.Attachment{FileName: "photo.jpg", FileID: "P1", IsPhoto: true}

	photoErr := fixture.brain.Handle(t.Context(), photo)
	documentErr := fixture.brain.Handle(t.Context(), documentMessage(""))

	prompts := fixture.backend.snapshotPrompts()
	stored := filepath.Join(workdir, ".brain", "temp")
	wantPhoto := filepath.Join(stored, photo.MessageID+"_photo.jpg")
	wantDocument := filepath.Join(stored, photo.MessageID+"_report.pdf")
	if photoErr != nil || documentErr != nil || len(prompts) != 3 || !filepath.IsAbs(wantPhoto) ||
		!strings.Contains(prompts[1], "[使用者上傳了圖片："+wantPhoto+"（可以直接讀取這個檔案查看圖片）]") ||
		!strings.Contains(prompts[2], "[使用者上傳了檔案："+wantDocument+"]") {
		t.Fatalf("errors %v %v, prompts %q", photoErr, documentErr, prompts)
	}
	for _, path := range []string{wantPhoto, wantDocument} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
}
