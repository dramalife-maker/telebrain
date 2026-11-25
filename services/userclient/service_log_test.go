package userclient

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"telebrain/domain/userclient"
)

// Feature: 觀察到訊息的日誌
//
//	Scenario: 日誌記 thread_id 與 chat_title 的值，沒有時記為空，不記訊息內容（go-inbox-private-chat-names: Observed-message log records values）
//	  Given 話題 42、聊天「工作群」的訊息；另一則沒有話題與聊天名稱的訊息
//	  When LogConsumer 記錄
//	  Then 第一筆含 thread_id=42 與 chat_title=工作群；第二筆 thread_id 與 chat_title 為空；兩筆都不含訊息內容，也不含記憶體位址（0xc）
func Test_LogConsumer_RecordsValuesNotAddresses(t *testing.T) {
	var buffer bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buffer, nil))
	previous := slog.Default()
	slog.SetDefault(logger)
	t.Cleanup(func() { slog.SetDefault(previous) })
	thread, title, body := int32(42), "工作群", "私密內容"

	LogConsumer{}.Observe(context.Background(), userclient.Observed{MessageID: 1, ChatID: -100, ThreadID: &thread, ChatTitle: &title, Text: &body})
	LogConsumer{}.Observe(context.Background(), userclient.Observed{MessageID: 2, ChatID: 7, Text: &body})

	lines := strings.Split(strings.TrimSpace(buffer.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "thread_id=42") || !strings.Contains(lines[0], "chat_title=工作群") {
		t.Fatalf("log:\n%s", buffer.String())
	}
	if !strings.Contains(lines[1], `thread_id=""`) || !strings.Contains(lines[1], `chat_title=""`) {
		t.Fatalf("second line:\n%s", lines[1])
	}
	for _, line := range lines {
		if strings.Contains(line, body) || strings.Contains(line, "0xc") {
			t.Fatalf("line leaks text or an address: %s", line)
		}
	}
}
