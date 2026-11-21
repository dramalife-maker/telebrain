package conversation

import (
	"context"
	"slices"
	"testing"

	"telebrain/domain/chat"
)

// orderedRunner answers a command and registers work that must follow the reply.
type orderedRunner struct{ events *[]string }

func (runner orderedRunner) Run(ctx context.Context, _ chat.IncomingMessage) string {
	chat.AfterReply(ctx, func() { *runner.events = append(*runner.events, "after reply") })
	return "指令回覆"
}

// orderedMessenger records the order of sends in the same list as the runner's work.
type orderedMessenger struct {
	recordingMessenger
	events *[]string
}

func (messenger *orderedMessenger) Send(ctx context.Context, request chat.SendRequest) (string, error) {
	*messenger.events = append(*messenger.events, "reply: "+request.Text)
	return messenger.recordingMessenger.Send(ctx, request)
}

// Feature: 對話路由
//
//	Scenario: 指令登記的後續工作在回覆送出之後才執行（go-project-commands: Task prompt follows its confirmation）
//	  Given 一個指令會登記「回覆後」工作的執行器
//	  When 管理員送出該指令
//	  Then 先送出指令回覆，之後才執行登記的工作
func Test_Route_RunsAfterReplyWorkAfterTheReply(t *testing.T) {
	var events []string
	messenger := &orderedMessenger{events: &events}

	route(t.Context(), &recordingHandler{}, orderedRunner{events: &events}, messenger, testAdminID, false,
		chat.IncomingMessage{ConversationID: "1001", SenderID: testAdminID, Text: "/task 做事"})

	if !slices.Equal(events, []string{"reply: 指令回覆", "after reply"}) {
		t.Fatalf("events = %v", events)
	}
}
