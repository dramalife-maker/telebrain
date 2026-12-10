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

// Feature: 觀察到訊息的日誌
//
//	Scenario: 日誌記訊息和擁有者的關係與是否收進收件匣，不記內容與帳號名稱（go-inbox-private-chat-names: Observed-message log records values）
//	  Given 一則被標記、回覆擁有者且收件匣收下的群組訊息；一則提到擁有者但收件匣不收的訊息
//	  When LogConsumer 記錄
//	  Then 第一筆 mentions_operator=false、replies_to_operator=true、mentioned=true、captured=true；第二筆 mentions_operator=true、captured=false
func Test_LogConsumer_RecordsHowTheMessageIsAddressed(t *testing.T) {
	var buffer bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buffer, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	consumer := LogConsumer{Captured: func(_ context.Context, message userclient.Observed) bool { return message.MessageID == 1 }}
	body, poll := "私密內容 @alice", "poll"

	consumer.Observe(context.Background(), userclient.Observed{MessageID: 1, ChatID: -100, IsGroup: true, RepliesToOperator: true, Mentioned: true, HasAt: true, Rich: true, EntityKinds: []string{"mention", "url"}, MediaKind: &poll, Text: &body})
	consumer.Observe(context.Background(), userclient.Observed{MessageID: 2, ChatID: -100, IsGroup: true, MentionsOperator: true, Text: &body})

	lines := strings.Split(strings.TrimSpace(buffer.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("log:\n%s", buffer.String())
	}
	for index, wanted := range [][]string{
		{"mentions_operator=false", "replies_to_operator=true", "mentioned=true", "captured=true", "rich=true", "has_at=true", "entity_kinds=mention,url", "media_kind=poll"},
		{"mentions_operator=true", "replies_to_operator=false", "mentioned=false", "captured=false"},
	} {
		for _, want := range wanted {
			if !strings.Contains(lines[index], want) {
				t.Errorf("line %d lacks %s: %s", index+1, want, lines[index])
			}
		}
		if strings.Contains(lines[index], "私密") || strings.Contains(lines[index], "alice") {
			t.Errorf("line %d carries text or a name: %s", index+1, lines[index])
		}
	}
}
