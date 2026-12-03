package contracttests

import (
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: contract-tests helper race
//
//	Scenario: Earlier background edit arrives after the snapshot
//	  Given a previous /task background turn whose final placeholder edit is delayed until after the next command's snapshot
//	  When the next command's reply is captured
//	  Then the helper returns that command's own reply, not the earlier edit
func Test_CommandReplyTextAfter_IgnoresBackgroundEdit(t *testing.T) {
	const (
		chatID      = int64(1001)
		threadID    = int64(11)
		commandText = "已開啟任務話題 #"
		editText    = "（沒有回應）"
	)
	afterSnapshot := []harness.BotRequest{
		{
			Method: "editMessageText",
			Params: map[string]any{
				"chat_id": chatID, "message_id": int64(1000),
				"message_thread_id": threadID, "text": editText,
			},
		},
		{
			Method: "sendMessage",
			Params: map[string]any{
				"chat_id": chatID, "message_thread_id": threadID, "text": commandText,
			},
		},
	}

	got := commandReplyTextAfter(afterSnapshot, chatID, threadID)
	if got != commandText {
		t.Fatalf("commandReplyTextAfter = %q, want %q (must not take the delayed background edit)", got, commandText)
	}
}

// Feature: contract-tests helper race
//
//	Scenario: Earlier background edit arrives after the snapshot（無 topic）
func Test_CommandReplyTextAfter_IgnoresBackgroundEdit_NoThread(t *testing.T) {
	const (
		chatID      = int64(1001)
		commandText = "助理 session 已重載。"
		editText    = "（沒有回應）"
	)
	afterSnapshot := []harness.BotRequest{
		{Method: "editMessageText", Params: map[string]any{"chat_id": chatID, "message_id": int64(1), "text": editText}},
		{Method: "sendMessage", Params: map[string]any{"chat_id": chatID, "text": commandText}},
	}
	got := commandReplyTextAfter(afterSnapshot, chatID, 0)
	if got != commandText {
		t.Fatalf("commandReplyTextAfter = %q, want %q", got, commandText)
	}
}
