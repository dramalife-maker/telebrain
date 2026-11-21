package brain_test

import (
	"strings"
	"testing"

	"telebrain/domain/chat"
	"telebrain/domain/memory"
	"telebrain/services/brain"
)

// noticeTarget is a conversation whose session the test opens.
type noticeTarget struct {
	chatID   string
	threadID string
}

func (target noticeTarget) message() chat.IncomingMessage {
	incoming := chat.IncomingMessage{ConversationID: target.chatID, Text: "hi"}
	if target.threadID != "" {
		thread := target.threadID
		incoming.ThreadID = &thread
	}
	return incoming
}

func scopeOf(chatID, threadID string) memory.Scope {
	scope := memory.Scope{ChatID: &chatID}
	if threadID != "" {
		scope.ThreadID = &threadID
	}
	return scope
}

// noticeCounts opens every target, sends the notice and returns how many times each session was prompted with it.
func noticeCounts(t *testing.T, mutate func(*brain.Options), targets []noticeTarget, notify func(*brain.Brain)) []int {
	t.Helper()
	fixture := newFixture(t, mutate)
	fixture.queueReply("ok", "plain")
	for _, target := range targets {
		_ = fixture.brain.Handle(t.Context(), target.message())
	}

	notify(fixture.brain)

	fixture.backend.mutex.Lock()
	defer fixture.backend.mutex.Unlock()
	counts := make([]int, len(targets))
	for index, opened := range fixture.backend.sessions {
		for _, prompt := range fixture.backend.perSession[opened] {
			if strings.HasSuffix(prompt, "長期記憶：喜歡簡短回覆") && (strings.HasPrefix(prompt, "新增") || strings.HasPrefix(prompt, "更新")) {
				counts[index]++
			}
		}
	}
	return counts
}

// Feature: 長期記憶通知
//
//	Scenario: 依範圍通知進行中的主聊天 session（go-agent-switch-notify: Memory notification parity）
//	  Given 進行中的主聊天 1001 與 2002、話題 1001/42，以及設定主場 thread 的群組
//	  When 新增或更新一筆全域、限定範圍或沒有相符 session 的記憶
//	  Then 全域通知每個主聊天；限定範圍只通知相符的主聊天；沒有相符的不通知；話題不通知；有主場 thread 時只通知主場
func Test_Brain_NotifyMemory_Table(t *testing.T) {
	plain := []noticeTarget{{chatID: "1001"}, {chatID: "2002"}, {chatID: "1001", threadID: "42"}}
	grouped := []noticeTarget{{chatID: "-100"}, {chatID: "-100", threadID: "42"}, {chatID: "-100", threadID: "7"}}
	home := int64(42)
	tests := []struct {
		name    string
		targets []noticeTarget
		mutate  func(*brain.Options)
		notify  func(*brain.Brain, *testing.T)
		want    []int
	}{
		{name: "global add notifies every main chat", targets: plain, want: []int{1, 1, 0},
			notify: func(b *brain.Brain, t *testing.T) {
				b.NotifyMemoryAdded(t.Context(), "喜歡簡短回覆", memory.Scope{})
			}},
		{name: "scoped add notifies the matching main chat only", targets: plain, want: []int{1, 0, 0},
			notify: func(b *brain.Brain, t *testing.T) {
				b.NotifyMemoryAdded(t.Context(), "喜歡簡短回覆", scopeOf("1001", ""))
			}},
		{name: "scoped add without a live match notifies nobody", targets: plain, want: []int{0, 0, 0},
			notify: func(b *brain.Brain, t *testing.T) {
				b.NotifyMemoryAdded(t.Context(), "喜歡簡短回覆", scopeOf("3003", ""))
			}},
		{name: "topic is never notified even when its scope matches", targets: plain, want: []int{0, 0, 0},
			notify: func(b *brain.Brain, t *testing.T) {
				b.NotifyMemoryAdded(t.Context(), "喜歡簡短回覆", scopeOf("1001", "42"))
			}},
		{name: "global update notifies every main chat", targets: plain, want: []int{1, 1, 0},
			notify: func(b *brain.Brain, t *testing.T) {
				b.NotifyMemoryUpdated(t.Context(), "喜歡簡短回覆", memory.Scope{})
			}},
		{name: "scoped update notifies the matching main chat only", targets: plain, want: []int{0, 1, 0},
			notify: func(b *brain.Brain, t *testing.T) {
				b.NotifyMemoryUpdated(t.Context(), "喜歡簡短回覆", scopeOf("2002", ""))
			}},
		{name: "home thread configured notifies only the home", targets: grouped, want: []int{0, 1, 0},
			mutate: func(options *brain.Options) { options.GroupID, options.HomeThreadID = -100, &home },
			notify: func(b *brain.Brain, t *testing.T) {
				b.NotifyMemoryAdded(t.Context(), "喜歡簡短回覆", memory.Scope{})
			}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := noticeCounts(t, testCase.mutate, testCase.targets, func(b *brain.Brain) { testCase.notify(b, t) })

			for index := range testCase.want {
				if got[index] != testCase.want[index] {
					t.Fatalf("notices per session = %v, want %v", got, testCase.want)
				}
			}
		})
	}
}

// Feature: 長期記憶通知
//
//	Scenario: 通知文字與回覆來源（go-agent-switch-notify: Memory notification parity）
//	  Given 一個進行中的主聊天
//	  When 新增與更新各通知一次
//	  Then agent 收到「新增長期記憶：內容」與「更新長期記憶：內容」，且沒有送到 Telegram
func Test_Brain_NotifyMemory_TextAndSilence(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.queueReply("ok", "plain")
	_ = fixture.brain.Handle(t.Context(), message("hi"))
	sentBefore := len(fixture.messenger.operations())

	fixture.brain.NotifyMemoryAdded(t.Context(), "喜歡簡短回覆", memory.Scope{})
	fixture.brain.NotifyMemoryUpdated(t.Context(), "改成詳細", memory.Scope{})

	prompts := strings.Join(fixture.backend.snapshotPrompts(), "\n")
	if !strings.Contains(prompts, "新增長期記憶：喜歡簡短回覆") || !strings.Contains(prompts, "更新長期記憶：改成詳細") {
		t.Fatalf("prompts = %q", prompts)
	}
	if got := len(fixture.messenger.operations()); got != sentBefore {
		t.Fatalf("telegram operations went from %d to %d", sentBefore, got)
	}
}
