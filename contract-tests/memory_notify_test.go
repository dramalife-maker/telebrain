package contracttests

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

const (
	secondChatID     = int64(1002)
	memoryNotifyAdd  = "新增長期記憶："
	memoryNotifyEdit = "更新長期記憶："
)

// waitMemoryNotices waits until at least count prompts contain marker+content.
func waitMemoryNotices(t *testing.T, inst *harness.Instance, marker, content string, count int) []string {
	t.Helper()
	needle := marker + content
	var found []string
	harness.Eventually(t, eventTimeout, fmt.Sprintf("%d memory notices for %q", count, content), func() bool {
		found = nil
		for _, prompt := range inst.Agent.ListPrompts() {
			if strings.Contains(prompt, needle) {
				found = append(found, prompt)
			}
		}
		return len(found) >= count
	})
	return found
}

// Feature: 新增記憶通知
//
//	Scenario: 全域新增通知每一個活著的主聊天 session
//	對應 openspec explicit-long-term-memory: Successful add notifies a live main-chat session when present
func Test_MemoryAdd_GlobalNotifiesEveryMainChat(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "Successful add notifies a live main-chat session when present")
	_, inst := startWith(t, harness.Options{ExtraChatIDs: []int64{secondChatID}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")
	inst.Bot.SendText(secondChatID, inst.UserID, "ping")
	inst.Bot.WaitDelivered(t, secondChatID, "pong", eventTimeout)

	commandReply(t, inst, 0, "/remember add --global 喜歡簡短回覆")
	notices := waitMemoryNotices(t, inst, memoryNotifyAdd, "喜歡簡短回覆", 2)
	if len(notices) != 2 {
		t.Fatalf("global add notices = %d (%v), want 2", len(notices), notices)
	}
}

// Feature: 新增記憶通知
//
//	Scenario: 限定範圍只通知相符的主聊天；另一個主聊天不收到
func Test_MemoryAdd_ScopedNotifiesOnlyMatchingSession(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "Successful add notifies a live main-chat session when present")
	_, inst := startWith(t, harness.Options{ExtraChatIDs: []int64{secondChatID}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")
	inst.Bot.SendText(secondChatID, inst.UserID, "ping")
	inst.Bot.WaitDelivered(t, secondChatID, "pong", eventTimeout)
	before := len(inst.Agent.ListPrompts())

	commandReply(t, inst, 0, "/remember add 只給這個聊天")
	notices := waitMemoryNotices(t, inst, memoryNotifyAdd, "只給這個聊天", 1)
	if len(notices) != 1 {
		t.Fatalf("scoped notices = %v", notices)
	}
	after := inst.Agent.ListPrompts()[before:]
	extra := 0
	for _, prompt := range after {
		if strings.Contains(prompt, memoryNotifyAdd+"只給這個聊天") {
			extra++
		}
	}
	if extra != 1 {
		t.Fatalf("matching-session notices = %d, prompts after add = %v", extra, after)
	}
}

// Feature: 新增記憶通知
//
//	Scenario: 沒有相符的活 session 時不通知
func Test_MemoryAdd_NoMatchingLiveSession_NotifiesNobody(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "Successful add notifies a live main-chat session when present")
	_, inst := startWith(t, harness.Options{ExtraChatIDs: []int64{secondChatID}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")
	before := len(inst.Agent.ListPrompts())

	inst.Bot.SendText(secondChatID, inst.UserID, "/remember add 沒人聽的記憶")
	inst.Bot.WaitDelivered(t, secondChatID, "已新增長期記憶", eventTimeout)
	time.Sleep(2 * time.Second)
	for _, prompt := range inst.Agent.ListPrompts()[before:] {
		if strings.Contains(prompt, memoryNotifyAdd) {
			t.Fatalf("unexpected notify: %q", prompt)
		}
	}
}

// Feature: 新增記憶通知
//
//	Scenario: 只有話題 session 活著時，話題不會被通知
func Test_MemoryAdd_TopicSession_NotNotified(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "Successful add notifies a live main-chat session when present")
	_, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, firstTopic, "ping")
	before := len(inst.Agent.ListPrompts())

	commandReply(t, inst, firstTopic, "/remember add --global 全域但不通知話題")
	time.Sleep(2 * time.Second)
	for _, prompt := range inst.Agent.ListPrompts()[before:] {
		if strings.Contains(prompt, memoryNotifyAdd) {
			t.Fatalf("topic session was notified: %q", prompt)
		}
	}
}

// Feature: 新增記憶通知
//
//	Scenario: 有設定主場 thread 時只通知主場
func Test_MemoryAdd_HomeThreadOnly_WhenConfigured(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "Successful add notifies a live main-chat session when present")
	_, inst := startWith(t, harness.Options{MutateConfig: setHomeThread})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, homeTopic, "ping")
	converse(t, inst, 0, "ping in general")
	before := len(inst.Agent.ListPrompts())

	commandReply(t, inst, homeTopic, "/remember add --global 主場才看得到")
	notices := waitMemoryNotices(t, inst, memoryNotifyAdd, "主場才看得到", 1)
	if len(notices) != 1 {
		t.Fatalf("home notices = %v", notices)
	}
	extra := 0
	for _, prompt := range inst.Agent.ListPrompts()[before:] {
		if strings.Contains(prompt, memoryNotifyAdd+"主場才看得到") {
			extra++
		}
	}
	if extra != 1 {
		t.Fatalf("want one home notify, got %d in %v", extra, inst.Agent.ListPrompts()[before:])
	}
}

// Feature: 更新記憶通知
//
//	Scenario: 成功更新時通知活著的主聊天
//	對應 openspec explicit-long-term-memory: Successful update notifies a live main-chat session when present
func Test_MemoryUpdate_NotifiesLiveMainChat(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "Successful update notifies a live main-chat session when present")
	_, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")
	id := replyID(t, commandReply(t, inst, 0, "/remember add --global 舊內容"))
	waitMemoryNotices(t, inst, memoryNotifyAdd, "舊內容", 1)
	before := len(inst.Agent.ListPrompts())

	commandReply(t, inst, 0, fmt.Sprintf("/remember update %d 新內容", id))
	notices := waitMemoryNotices(t, inst, memoryNotifyEdit, "新內容", 1)
	if len(notices) != 1 {
		t.Fatalf("update notices = %v", notices)
	}
	for _, prompt := range inst.Agent.ListPrompts()[before:] {
		if strings.Contains(prompt, memoryNotifyEdit+"新內容") {
			return
		}
	}
	t.Fatalf("no update notify after prompts=%v", inst.Agent.ListPrompts()[before:])
}

// Feature: 更新記憶通知
//
//	Scenario: 話題 session 不會收到更新通知；主場設定時只通知主場
func Test_MemoryUpdate_RespectsMainChatAndHome(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "Successful update notifies a live main-chat session when present")
	t.Run("topic not notified", func(t *testing.T) {
		_, inst := startInstance(t)
		inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
		converse(t, inst, firstTopic, "ping")
		id := replyID(t, commandReply(t, inst, firstTopic, "/remember add --global 話題旁的全域"))
		before := len(inst.Agent.ListPrompts())
		commandReply(t, inst, firstTopic, fmt.Sprintf("/remember update %d 話題旁更新", id))
		time.Sleep(2 * time.Second)
		for _, prompt := range inst.Agent.ListPrompts()[before:] {
			if strings.Contains(prompt, memoryNotifyEdit) {
				t.Fatalf("topic session was notified on update: %q", prompt)
			}
		}
	})
	t.Run("home thread only", func(t *testing.T) {
		_, inst := startWith(t, harness.Options{MutateConfig: setHomeThread})
		inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
		converse(t, inst, homeTopic, "ping")
		converse(t, inst, 0, "ping general")
		id := replyID(t, commandReply(t, inst, homeTopic, "/remember add --global 主場舊"))
		waitMemoryNotices(t, inst, memoryNotifyAdd, "主場舊", 1)
		before := len(inst.Agent.ListPrompts())
		commandReply(t, inst, homeTopic, fmt.Sprintf("/remember update %d 主場新", id))
		notices := waitMemoryNotices(t, inst, memoryNotifyEdit, "主場新", 1)
		if len(notices) != 1 {
			t.Fatalf("home update notices = %v", notices)
		}
		extra := 0
		for _, prompt := range inst.Agent.ListPrompts()[before:] {
			if strings.Contains(prompt, memoryNotifyEdit+"主場新") {
				extra++
			}
		}
		if extra != 1 {
			t.Fatalf("want one home update notify, got %d", extra)
		}
	})
	t.Run("scoped update only matching chat", func(t *testing.T) {
		_, inst := startWith(t, harness.Options{ExtraChatIDs: []int64{secondChatID}})
		inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
		converse(t, inst, 0, "ping")
		inst.Bot.SendText(secondChatID, inst.UserID, "ping")
		inst.Bot.WaitDelivered(t, secondChatID, "pong", eventTimeout)
		id := replyID(t, commandReply(t, inst, 0, "/remember add 範圍記憶"))
		waitMemoryNotices(t, inst, memoryNotifyAdd, "範圍記憶", 1)
		before := len(inst.Agent.ListPrompts())
		commandReply(t, inst, 0, fmt.Sprintf("/remember update %d 範圍更新", id))
		notices := waitMemoryNotices(t, inst, memoryNotifyEdit, "範圍更新", 1)
		if len(notices) != 1 {
			t.Fatalf("scoped update notices = %v", notices)
		}
		extra := 0
		for _, prompt := range inst.Agent.ListPrompts()[before:] {
			if strings.Contains(prompt, memoryNotifyEdit+"範圍更新") {
				extra++
			}
		}
		if extra != 1 {
			t.Fatalf("want one scoped update notify, got %d", extra)
		}
	})
}
