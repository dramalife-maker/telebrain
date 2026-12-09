package brain_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/agent"
	"telebrain/domain/memory"
)

const (
	summaryRequestMarker = "[telebrain-session-summary]"
	memoryListPrefix     = "以下是使用者長期記憶的標題索引（全域與本聊天）。標題就是規則時直接遵守；需要細節時用 memory_get 讀內容、memory_search 搜尋。\n"
	summaryInjection     = "以下是先前對話的延續摘要，請接續：\n"
)

func text(value string) *string { return &value }

func chatScope(threadID string) memory.Scope {
	scope := memory.Scope{ChatID: text("1001")}
	if threadID != "" {
		scope.ThreadID = text(threadID)
	}
	return scope
}

// answerSummary makes the fake agent answer a summary request by streaming summaryText.
func (fixture *fixture) answerSummary(summaryText string) {
	fixture.backend.script = func(_ context.Context, active *fakeSession, prompt string) error {
		if strings.HasPrefix(prompt, summaryRequestMarker) && active.options.OnEvent != nil {
			active.options.OnEvent(agent.Event{Kind: agent.EventText, Text: summaryText})
		}
		return nil
	}
}

func (fixture *fixture) storedSummary(t *testing.T, threadID *string) string {
	t.Helper()
	record, err := fixture.sessions.Get(t.Context(), "1001", threadID)
	if err != nil || record == nil {
		t.Fatalf("no session record: %v", err)
	}
	if record.Summary == nil {
		return ""
	}
	return *record.Summary
}

// Feature: 新 session 的記憶注入
//
//	Scenario: 主聊天的新 session 依序收到開場說明、可見記憶、使用者訊息（go-commands-memory: Session context injection parity）
//	  Given 一筆全域記憶、一筆主聊天記憶、一筆話題 12 的記憶
//	  When 使用者在主聊天送出第一則訊息
//	  Then agent 依序收到開場說明、含前兩筆（全域標示）而不含話題 12 的記憶清單、帶前綴的訊息
func Test_Brain_Handle_InjectsVisibleMemoriesAfterBriefing(t *testing.T) {
	fixture := newFixture(t, nil)
	_, _ = fixture.memories.Insert(t.Context(), memory.Memory{Content: "全域規則", Scope: memory.Scope{}}, time.Now())
	_, _ = fixture.memories.Insert(t.Context(), memory.Memory{Content: "主聊天的事", Scope: chatScope("")}, time.Now())
	_, _ = fixture.memories.Insert(t.Context(), memory.Memory{Content: "話題 12 的事", Scope: chatScope("12")}, time.Now())

	_ = fixture.brain.Handle(t.Context(), message("ping"))

	prompts := fixture.backend.snapshotPrompts()
	wantList := memoryListPrefix + "[未分類]\nM-1 [全域] 全域規則\nM-2 主聊天的事"
	if len(prompts) != 3 || !strings.Contains(prompts[0], "你是 telebrain 的協調者") || prompts[1] != wantList || prompts[2] != "[chat_id=1001 thread=]\nping" {
		t.Fatalf("prompts = %q", prompts)
	}
}

// Feature: 新 session 的記憶注入
//
//	Scenario: 沒有可見記憶、話題與 General（有 home 時）都不送記憶清單（go-commands-memory: Session context injection parity）
//	  Given 只有話題 12 的記憶；另一個實例設定 home 為話題 42 並有 (1001, 42) 的記憶
//	  When 使用者在主聊天、話題 11 送訊息；在有 home 的實例於 home 與 General 各送一則
//	  Then 主聊天只收到開場說明；話題 11 只收到訊息；home 收到開場說明與記憶；General 什麼都沒收到
//
// spectra-scenario: explicit-long-term-memory / New main-chat session does not receive another thread's memory
// spectra-scenario: explicit-long-term-memory / Task topics skip memory injection
// spectra-scenario: explicit-long-term-memory / Configured home receives injection; General on group_id does not
func Test_Brain_Handle_SkipsMemoryList_Table(t *testing.T) {
	t.Run("nothing visible and a topic", func(t *testing.T) {
		fixture := newFixture(t, nil)
		_, _ = fixture.memories.Insert(t.Context(), memory.Memory{Content: "話題 12 的事", Scope: chatScope("12")}, time.Now())
		topic := "11"

		_ = fixture.brain.Handle(t.Context(), message("ping"))
		_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))

		prompts := fixture.backend.snapshotPrompts()
		if len(prompts) != 3 || strings.Contains(strings.Join(prompts, "\n"), memoryListPrefix) {
			t.Fatalf("prompts = %q", prompts)
		}
	})
	t.Run("home topic gets the list and General does not", func(t *testing.T) {
		home := "42"
		fixture := newFixture(t, func(options *brainOptions) {
			homeThread := int64(42)
			options.HomeThreadID = &homeThread
		})
		_, _ = fixture.memories.Insert(t.Context(), memory.Memory{Content: "home 的事", Scope: chatScope(home)}, time.Now())

		_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &home))
		_ = fixture.brain.Handle(t.Context(), message("ping"))

		sessions := fixture.backend.sessions
		homePrompts := strings.Join(promptsOf(fixture, 0), "\n")
		generalPrompts := strings.Join(promptsOf(fixture, 1), "\n")
		if len(sessions) != 2 || !strings.Contains(homePrompts, memoryListPrefix+"[未分類]\nM-1 home 的事") || strings.Contains(generalPrompts, memoryListPrefix) {
			t.Fatalf("home %q, General %q", homePrompts, generalPrompts)
		}
	})
}

// Feature: 重置前的摘要
//
//	Scenario: /reset 先摘要、存起來，再立即開新 session 並依序注入（go-commands-memory: Reset summary parity）
//	  Given 主聊天 session 聊過一則，agent 以「上次在談報價」回應摘要請求，另有一筆全域記憶
//	  When 呼叫 Reload，再送下一則訊息
//	  Then 回「助理 session 已重載。」；舊 session 最後收到摘要請求並被關閉、摘要存入；新 session 立刻收到開場說明、記憶清單、延續摘要，下一則訊息接在後面且沒有再開 session；摘要沒有送給使用者
func Test_Brain_Reload_SummarizesAndInjectsIntoNewSession(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.answerSummary("上次在談報價")
	_, _ = fixture.memories.Insert(t.Context(), memory.Memory{Content: "全域規則", Scope: memory.Scope{}}, time.Now())
	_ = fixture.brain.Handle(t.Context(), message("ping"))
	operationsBefore := len(fixture.messenger.operations())

	reply := fixture.brain.Reload(t.Context(), "1001", nil)
	immediate := promptsOf(fixture, 1)
	_ = fixture.brain.Handle(t.Context(), message("ping again"))

	if reply != "助理 session 已重載。" {
		t.Fatalf("reply = %q", reply)
	}
	old := promptsOf(fixture, 0)
	if !strings.HasPrefix(old[len(old)-1], summaryRequestMarker) || !fixture.backend.sessions[0].closed {
		t.Fatalf("old session: prompts %q closed %v", old, fixture.backend.sessions[0].closed)
	}
	if got := fixture.storedSummary(t, nil); got != "上次在談報價" {
		t.Fatalf("stored summary = %q", got)
	}
	if len(immediate) != 3 || !strings.Contains(immediate[0], "你是 telebrain 的協調者") || !strings.HasPrefix(immediate[1], memoryListPrefix) ||
		immediate[2] != summaryInjection+"上次在談報價" {
		t.Fatalf("new session after the reload = %q", immediate)
	}
	if fixture.backend.opened != 2 || len(promptsOf(fixture, 1)) != 4 || !strings.HasSuffix(promptsOf(fixture, 1)[3], "ping again") {
		t.Fatalf("opened %d, new session prompts %q", fixture.backend.opened, promptsOf(fixture, 1))
	}
	for _, operation := range fixture.messenger.operations()[operationsBefore:] {
		if strings.Contains(operation.text, "上次在談報價") || strings.Contains(operation.text, "摘要") {
			t.Fatalf("the summary reached the user: %+v", operation)
		}
	}
}

// Feature: 重置前的摘要
//
//	Scenario: 摘要失敗或空白時保留舊摘要並照常重載（go-commands-memory: Reset summary parity）
//	  Given 已存「舊摘要」的主聊天 session
//	  When agent 對摘要請求回錯誤、或只回空白，呼叫 Reload
//	  Then 回「助理 session 已重載。」、舊 session 被關閉、儲存的摘要仍是「舊摘要」，新 session 收到「舊摘要」
func Test_Brain_Reload_KeepsPreviousSummary_Table(t *testing.T) {
	tests := []struct {
		name   string
		script func(ctx context.Context, active *fakeSession, prompt string) error
	}{
		{name: "summary turn errors", script: func(_ context.Context, _ *fakeSession, prompt string) error {
			if strings.HasPrefix(prompt, summaryRequestMarker) {
				return errors.New("summary failed")
			}
			return nil
		}},
		{name: "summary is blank", script: func(_ context.Context, active *fakeSession, prompt string) error {
			if strings.HasPrefix(prompt, summaryRequestMarker) {
				active.options.OnEvent(agent.Event{Kind: agent.EventText, Text: "  \n "})
			}
			return nil
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture(t, nil)
			_ = fixture.brain.Handle(t.Context(), message("ping"))
			_ = fixture.sessions.SetSummary(t.Context(), "1001", nil, "舊摘要", time.Now())
			fixture.backend.script = testCase.script

			reply := fixture.brain.Reload(t.Context(), "1001", nil)

			if reply != "助理 session 已重載。" || !fixture.backend.sessions[0].closed || fixture.storedSummary(t, nil) != "舊摘要" {
				t.Fatalf("reply %q, closed %v, summary %q", reply, fixture.backend.sessions[0].closed, fixture.storedSummary(t, nil))
			}
			if got := promptsOf(fixture, 1); len(got) < 2 || got[len(got)-1] != summaryInjection+"舊摘要" {
				t.Fatalf("new session prompts = %q", got)
			}
		})
	}
}

// Feature: 重置前的摘要
//
//	Scenario: 摘要回合排入的 send_message 回覆被丟棄（go-commands-memory: Reset summary parity）
//	  Given agent 在摘要回合除了回覆摘要，還用 send_message 排入「洩漏的摘要」
//	  When 呼叫 Reload，再送一則 agent 只會串流回覆的訊息
//	  Then 使用者收到串流回覆而不是「洩漏的摘要」
func Test_Brain_Reload_DropsRelayFromSummaryTurn(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.backend.script = func(_ context.Context, active *fakeSession, prompt string) error {
		switch {
		case strings.HasPrefix(prompt, summaryRequestMarker):
			active.options.OnEvent(agent.Event{Kind: agent.EventText, Text: "摘要本文"})
			fixture.relay.Put("1001", nil, "洩漏的摘要", "plain")
		case strings.Contains(prompt, "next"):
			active.options.OnEvent(agent.Event{Kind: agent.EventText, Text: "串流回覆"})
		}
		return nil
	}
	_ = fixture.brain.Handle(t.Context(), message("ping"))

	fixture.brain.Reload(t.Context(), "1001", nil)
	_ = fixture.brain.Handle(t.Context(), message("next"))

	operations := fixture.messenger.operations()
	last := operations[len(operations)-1]
	if last.kind != "edit" || last.text != "串流回覆" {
		t.Fatalf("operations = %+v", operations)
	}
	for _, operation := range operations {
		if strings.Contains(operation.text, "洩漏的摘要") {
			t.Fatalf("the summary turn's reply reached the user: %+v", operation)
		}
	}
}

// Feature: 重置前的摘要
//
//	Scenario: 只有主聊天做摘要；設定 home 時只有 home（go-commands-memory: Reset summary parity）
//	  Given 話題 11 的 session；另一個實例設定 home 為話題 42，home 與 General 各有 session
//	  When 重載這些 session
//	  Then 話題 11 沒收到摘要請求、沒有摘要；home 收到摘要請求並存下摘要；General 沒收到摘要請求
func Test_Brain_Reload_SummarizesOnlyMainChat(t *testing.T) {
	t.Run("topic without a home", func(t *testing.T) {
		fixture := newFixture(t, nil)
		fixture.answerSummary("不該出現")
		topic := "11"
		_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))

		reply := fixture.brain.Reload(t.Context(), "1001", &topic)

		if reply != "助理 session 已重載。" || strings.Contains(strings.Join(fixture.backend.snapshotPrompts(), "\n"), summaryRequestMarker) {
			t.Fatalf("reply %q, prompts %q", reply, fixture.backend.snapshotPrompts())
		}
		if got := fixture.storedSummary(t, &topic); got != "" {
			t.Fatalf("topic summary = %q", got)
		}
	})
	t.Run("home thread only", func(t *testing.T) {
		home := "42"
		fixture := newFixture(t, func(options *brainOptions) {
			homeThread := int64(42)
			options.HomeThreadID = &homeThread
		})
		fixture.answerSummary("home 的摘要")
		_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &home))
		_ = fixture.brain.Handle(t.Context(), message("ping"))

		fixture.brain.Reload(t.Context(), "1001", &home)
		fixture.brain.Reload(t.Context(), "1001", nil)

		if !strings.Contains(strings.Join(promptsOf(fixture, 0), "\n"), summaryRequestMarker) ||
			strings.Contains(strings.Join(promptsOf(fixture, 1), "\n"), summaryRequestMarker) {
			t.Fatalf("home prompts %q, General prompts %q", promptsOf(fixture, 0), promptsOf(fixture, 1))
		}
		if fixture.storedSummary(t, &home) != "home 的摘要" || fixture.storedSummary(t, nil) != "" {
			t.Fatalf("summaries: home %q, General %q", fixture.storedSummary(t, &home), fixture.storedSummary(t, nil))
		}
	})
}

// Feature: 重置
//
//	Scenario: 沒有 session 時直接開新的；進行中的回合被取消後才重載（go-commands-memory: Slash command parity）
//	  Given 一個沒有 session 的對話；另一個回合卡住直到被取消的對話
//	  When 呼叫 Reload
//	  Then 前者直接開新 session 並回重載文字；後者先收到取消、卡住的回合結束後才關閉舊 session 並開新的
func Test_Brain_Reload_NoSession_AndBusyTurn(t *testing.T) {
	t.Run("no session yet", func(t *testing.T) {
		fixture := newFixture(t, nil)

		reply := fixture.brain.Reload(t.Context(), "1001", nil)

		if reply != "助理 session 已重載。" || fixture.backend.opened != 1 {
			t.Fatalf("reply %q, opened %d", reply, fixture.backend.opened)
		}
	})
	t.Run("busy turn", func(t *testing.T) {
		fixture := newFixture(t, nil)
		running, release := make(chan struct{}), make(chan struct{})
		var once sync.Once
		fixture.backend.onCancel = func() { once.Do(func() { close(release) }) }
		fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
			if strings.Contains(prompt, "slow") {
				close(running)
				<-release
			}
			return nil
		}
		done := make(chan struct{})
		go func() {
			_ = fixture.brain.Handle(t.Context(), message("slow"))
			close(done)
		}()
		<-running

		reply := fixture.brain.Reload(t.Context(), "1001", nil)
		<-done

		if reply != "助理 session 已重載。" || !fixture.backend.sessions[0].closed || fixture.backend.opened != 2 {
			t.Fatalf("reply %q, first closed %v, opened %d", reply, fixture.backend.sessions[0].closed, fixture.backend.opened)
		}
	})
}

// Feature: 新 session 的 session 紀錄
//
//	Scenario: 重載後 session 紀錄指向新 session 並保留摘要（go-commands-memory: Session context injection parity）
//	  Given 已存摘要的主聊天紀錄
//	  When 呼叫 Reload
//	  Then 紀錄的 ACP session id 換成新的，摘要仍在
func Test_Brain_Reload_UpdatesRecordKeepingSummary(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.answerSummary("新摘要")
	_ = fixture.brain.Handle(t.Context(), message("ping"))
	before, _ := fixture.sessions.Get(t.Context(), "1001", nil)

	fixture.brain.Reload(t.Context(), "1001", nil)

	after, _ := fixture.sessions.Get(t.Context(), "1001", nil)
	if after.AgentSessionID == before.AgentSessionID || after.Summary == nil || *after.Summary != "新摘要" {
		t.Fatalf("before %+v after %+v", before, after)
	}
}

// Feature: 新 session 的記憶標題索引
//
//	Scenario: 依標籤分組；有標題只送標題與有效期，沒標題送全文，過期不送
//	  Given 兩筆 ProjectX（一筆有有效期與長內容）、一筆「部門」、一筆無標籤無標題、一筆全域無標籤有標題、一筆過期
//	  When 使用者在主聊天送出第一則訊息
//	  Then 注入內容依標籤字典序分組、[未分類] 最後、組內依編號；有標題的不含內容；沒標題的是全文；過期的不在其中
//
// spectra-scenario: explicit-long-term-memory / Titled memories are injected as titles only
// spectra-scenario: explicit-long-term-memory / Untitled memories are injected in full
// spectra-scenario: explicit-long-term-memory / New main-chat session is injected with global and own-scope memories
func Test_Brain_Handle_InjectsTitleIndex(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.now = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	untitled := "稱呼我老闆，回覆用繁體中文並保持簡短，必要時先問清楚再動手，不要自己猜測我的意思"
	for _, stored := range []memory.Memory{
		{Content: untitled, Scope: chatScope("")},
		{Content: "週五 18:00 部署，部署前凍結 main", Scope: chatScope(""), Title: "ProjectX v2.3 部署時間", Tag: "ProjectX", ExpiresAt: "2026-12-12"},
		{Content: "週報交給主管", Title: "週報每週五交"},
		{Content: "例會在三樓", Scope: chatScope(""), Title: "部門例會地點", Tag: "部門"},
		{Content: "https://test.invalid", Scope: chatScope(""), Title: "ProjectX 測試環境網址", Tag: "ProjectX"},
		{Content: "過期的事", Scope: chatScope(""), Title: "舊的部署時間", Tag: "ProjectX", ExpiresAt: "2026-12-04"},
	} {
		_, _ = fixture.memories.Insert(t.Context(), stored, time.Now())
	}

	_ = fixture.brain.Handle(t.Context(), message("ping"))

	prompts := fixture.backend.snapshotPrompts()
	want := memoryListPrefix + "[ProjectX]\nM-2 ProjectX v2.3 部署時間（到 2026-12-12）\nM-5 ProjectX 測試環境網址\n" +
		"[部門]\nM-4 部門例會地點\n[未分類]\nM-1 " + untitled + "\nM-3 [全域] 週報每週五交"
	if len(prompts) != 3 || prompts[1] != want {
		t.Fatalf("injection = %q, want %q", prompts, want)
	}
}

// Feature: 新 session 的記憶標題索引
//
//	Scenario: 可見的記憶全部過期時不送注入
//	  Given 唯一可見的記憶昨天到期
//	  When 開新的主聊天 session
//	  Then 只收到開場說明與訊息
//
// spectra-scenario: explicit-long-term-memory / Expired memories are not injected
func Test_Brain_Handle_SkipsIndex_AllExpired(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.now = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	_, _ = fixture.memories.Insert(t.Context(), memory.Memory{Content: "過期的事", Scope: chatScope(""), ExpiresAt: "2026-12-04"}, time.Now())

	_ = fixture.brain.Handle(t.Context(), message("ping"))

	prompts := fixture.backend.snapshotPrompts()
	if len(prompts) != 2 || strings.Contains(strings.Join(prompts, "\n"), "過期的事") {
		t.Fatalf("prompts = %q", prompts)
	}
}
