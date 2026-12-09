package scheduler_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/relay"
	"telebrain/domain/schedule"
)

// fakeFiles is a chat.FileSender that records the files and refuses the paths in fail.
type fakeFiles struct {
	mutex sync.Mutex
	sent  []chat.SendFileRequest
	fail  map[string]bool
}

func (files *fakeFiles) SendFile(_ context.Context, request chat.SendFileRequest) (string, error) {
	files.mutex.Lock()
	defer files.mutex.Unlock()
	if files.fail[request.Path] {
		return "", errors.New("telegram error (HTTP 400): wrong file")
	}
	files.sent = append(files.sent, request)
	return "9", nil
}

func (files *fakeFiles) requests() []chat.SendFileRequest {
	files.mutex.Lock()
	defer files.mutex.Unlock()
	return append([]chat.SendFileRequest(nil), files.sent...)
}

// queueReplyWithFiles makes the agent queue text and files as send_message and send_file would.
func (f *fixture) queueReplyWithFiles(text string, files ...relay.File) {
	f.backend.script = func(*fakeSession, string) (agent.Finished, error) {
		if text != "" {
			f.replies.Put("1001", nil, text, "plain")
		}
		for _, file := range files {
			f.replies.AppendFile("1001", nil, file.Path, file.Caption)
		}
		return agent.Finished{StopReason: "end_turn"}, nil
	}
	f.put(schedule.Schedule{ID: 1, Title: "t", Kind: "agent", Prompt: "做", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00"), AgentType: text0("fake")})
}

func text0(value string) *string { return &value }

// Feature: agent 排程回覆帶檔案
//
//	Scenario: 文字先送，再依序把每個檔案連同 caption 送到排程的聊天與話題（go-attachments: Document attachment parity）
//	  Given agent 排入文字「報告好了」與兩個檔案（第一個有 caption「圖表」）
//	  When tick
//	  Then 聊天先收到文字；檔案依序送出，第一個帶 caption「圖表」、第二個沒有；結果記 ok
func Test_Tick_AgentReply_SendsTextThenFiles(t *testing.T) {
	f := newFixture(t)
	f.queueReplyWithFiles("報告好了", relay.File{Path: "/srv/alpha/chart.png", Caption: "圖表"}, relay.File{Path: "/srv/alpha/data.csv"})

	f.scheduler().Tick(t.Context())

	sent := f.files.requests()
	if texts := f.messenger.texts(); len(texts) != 1 || texts[0] != "報告好了" {
		t.Fatalf("texts %q", texts)
	}
	if len(sent) != 2 || sent[0].ChatID != "1001" || sent[0].Path != "/srv/alpha/chart.png" || sent[0].Caption != "圖表" || sent[1].Path != "/srv/alpha/data.csv" || sent[1].Caption != "" {
		t.Fatalf("files %+v", sent)
	}
	if *f.get(t, 1).LastResult != "ok" {
		t.Fatalf("row = %+v", f.get(t, 1))
	}
}

// Feature: agent 排程回覆帶檔案
//
//	Scenario: 只有檔案沒有文字的回覆也算成功並送檔，且送到排程的話題（go-attachments: Document attachment parity）
//	  Given thread 為 1348 的 agent 排程，agent 只排入一個檔案
//	  When tick
//	  Then 沒有文字訊息；檔案送到 chat 1001 話題 1348；結果記 ok
func Test_Tick_AgentReply_FilesOnly(t *testing.T) {
	f := newFixture(t)
	f.backend.script = func(*fakeSession, string) (agent.Finished, error) {
		thread := "1348"
		f.replies.AppendFile("1001", &thread, "/srv/out.pdf", "")
		return agent.Finished{StopReason: "end_turn"}, nil
	}
	thread := int64(1348)
	f.put(schedule.Schedule{ID: 1, Title: "t", Kind: "agent", Prompt: "做", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00"), AgentType: text0("fake"), ThreadID: &thread})

	f.scheduler().Tick(t.Context())

	sent := f.files.requests()
	if len(f.messenger.texts()) != 0 || len(sent) != 1 || sent[0].ThreadID == nil || *sent[0].ThreadID != "1348" || *f.get(t, 1).LastResult != "ok" {
		t.Fatalf("texts %q, files %+v, row %+v", f.messenger.texts(), sent, f.get(t, 1))
	}
}

// Feature: agent 排程回覆帶檔案
//
//	Scenario: 某個檔案送不出去時在聊天通知（只露檔名），其餘檔案照送，結果仍記 ok（go-attachments: Document attachment parity）
//	  Given 兩個檔案，第一個（Windows 路徑）會被平台拒絕
//	  When tick
//	  Then 聊天收到「⏰ 排程 S-1（t）檔案送出失敗：report.pdf」，不含目錄；第二個檔案仍送出；結果記 ok
func Test_Tick_AgentReply_FileFailureIsReportedByName(t *testing.T) {
	f := newFixture(t)
	failing := `C:\secret\dir\report.pdf`
	f.files.fail = map[string]bool{failing: true}
	f.queueReplyWithFiles("", relay.File{Path: failing}, relay.File{Path: "/srv/ok.txt"})

	f.scheduler().Tick(t.Context())

	texts := f.messenger.texts()
	sent := f.files.requests()
	if len(texts) != 1 || texts[0] != "⏰ 排程 S-1（t）檔案送出失敗：report.pdf" || strings.Contains(texts[0], "secret") {
		t.Fatalf("texts %q", texts)
	}
	if len(sent) != 1 || sent[0].Path != "/srv/ok.txt" || *f.get(t, 1).LastResult != "ok" {
		t.Fatalf("files %+v, row %+v", sent, f.get(t, 1))
	}
}

// Feature: agent 排程回覆帶檔案
//
//	Scenario: 送檔失敗且失敗通知也送不出去時，這次排程記 failed（go-attachments: Document attachment parity）
//	  Given 檔案會被拒絕，且平台拒絕所有純文字訊息
//	  When tick
//	  Then 結果記 failed，last_error 以「訊息送出失敗：」開頭
func Test_Tick_AgentReply_FileFailureThatCannotBeReported_RecordsFailed(t *testing.T) {
	f := newFixture(t)
	f.files.fail = map[string]bool{"/srv/a.pdf": true}
	f.messenger.failFor = chat.FormatPlain
	f.queueReplyWithFiles("", relay.File{Path: "/srv/a.pdf"})

	f.scheduler().Tick(t.Context())

	row := f.get(t, 1)
	if *row.LastResult != "failed" || row.LastError == nil || !strings.HasPrefix(*row.LastError, "訊息送出失敗：") {
		t.Fatalf("row = %+v (%v)", row, row.LastError)
	}
}

// Feature: agent 排程回覆帶檔案
//
//	Scenario: 沒有送檔能力時當作送檔失敗通知（go-attachments: Document attachment parity）
//	  Given 排程器沒有設定檔案傳送
//	  When tick 一筆帶檔案的 agent 排程
//	  Then 聊天收到「⏰ 排程 S-1（t）檔案送出失敗：a.pdf」
func Test_Tick_AgentReply_WithoutAFileSender_ReportsFailure(t *testing.T) {
	f := newFixture(t)
	f.queueReplyWithFiles("", relay.File{Path: "/srv/a.pdf"})

	f.schedulerWithoutFiles().Tick(t.Context())

	if texts := f.messenger.texts(); len(texts) != 1 || texts[0] != "⏰ 排程 S-1（t）檔案送出失敗：a.pdf" {
		t.Fatalf("texts %q", texts)
	}
}
