package contracttests

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// The fake Bot API numbers new topics from 5000 on, in the order telebrain makes the home topics.
const (
	coordinatorTopic = "5000"
	studioTopic      = int64(5002)
	reminderTopic    = "5003"
	newReminderTopic = "5005"
)

// topicOfAnswer is the topic of the message that ended up holding text, which telebrain writes into its placeholder.
func topicOfAnswer(t *testing.T, inst *harness.Instance, text string) string {
	t.Helper()
	answer := inst.Bot.WaitDelivered(t, inst.ChatID, text, eventTimeout)
	if answer.Method == "sendMessage" {
		return answer.MessageThreadID()
	}
	id, _ := answer.Params["message_id"].(float64)
	for _, request := range inst.Bot.ListRequestsNamed("sendMessage") {
		if request.ResultMessageID == int64(id) {
			return request.MessageThreadID()
		}
	}
	t.Fatalf("no message holds %q", text)
	return ""
}

// madeTopics are the names of the topics telebrain asked for, oldest first.
func madeTopics(inst *harness.Instance) []string {
	var names []string
	for _, request := range inst.Bot.ListRequestsNamed("createForumTopic") {
		names = append(names, request.Name())
	}
	return names
}

// Feature: telegram-home-topics — the owner's private chat is split into topics, writing in any of them is the main
// conversation, a deleted topic is made again and the main chat takes over when Telegram refuses to make one
func Test_HomeTopics_FromTheFirstStartToAnOutage(t *testing.T) {
	verifies(t, "telegram-home-topics", "Five home topics in the owner's private chat")
	verifies(t, "telegram-home-topics", "Writing in any home topic is the main conversation")
	verifies(t, "telegram-home-topics", "A topic that cannot be written is replaced")
	verifies(t, "telegram-home-topics", "Messages fall back to the main chat")
	bot := harness.NewFakeBot(t)
	bot.SetTopicsMode(true)
	ctx, inst := startWith(t, harness.Options{Bot: bot, MutateConfig: withFastHeartbeat, AgentNames: []string{"fake"}})
	five := []string{"跟協調者聊天", "群組摘要", "工作室回報", "待辦與提醒", "收件匣"}

	// 1. 第一次啟動建五個主題，問候在「跟協調者聊天」
	if topic := topicOfAnswer(t, inst, "我回來了"); topic != coordinatorTopic || !slices.Equal(madeTopics(inst), five) {
		t.Fatalf("the greeting is in topic %q, made %q", topic, madeTopics(inst))
	}

	// 2. 在「工作室回報」打字，回答在那裡；跟主聊天是同一段對話
	const remind = "部署失敗，請查看"
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{harness.HeartbeatReplyRule(remind), pingRule()}})
	inst.Bot.SendTextInThread(inst.ChatID, inst.UserID, studioTopic, "ping 官網做到哪")
	if topic := topicOfAnswer(t, inst, "pong"); topic != strconv.FormatInt(studioTopic, 10) {
		t.Fatalf("the answer is in topic %q", topic)
	}
	inst.Bot.SendText(inst.ChatID, inst.UserID, "ping 主聊天")
	written := inst.Agent.WaitPrompt(t, "主聊天", eventTimeout)
	if sessions := inst.Agent.ListPromptedSessions(); len(sessions) != 1 || strings.Contains(written, "topic=") || !strings.Contains(strings.Join(sessions[0].Prompts, "\n"), " topic=工作室回報]\nping 官網做到哪") {
		t.Fatalf("%d sessions, prompt %q", len(sessions), written)
	}

	// 3. 重啟不再建
	inst.Restart(ctx, t)
	if made := madeTopics(inst); !slices.Equal(made, five) {
		t.Fatalf("made after the restart: %q", made)
	}

	// 4. 「待辦與提醒」被刪掉，下一則提醒補建它，送到新的
	harness.WriteHeartbeatMD(t, inst.Dir, "# Heartbeat\n- check mail\n")
	inst.Bot.BreakTopic(reminderTopic)
	if result := inst.TriggerHeartbeatTick(ctx, t); result["outcome"] != "delivered" {
		t.Fatalf("tick = %v", result)
	}
	arrived := func(topic, text string) int {
		count := 0
		for _, request := range inst.Bot.ListRequestsNamed("sendMessage") {
			if request.ResultMessageID != 0 && request.MessageThreadID() == topic && request.Text() == text {
				count++
			}
		}
		return count
	}
	if made := madeTopics(inst); len(made) != 6 || made[5] != "待辦與提醒" || arrived(newReminderTopic, remind) != 1 {
		t.Fatalf("made %q, arrived %d", made, arrived(newReminderTopic, remind))
	}

	// 5. 新的也壞掉而且 Telegram 不肯建：改送主聊天，帶第一行，只有一次
	inst.Bot.BreakTopic(newReminderTopic)
	inst.Bot.RefuseTopics("Bad Request: BOT_TOPIC_WRONG_HOME")
	if result := inst.TriggerHeartbeatTick(ctx, t); result["outcome"] != "delivered" {
		t.Fatalf("tick during the outage = %v", result)
	}
	if fallen := arrived("", "（「待辦與提醒」主題暫時送不進去，先送到這裡）\n"+remind); fallen != 1 {
		t.Fatalf("the reminder reached the main chat %d times: %q", fallen, textsOf(inst))
	}
}
