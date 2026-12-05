package contracttests

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Fixed ids and texts the second batch of scenarios shares.
const (
	// otherUserID is allowed in the default chat but is not its admin.
	otherUserID = int64(2002)
	// firstTopic and secondTopic are topic ids of the default chat.
	firstTopic  = int64(11)
	secondTopic = int64(12)
	// homeTopic is the configured home thread in the home-thread scenarios.
	homeTopic = int64(42)

	briefingMarker      = "你是 telebrain 的協調者"
	summaryMarker       = "[telebrain-session-summary]"
	memoryInjectPrefix  = "以下是使用者長期記憶的標題索引"
	summaryInjectPrefix = "以下是先前對話的延續摘要，請接續：\n"
	helpMarker          = "可用指令"
	reloadedReply       = "助理 session 已重載。"
)

// startWith starts an instance with opts and returns it with a context that bounds the test's I/O.
func startWith(t *testing.T, opts harness.Options) (context.Context, *harness.Instance) {
	t.Helper()
	ctx := harness.NewContext(t, testTimeout)
	return ctx, harness.Start(ctx, t, opts)
}

// setHomeThread makes mutateConfig put the main chat in topic homeTopic of the default chat.
func setHomeThread(config map[string]any) {
	chat, isObject := config["chat"].(map[string]any)
	if isObject {
		chat["home_thread_id"] = homeTopic
	}
}

// countDelivered counts the texts the bot put in front of the default chat that contain substring.
func countDelivered(inst *harness.Instance, substring string) int {
	count := 0
	for _, request := range inst.Bot.ListDelivered(inst.ChatID) {
		if strings.Contains(request.Text(), substring) {
			count++
		}
	}
	return count
}

// say sends text as userID in the default chat; a zero threadID is the chat without a topic.
func say(inst *harness.Instance, userID, threadID int64, text string) {
	if threadID == 0 {
		inst.Bot.SendText(inst.ChatID, userID, text)
		return
	}
	inst.Bot.SendTextInThread(inst.ChatID, userID, threadID, text)
}

// commandReplyTextAfter returns the first sendMessage text to chatID+threadID in after.
// editMessageText from an earlier background turn must not count as the command reply.
func commandReplyTextAfter(after []harness.BotRequest, chatID, threadID int64) string {
	wantChat := strconv.FormatInt(chatID, 10)
	wantThread := ""
	if threadID != 0 {
		wantThread = strconv.FormatInt(threadID, 10)
	}
	for _, request := range after {
		if request.Method != "sendMessage" {
			continue
		}
		if request.ChatID() != wantChat || request.MessageThreadID() != wantThread {
			continue
		}
		return request.Text()
	}
	return ""
}

// commandReply sends a slash command as the admin and returns the one text the bot answers it with.
func commandReply(t *testing.T, inst *harness.Instance, threadID int64, command string) string {
	t.Helper()
	before := len(inst.Bot.ListRequests())
	say(inst, inst.UserID, threadID, command)
	var text string
	harness.Eventually(t, eventTimeout, "a reply to "+command, func() bool {
		text = commandReplyTextAfter(inst.Bot.ListRequests()[before:], inst.ChatID, threadID)
		return text != ""
	})
	return text
}

// converse sends ping as the admin and waits until the agent's pong has been delivered one more time.
func converse(t *testing.T, inst *harness.Instance, threadID int64, text string) {
	t.Helper()
	before := countDelivered(inst, "pong")
	say(inst, inst.UserID, threadID, text)
	harness.Eventually(t, eventTimeout, "a pong after "+text, func() bool { return countDelivered(inst, "pong") > before })
}

// waitSessionPrompts waits until the index-th agent session that received prompts (from 0) has at least count prompts.
func waitSessionPrompts(t *testing.T, inst *harness.Instance, index, count int) []string {
	t.Helper()
	var prompts []string
	harness.Eventually(t, eventTimeout, "prompts of agent session", func() bool {
		sessions := inst.Agent.ListPromptedSessions()
		if len(sessions) <= index || len(sessions[index].Prompts) < count {
			return false
		}
		prompts = sessions[index].Prompts
		return true
	})
	return prompts
}

// containsAny reports whether any text contains substring.
func containsAny(texts []string, substring string) bool {
	for _, text := range texts {
		if strings.Contains(text, substring) {
			return true
		}
	}
	return false
}

// summaryScript makes the fake agent answer a summary request with summaryText and any other
// prompt containing ping with a send_message pong.
func summaryScript(summaryText string) harness.Script {
	return harness.Script{Rules: []harness.Rule{
		{Match: summaryMarker, Actions: []harness.Action{{Reply: summaryText}}},
		pingRule(),
	}}
}

func pingRule() harness.Rule {
	return harness.Rule{Match: "ping", Actions: []harness.Action{
		{Call: &harness.Call{Tool: "send_message", Args: map[string]any{"chat_id": "{{chat_id}}", "text": "pong"}}},
	}}
}
