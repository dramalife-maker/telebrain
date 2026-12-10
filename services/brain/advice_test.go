package brain_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/agent"
	"telebrain/domain/agenthome"
	"telebrain/domain/chat"
	"telebrain/domain/inbox"
	"telebrain/domain/memory"
	"telebrain/domain/relay"
	"telebrain/domain/session"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/agent/acp"
	"telebrain/services/brain"
)

// discussionFake is the advice discussion: it finds the advice that the message it replies to names, and keeps the
// session records and the replies the brain records.
type discussionFake struct {
	mutex    sync.Mutex
	advice   map[string]inbox.AdviceBatch
	resolved []chat.IncomingMessage
	replies  map[int64][]string
	replyIDs []*int64
	sessions map[int64]inbox.AdviceSession
	saved    []inbox.AdviceSession
	saveErr  error
	// findErr makes every Find fail with it.
	findErr error
	// results are the followup results recorded per advice.
	results map[int64][]string
}

func (fake *discussionFake) Find(_ context.Context, adviceID int64) (inbox.AdviceBatch, bool, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if fake.findErr != nil {
		return inbox.AdviceBatch{}, false, fake.findErr
	}
	for _, advice := range fake.advice {
		if advice.ID == adviceID {
			return advice, true, nil
		}
	}
	return inbox.AdviceBatch{}, false, nil
}

func (fake *discussionFake) RecordFollowup(_ context.Context, advice inbox.AdviceBatch, text string) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if fake.results == nil {
		fake.results = map[int64][]string{}
	}
	fake.results[advice.ID] = append(fake.results[advice.ID], text)
}

func (fake *discussionFake) resultsOf(adviceID int64) []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return append([]string(nil), fake.results[adviceID]...)
}

func (fake *discussionFake) Resolve(_ context.Context, message chat.IncomingMessage) (inbox.AdviceBatch, bool) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.resolved = append(fake.resolved, message)
	advice, found := fake.advice[*message.ReplyToMessageID]
	return advice, found
}

func (fake *discussionFake) RecordReply(_ context.Context, adviceID int64, text, _ string, _ *string, messageID *int64) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if fake.replies == nil {
		fake.replies = map[int64][]string{}
	}
	fake.replies[adviceID], fake.replyIDs = append(fake.replies[adviceID], text), append(fake.replyIDs, messageID)
}

func (fake *discussionFake) LoadSession(_ context.Context, adviceID int64) (inbox.AdviceSession, bool, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	stored, found := fake.sessions[adviceID]
	return stored, found, nil
}

func (fake *discussionFake) SaveSession(_ context.Context, adviceID int64, stored inbox.AdviceSession) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if fake.saveErr != nil {
		return fake.saveErr
	}
	if fake.sessions == nil {
		fake.sessions = map[int64]inbox.AdviceSession{}
	}
	fake.sessions[adviceID] = stored
	fake.saved = append(fake.saved, stored)
	return nil
}

func (fake *discussionFake) forget(adviceID int64) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	delete(fake.sessions, adviceID)
}

func (fake *discussionFake) repliesOf(adviceID int64) []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return append([]string(nil), fake.replies[adviceID]...)
}

func (fake *discussionFake) sessionOf(adviceID int64) (inbox.AdviceSession, bool) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	stored, found := fake.sessions[adviceID]
	return stored, found
}

// replyTo is the message id of the notice of the advice with id; replyMessage(…) replies to the notice of advice 7.
func replyTo(id int64) string { return string(rune('0'+id)) + "00" }

// discussed is a discussion of the advice with the given ids; each one is found by replying to its replyTo(id).
func discussed(ids ...int64) *discussionFake {
	if len(ids) == 0 {
		ids = []int64{7}
	}
	result := `{"decision":"suggest","summary":"對方請確認交期","facts":[],"questions":["q"],"next_step":"回覆","reply_draft":"週五"}`
	fake := &discussionFake{advice: map[string]inbox.AdviceBatch{}}
	for _, id := range ids {
		fake.advice[replyTo(id)] = inbox.AdviceBatch{ID: id, SourceChatID: -100, InputSnapshot: "[d] from alice (ID: 1, inbound): 請確認交期", ResultJSON: &result}
	}
	return fake
}

func replyMessage(text string) chat.IncomingMessage { return replyMessageTo(7, text) }

func replyMessageTo(adviceID int64, text string) chat.IncomingMessage {
	notice := replyTo(adviceID)
	return chat.IncomingMessage{ConversationID: "1001", MessageID: "5000", SenderID: "7", Text: text, ReplyToMessageID: &notice}
}

// discussionFixture is a brain that discusses discussion.
func discussionFixture(t *testing.T, discussion brain.AdviceDiscussion) *fixture {
	t.Helper()
	return newFixture(t, func(options *brain.Options) { options.Advice = discussion })
}

// adviceReplies makes the fake agent queue "答覆 <advice id>" the way send_message does, under the thread id of the
// message tag.
func (fixture *fixture) adviceReplies() {
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		for _, id := range []int64{7, 8} {
			if thread := relay.AdviceThread(id); strings.Contains(prompt, "thread="+thread+"]") {
				fixture.relay.Put("1001", &thread, "答覆 "+string(rune('0'+id)), "plain")
			}
		}
		return nil
	}
}

// Feature: 建議討論的工作目錄
//
//	Scenario: 建議討論 session 開在大腦 agent 的家（advice-discussion-session: Advice sessions start without home context）
//	  Given 大腦 agent test 編號 7、沒有自訂家
//	  When 建議 7 的第一個回合開 session
//	  Then 工作目錄是 <資料庫資料夾>\agents\7
//
// spectra-scenario: advice-discussion-session / Advice session works in the agent home
// spectra-scenario: agent-session-home / Default home
func Test_Brain_Discussion_RunsInTheAgentHome(t *testing.T) {
	data := t.TempDir()
	agents := map[string]settingsdomain.AgentConfig{"test": homeAgent(7, "")}
	fixture := newFixture(t, func(options *brain.Options) {
		options.Advice, options.Brain.Agent, options.Agents = discussed(), "test", agents
		options.Home = brain.AgentHomes(agenthome.Homes{DatabasePath: filepath.Join(data, "telebrain.db")}, agents)
	})
	fixture.adviceReplies()

	if err := fixture.brain.Handle(t.Context(), replyMessage("怎麼回")); err != nil {
		t.Fatal(err)
	}

	if cwd, want := fixture.cwdOf(0), filepath.Join(data, "agents", "7"); cwd != want {
		t.Fatalf("cwd %q, want %q", cwd, want)
	}
}

// Feature: 建議討論
//
//	Scenario: 控制台送出的訊息進該則建議的專屬 session，不進主對話的 session（advice-discussion-session: Each advice discussion has its own brain session）
//	  Given 建議 A-7 已送出，沒有任何主對話 session
//	  When 使用者回覆建議通知「補一句」
//	  Then 專屬 session 收到前綴（thread 為 advice-7）、外部參考與使用者文字，不帶專案讀取附註；佔位訊息回覆那則訊息；回覆記進討論一次；主對話沒有 session 紀錄
//
// spectra-scenario: advice-discussion-session / Console message goes to the advice session
// spectra-scenario: thread-scoped-sessions / Advice reply bypasses the home session
func Test_Brain_Handle_DiscussesAnAdviceInItsOwnSession(t *testing.T) {
	discussion := discussed()
	fixture := discussionFixture(t, discussion)
	fixture.adviceReplies()

	err := fixture.brain.Handle(t.Context(), replyMessage("補一句：請讀專案"))

	prompts := fixture.backend.snapshotPrompts()
	if len(prompts) != 1 {
		t.Fatalf("the agent received %d prompts: %q", len(prompts), prompts)
	}
	for _, want := range []string{"[chat_id=1001 thread=advice-7]", "[外部參考：這則使用者訊息直接回覆了 Inbox 主動建議 A-7]", "建議摘要：對方請確認交期", "inbox_advice_dismiss（advice_id 為 A-7）", "inbox_advice_propose（advice_id 為 A-7", "補一句：請讀專案"} {
		if !strings.Contains(prompts[0], want) {
			t.Fatalf("prompt lacks %q:\n%s", want, prompts[0])
		}
	}
	if strings.Contains(prompts[0], "專案資料夾") || strings.Index(prompts[0], "外部參考") > strings.Index(prompts[0], "補一句：請讀專案") {
		t.Fatalf("prompt = %s", prompts[0])
	}
	operations := fixture.messenger.operations()
	if err != nil || operations[0].kind != "send" || operations[0].replyTo == nil || *operations[0].replyTo != "5000" {
		t.Fatalf("err %v, operations %+v", err, operations)
	}
	replies := discussion.repliesOf(7)
	if len(replies) != 1 || replies[0] != "答覆 7" || discussion.replyIDs[0] == nil || *discussion.replyIDs[0] != 1 {
		t.Fatalf("recorded replies %q %v", replies, discussion.replyIDs)
	}
	if record, getErr := fixture.sessions.Get(t.Context(), "1001", nil); getErr != nil || record != nil {
		t.Fatalf("the home conversation has a session record %+v (%v)", record, getErr)
	}
}

// Feature: 建議討論
//
//	Scenario: 每輪結束保存 agent 與 session id 並關閉 agent 行程；下一輪以紀錄的 session id 恢復，上下文接續（advice-discussion-session: Advice sessions resume across turns and restarts）
//	  Given 建議 A-7 的第一輪結束
//	  When 使用者再回覆一次
//	  Then 第一輪的 session 已關閉、紀錄為 fake 與 acp-1；第二輪恢復 acp-1，沒有再開新 session；第二輪結束後同樣關閉並保存
//
// spectra-scenario: advice-discussion-session / Second turn resumes
// spectra-scenario: advice-discussion-session / No idle process after the turn
// spectra-scenario: advice-discussion-session / Telegram reply goes to the advice session
func Test_Brain_Discussion_ResumesTheRecordedSessionAndClosesAfterEachTurn(t *testing.T) {
	discussion := discussed()
	fixture := discussionFixture(t, discussion)
	fixture.adviceReplies()

	firstErr := fixture.brain.Handle(t.Context(), replyMessage("第一句"))
	afterFirst, _ := discussion.sessionOf(7)
	firstClosed := fixture.backend.sessions[0].closed
	secondErr := fixture.brain.Handle(t.Context(), replyMessage("第二句"))

	backend := fixture.backend
	if firstErr != nil || secondErr != nil || afterFirst != (inbox.AdviceSession{Agent: "fake", SessionID: "acp-1"}) || !firstClosed {
		t.Fatalf("errors %v %v, record after the first turn %+v, first closed %v", firstErr, secondErr, afterFirst, firstClosed)
	}
	if backend.opened != 1 || len(backend.resumed) != 1 || backend.resumed[0] != "acp-1" || len(backend.sessions) != 2 || !backend.sessions[1].closed {
		t.Fatalf("opened %d, resumed %v, sessions %d", backend.opened, backend.resumed, len(backend.sessions))
	}
	if second := backend.perSession[backend.sessions[1]]; len(second) != 1 || !strings.Contains(second[0], "第二句") {
		t.Fatalf("prompts of the resumed session: %q", second)
	}
}

// Feature: 建議討論
//
//	Scenario: 紀錄的 agent 已不是啟用中的 agent 時，用設定的大腦 agent 開新 session 並覆寫紀錄（advice-discussion-session: Advice sessions resume across turns and restarts）
//	  Given 建議 A-7 的紀錄寫 cursor／old-1，cursor 不在啟用的 agent 裡，大腦 agent 是 fake
//	  When 使用者回覆
//	  Then 沒有恢復 old-1，開了新 session；紀錄改為 fake 與新 session id
//
// spectra-scenario: advice-discussion-session / Disabled recorded agent
func Test_Brain_Discussion_ReplacesARecordOfADisabledAgent(t *testing.T) {
	discussion := discussed()
	discussion.sessions = map[int64]inbox.AdviceSession{7: {Agent: "cursor", SessionID: "old-1"}}
	fixture := newFixture(t, func(options *brain.Options) {
		options.Advice = discussion
		options.Agents["cursor"] = settingsdomain.AgentConfig{Enabled: false}
	})

	err := fixture.brain.Handle(t.Context(), replyMessage("補一句"))

	stored, _ := discussion.sessionOf(7)
	if err != nil || len(fixture.backend.resumed) != 0 || fixture.backend.opened != 1 || stored != (inbox.AdviceSession{Agent: "fake", SessionID: "acp-1"}) {
		t.Fatalf("err %v, resumed %v, opened %d, record %+v, resolved agents %v", err, fixture.backend.resumed, fixture.backend.opened, stored, fixture.resolver.names)
	}
}

// Feature: 建議討論
//
//	Scenario: 恢復失敗時改開新 session 並覆寫紀錄（advice-discussion-session: Advice sessions resume across turns and restarts）
//	  Given 建議 A-7 的紀錄寫 fake／old-1，恢復會失敗
//	  When 使用者回覆
//	  Then 試過恢復 old-1，開了新 session 並收到討論 prompt；紀錄改為新 session id
func Test_Brain_Discussion_OpensANewSessionWhenResumingFails(t *testing.T) {
	discussion := discussed()
	discussion.sessions = map[int64]inbox.AdviceSession{7: {Agent: "fake", SessionID: "old-1"}}
	fixture := discussionFixture(t, discussion)
	fixture.backend.resumeErr = errors.New("session gone")

	err := fixture.brain.Handle(t.Context(), replyMessage("補一句"))

	stored, _ := discussion.sessionOf(7)
	if err != nil || len(fixture.backend.resumed) != 1 || fixture.backend.opened != 1 || stored.SessionID != "acp-1" {
		t.Fatalf("err %v, resumed %v, opened %d, record %+v", err, fixture.backend.resumed, fixture.backend.opened, stored)
	}
	if prompts := fixture.backend.snapshotPrompts(); len(prompts) != 1 || !strings.Contains(prompts[0], "補一句") {
		t.Fatalf("prompts %q", prompts)
	}
}

// Feature: 建議討論
//
//	Scenario: 寫入 session 紀錄失敗只記 log，回答照常送出（advice-discussion-session: Advice sessions resume across turns and restarts）
//	  Given 儲存紀錄會失敗
//	  When 使用者回覆
//	  Then 沒有錯誤，回覆記進討論，session 仍關閉
func Test_Brain_Discussion_AFailedRecordWriteDoesNotLoseTheAnswer(t *testing.T) {
	discussion := discussed()
	discussion.saveErr = errors.New("database is locked")
	fixture := discussionFixture(t, discussion)
	fixture.adviceReplies()

	err := fixture.brain.Handle(t.Context(), replyMessage("補一句"))

	if replies := discussion.repliesOf(7); err != nil || len(replies) != 1 || replies[0] != "答覆 7" || !fixture.backend.sessions[0].closed {
		t.Fatalf("err %v, replies %q", err, replies)
	}
}

// Feature: 建議討論
//
//	Scenario: 專屬 session 開新時不帶主對話的 briefing、memories、摘要與 system prompt（advice-discussion-session: Advice sessions start without home context）
//	  Given 主對話有長期記憶、延續摘要與 system prompt 的紀錄，且主對話的 session 已開過
//	  When 建議 A-7 的第一輪開新 session
//	  Then 專屬 session 只收到一則 prompt（外部參考加使用者文字），沒有記憶、摘要、system prompt，工作目錄為大腦工作目錄
//
// spectra-scenario: advice-discussion-session / New session gets no memories
func Test_Brain_Discussion_NewSessionStartsWithoutHomeContext(t *testing.T) {
	discussion := discussed()
	fixture := discussionFixture(t, discussion)
	prompt, summary := "主對話 system prompt", "主對話延續摘要"
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", SystemPrompt: &prompt, Summary: &summary}, time.Now())
	_, _ = fixture.memories.Insert(t.Context(), memory.Memory{Content: "全域規則", Scope: memory.Scope{}}, time.Now())
	if err := fixture.brain.Handle(t.Context(), message("先開主對話")); err != nil {
		t.Fatal(err)
	}
	home := fixture.backend.sessions[0]

	err := fixture.brain.Handle(t.Context(), replyMessage("補一句"))

	dedicated := fixture.backend.sessions[1]
	seen := fixture.backend.perSession[dedicated]
	if err != nil || len(seen) != 1 || !strings.Contains(seen[0], "補一句") {
		t.Fatalf("err %v, prompts of the advice session: %q", err, seen)
	}
	for _, unwanted := range []string{prompt, summary, "長期記憶", "延續摘要", "全域規則"} {
		if strings.Contains(seen[0], unwanted) {
			t.Fatalf("the advice session received %q:\n%s", unwanted, seen[0])
		}
	}
	if !strings.Contains(strings.Join(fixture.backend.perSession[home], "\n"), "全域規則") || dedicated.options.Cwd != home.options.Cwd {
		t.Fatalf("home prompts %q, cwd advice %q home %q", fixture.backend.perSession[home], dedicated.options.Cwd, home.options.Cwd)
	}
}

// Feature: 建議討論
//
//	Scenario: 專屬 session 以未綁專案的主對話 session 相同的方式開啟：同樣的 gate、MCP、啟動參數，不要求每個工具都徵詢（advice-discussion-session: Advice sessions have the permissions of the home conversation）
//	  Given 主對話的 session 已開過
//	  When 建議 A-7 的專屬 session 開啟
//	  Then 工作目錄、gate、MCP 伺服器、模式、AskBeforeEveryTool 都與主對話 session 相同（gate 是同一個物件，沒有被包起來）
//
// spectra-scenario: advice-discussion-session / Discussion can edit a file
func Test_Brain_Discussion_SessionIsOpenedLikeTheHomeSession(t *testing.T) {
	fixture := discussionFixture(t, discussed())
	if err := fixture.brain.Handle(t.Context(), message("先開主對話")); err != nil {
		t.Fatal(err)
	}

	err := fixture.brain.Handle(t.Context(), replyMessage("補一句"))

	home, dedicated := fixture.backend.sessions[0].options, fixture.backend.sessions[1].options
	if err != nil || dedicated.Gate != home.Gate || dedicated.Gate == nil || dedicated.AskBeforeEveryTool || home.AskBeforeEveryTool ||
		dedicated.Cwd != home.Cwd || dedicated.Mode != home.Mode || len(dedicated.MCPServers) != len(home.MCPServers) || dedicated.MCPServers[0] != home.MCPServers[0] {
		t.Fatalf("err %v\nhome %+v\nadvice %+v", err, home, dedicated)
	}
	ask := agent.PermissionAsk{Kind: "edit", Title: "a.go", Paths: []string{"a.go"}}
	if dedicated.Gate.Allow(t.Context(), ask) != home.Gate.Allow(t.Context(), ask) {
		t.Fatal("the gates decide differently")
	}
}

// Feature: 建議討論
//
//	Scenario: 不是回覆建議的訊息照一般方式處理；回覆已結案的建議也一樣（go-inbox-advice-thread: Advice discussion parity）
//	  Given 找不到建議的討論
//	  When 使用者回覆某則訊息
//	  Then 在主對話 session 回答、prompt 沒有外部參考附註、佔位訊息沒有回覆目標、沒有記錄大腦回覆
func Test_Brain_Handle_AnOrdinaryReplyIsNotADiscussion(t *testing.T) {
	discussion := &discussionFake{advice: map[string]inbox.AdviceBatch{}}
	fixture := discussionFixture(t, discussion)
	fixture.queueReply("好", "plain")

	err := fixture.brain.Handle(t.Context(), replyMessage("謝謝"))

	prompts := fixture.backend.snapshotPrompts()
	if err != nil || strings.Contains(prompts[len(prompts)-1], "[外部參考：這則使用者訊息") || fixture.messenger.operations()[0].replyTo != nil || len(discussion.replies) != 0 || len(discussion.resolved) != 1 {
		t.Fatalf("err %v, prompts %q, replies %v", err, prompts, discussion.replies)
	}
	if record, getErr := fixture.sessions.Get(t.Context(), "1001", nil); getErr != nil || record == nil {
		t.Fatalf("the home conversation has no session record (%v)", getErr)
	}
}

// gatedAs resolves every agent to backend.
type gatedAs struct{ backend agent.Backend }

func (resolver gatedAs) Resolve(context.Context, string) (agent.Resolved, error) {
	return agent.Resolved{Backend: resolver.backend}, nil
}

// declaringBackend is the fake backend with the declarations of a real ACP backend.
type declaringBackend struct {
	*fakeBackend
	declared *acp.Backend
}

func (backend declaringBackend) EnforcesPermissionGate() bool {
	return backend.declared.EnforcesPermissionGate()
}

func (backend declaringBackend) AsksBeforeEveryTool() bool {
	return backend.declared.AsksBeforeEveryTool()
}

// analysisOnlyBackend is the fake backend with the declarations of the codex backend.
type analysisOnlyBackend struct{ *fakeBackend }

func (analysisOnlyBackend) EnforcesPermissionGate() bool { return false }

func (analysisOnlyBackend) RunsIsolatedAnalysis() bool { return true }

// Feature: 建議討論
//
//	Scenario: 任何 agent 都能討論：cursor、agy、codex 與 claude-code 的後端都照常回答，不回 gated-agent 錯誤，session 的啟動參數與主對話相同（advice-discussion-session: Advice sessions have the permissions of the home conversation）
//	  Given 宣告同 cursor、agy、claude-code 的 ACP 後端與 codex 後端的 agent
//	  When 使用者回覆建議通知
//	  Then 沒有錯誤；專屬 session 收到討論 prompt、沒有要求每個工具都徵詢；回覆記進討論
//
// spectra-scenario: advice-discussion-session / Cursor can discuss
// spectra-scenario: go-inbox-advice / Codex discussion runs like the home session
func Test_Brain_Discussion_EveryAgentKindCanDiscuss(t *testing.T) {
	backends := map[string]func(*fakeBackend) agent.Backend{
		"cursor": func(fake *fakeBackend) agent.Backend {
			return declaringBackend{fakeBackend: fake, declared: acp.NewBackend("agent", nil, acp.CursorProfile{})}
		},
		"agy": func(fake *fakeBackend) agent.Backend {
			return declaringBackend{fakeBackend: fake, declared: acp.NewBackend("agy", nil, acp.AgyProfile{})}
		},
		"claude-code": func(fake *fakeBackend) agent.Backend {
			return declaringBackend{fakeBackend: fake, declared: acp.NewBackend("agent", nil, acp.ClaudeCodeProfile{})}
		},
		"codex": func(fake *fakeBackend) agent.Backend { return analysisOnlyBackend{fake} },
	}
	for name, wrap := range backends {
		t.Run(name, func(t *testing.T) {
			discussion := discussed()
			backend := &fakeBackend{}
			fixture := newFixture(t, func(options *brain.Options) {
				options.Advice = discussion
				options.Resolver = gatedAs{backend: wrap(backend)}
			})
			backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
				if thread := relay.AdviceThread(7); strings.Contains(prompt, "thread="+thread+"]") {
					fixture.relay.Put("1001", &thread, "答覆 7", "plain")
				}
				return nil
			}

			err := fixture.brain.Handle(t.Context(), replyMessage("獨特討論文字"))

			if err != nil || len(backend.sessions) != 1 || backend.sessions[0].options.AskBeforeEveryTool || !strings.Contains(strings.Join(backend.snapshotPrompts(), "\n"), "獨特討論文字") {
				t.Fatalf("err %v, sessions %d", err, len(backend.sessions))
			}
			if replies := discussion.repliesOf(7); len(replies) != 1 || replies[0] != "答覆 7" {
				t.Fatalf("recorded replies %q", replies)
			}
		})
	}
}

// Feature: 建議討論
//
//	Scenario: 開不起來專屬 session 時，錯誤記在該則討論並回傳，不影響主對話（advice-discussion-session: Advice sessions resume across turns and restarts）
//	  Given 後端打不開 session
//	  When 使用者回覆建議通知
//	  Then 回傳錯誤；討論多一則「助理出錯」；沒有佔位訊息；沒有紀錄
func Test_Brain_Discussion_AnOpenFailureIsRecordedInTheDiscussion(t *testing.T) {
	discussion := discussed()
	fixture := discussionFixture(t, discussion)
	fixture.backend.openErr = errors.New("agent binary missing")

	err := fixture.brain.Handle(t.Context(), replyMessage("補一句"))

	replies := discussion.repliesOf(7)
	if err == nil || len(replies) != 1 || !strings.Contains(replies[0], "agent binary missing") || len(fixture.messenger.operations()) != 0 {
		t.Fatalf("err %v, replies %q, operations %+v", err, replies, fixture.messenger.operations())
	}
	if _, found := discussion.sessionOf(7); found || fixture.brain.AdviceBusy(7) {
		t.Fatalf("record found %v, busy %v", found, fixture.brain.AdviceBusy(7))
	}
}

// Feature: 建議討論
//
//	Scenario: Busy 回報這個對話的 session 是否正在回答訊息（go-inbox-advice-thread: Advice discussion parity）
//	  Given 一個 session，agent 在回合中被卡住
//	  When 回合進行中與結束後查詢
//	  Then 進行中為 true，結束後為 false；沒有 session 的對話為 false
func Test_Brain_Busy(t *testing.T) {
	fixture := newFixture(t, nil)
	entered, release := make(chan struct{}), make(chan struct{})
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if strings.HasSuffix(prompt, "\nhi") {
			close(entered)
			<-release
		}
		return nil
	}
	none := fixture.brain.Busy("1001", nil)
	done := make(chan struct{})
	go func() {
		_ = fixture.brain.Handle(t.Context(), message("hi"))
		close(done)
	}()
	<-entered
	during := fixture.brain.Busy("1001", nil)
	close(release)
	<-done
	after := fixture.brain.Busy("1001", nil)

	if none || !during || after {
		t.Fatalf("busy: none %v, during %v, after %v", none, during, after)
	}
}

// Feature: 重開建議討論 session
//
//	Scenario: 紀錄清掉後，下一則討論開新 session，不接續舊的（inbox-advice-thread: Reset an advice discussion session from the panel）
//	  Given 建議 A-7 已經回答過一則，有 session 紀錄
//	  When 閒置時清掉紀錄，再送「更新摘要」
//	  Then 清除有執行；第二則開了新 session，沒有任何 resume，紀錄換成新的 id
//
// spectra-scenario: inbox-advice-thread / Reset then talk
func Test_Brain_Discussion_OpensANewSessionAfterAReset(t *testing.T) {
	discussion := discussed()
	fixture := discussionFixture(t, discussion)
	fixture.adviceReplies()
	firstErr := fixture.brain.Handle(t.Context(), replyMessage("怎麼回"))
	first, _ := discussion.sessionOf(7)

	idle, resetErr := fixture.brain.WhileAdviceIdle(7, func() error {
		discussion.forget(7)
		return nil
	})
	secondErr := fixture.brain.Handle(t.Context(), replyMessage("更新摘要"))

	second, found := discussion.sessionOf(7)
	if firstErr != nil || !idle || resetErr != nil || secondErr != nil || !found || second.SessionID == first.SessionID {
		t.Fatalf("errors %v %v %v, idle %v, sessions %+v then %+v", firstErr, resetErr, secondErr, idle, first, second)
	}
	if fixture.backend.opened != 2 || len(fixture.backend.resumed) != 0 {
		t.Fatalf("opened %d sessions, resumed %v", fixture.backend.opened, fixture.backend.resumed)
	}
}

// Feature: 建議討論的工具範圍
//
//	Scenario: 建議 session 用專屬的 MCP 連線，回合結束即撤銷；主對話不受影響
//	  Given 大腦可取得討論用的 MCP 連線
//	  When 先開主對話，再回覆一則建議
//	  Then 主對話用原連線；建議 session 用討論 token；回合結束時 session 已關閉才撤銷
//
// spectra-scenario: inbox-advice-thread / Discussion session does not see memory writes
func Test_Brain_Discussion_UsesItsOwnMCPServers(t *testing.T) {
	discussion := discussed()
	var begun, ended int
	var fixture *fixture
	closedAtEnd := false
	fixture = newFixture(t, func(options *brain.Options) {
		options.Advice = discussion
		options.AdviceMCPServers = func(int64) ([]agent.MCPServer, func()) {
			begun++
			return []agent.MCPServer{{Name: "telebrain", URL: "http://127.0.0.1:1/mcp", Token: "discussion"}}, func() {
				ended++
				closedAtEnd = fixture.backend.sessions[1].closed
			}
		}
	})
	if err := fixture.brain.Handle(t.Context(), message("先開主對話")); err != nil {
		t.Fatal(err)
	}

	err := fixture.brain.Handle(t.Context(), replyMessage("補一句"))

	if err != nil || len(fixture.backend.sessions) != 2 {
		t.Fatalf("handle: %v, sessions %d", err, len(fixture.backend.sessions))
	}
	home, dedicated := fixture.backend.sessions[0].options.MCPServers, fixture.backend.sessions[1].options.MCPServers
	if len(home) != 1 || home[0].Token != "t" || len(dedicated) != 1 || dedicated[0].Token != "discussion" || begun != 1 || ended != 1 || !closedAtEnd {
		t.Fatalf("home %+v, advice %+v, begun %d ended %d closed %v", home, dedicated, begun, ended, closedAtEnd)
	}
}
