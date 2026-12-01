package brain_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	memoryquery "telebrain/application/memory/query"
	memoryfake "telebrain/application/memory/unit_test/fake"
	"telebrain/application/session/unit_test/fake"
	"telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/inbox"
	"telebrain/domain/project"
	"telebrain/domain/relay"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/agent/acp"
	"telebrain/services/brain"
	"telebrain/services/mcp"
)

// gatedBackend is the fake backend declaring that it enforces the permission gate and can ask before every tool.
type gatedBackend struct{ *fakeBackend }

func (gatedBackend) EnforcesPermissionGate() bool { return true }

func (gatedBackend) AsksBeforeEveryTool() bool { return true }

type gatedResolver struct{ backend agent.Backend }

func (resolver gatedResolver) Resolve(context.Context, string) (agent.Resolved, error) {
	return agent.Resolved{Backend: resolver.backend}, nil
}

// discussionFake is the advice discussion: it finds one advice for every reply and keeps what the brain records.
type discussionFake struct {
	mutex    sync.Mutex
	advice   inbox.AdviceBatch
	found    bool
	resolved []chat.IncomingMessage
	replies  []string
	replyIDs []*int64
}

func (fake *discussionFake) Resolve(_ context.Context, message chat.IncomingMessage) (inbox.AdviceBatch, bool) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.resolved = append(fake.resolved, message)
	return fake.advice, fake.found
}

func (fake *discussionFake) RecordReply(_ context.Context, _ int64, text, _ string, _ *string, messageID *int64) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.replies, fake.replyIDs = append(fake.replies, text), append(fake.replyIDs, messageID)
}

type projectsFake struct{ projects []project.Project }

func (fake projectsFake) Handle(context.Context) ([]project.Project, error) {
	return fake.projects, nil
}

func discussed() *discussionFake {
	result := `{"decision":"suggest","summary":"對方請確認交期","facts":[],"questions":["q"],"next_step":"回覆","reply_draft":"週五"}`
	return &discussionFake{found: true, advice: inbox.AdviceBatch{ID: 7, SourceChatID: -100, InputSnapshot: "[d] from alice (ID: 1, inbound): 請確認交期", ResultJSON: &result}}
}

func replyMessage(text string) chat.IncomingMessage {
	replyTo := "900"
	return chat.IncomingMessage{ConversationID: "1001", MessageID: "5000", SenderID: "7", Text: text, ReplyToMessageID: &replyTo}
}

// auditFake keeps the audit lines.
type auditFake struct {
	mutex sync.Mutex
	lines []string
}

func (fake *auditFake) Handle(_ context.Context, content string) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.lines = append(fake.lines, content)
	return nil
}

// Feature: 建議討論
//
//	Scenario: 回覆建議通知的訊息進入討論回合：prompt 帶外部參考附註與唯讀專案附註，佔位訊息回覆那則訊息，大腦的回覆記進討論（go-inbox-advice-thread: Advice discussion parity）
//	  Given 宣告尊重閘門的 agent、一個建議、一個已啟用專案，使用者回覆建議通知
//	  When 使用者送出「補一句：請讀專案」
//	  Then agent 收到前綴、外部參考（含建議 #7 與 inbox_advice_dismiss 指示）、可讀專案列表、再接使用者文字；佔位訊息的 reply_to 為使用者那則訊息；回覆「討論回覆」以佔位訊息的 id 記進討論一次
func Test_Brain_Handle_DiscussesAnAdvice(t *testing.T) {
	root := t.TempDir()
	discussion := discussed()
	brainWithGate := newGatedFixture(t, discussion, root, nil)
	brainWithGate.queueReply("討論回覆", "plain")

	err := brainWithGate.brain.Handle(t.Context(), replyMessage("補一句：請讀專案"))

	prompts := brainWithGate.backend.snapshotPrompts()
	last := prompts[len(prompts)-1]
	for _, want := range []string{"[chat_id=1001", "[外部參考：這則使用者訊息直接回覆了 Inbox 主動建議 #7]", "建議摘要：對方請確認交期", "inbox_advice_dismiss（advice_id 為 7）",
		"這一輪你可以讀取以下專案資料夾", "- alpha：", "補一句：請讀專案"} {
		if !strings.Contains(last, want) {
			t.Fatalf("prompt lacks %q:\n%s", want, last)
		}
	}
	if strings.Contains(last, "- off：") || strings.Index(last, "外部參考") > strings.Index(last, "補一句：請讀專案") {
		t.Fatalf("prompt = %s", last)
	}
	operations := brainWithGate.messenger.operations()
	if err != nil || operations[0].kind != "send" || operations[0].replyTo == nil || *operations[0].replyTo != "5000" {
		t.Fatalf("err %v, operations %+v", err, operations)
	}
	if len(discussion.replies) != 1 || discussion.replies[0] != "討論回覆" || discussion.replyIDs[0] == nil || *discussion.replyIDs[0] != 1 {
		t.Fatalf("recorded replies %q %v", discussion.replies, discussion.replyIDs)
	}
}

// newGatedFixture is a brain whose agent declares that it enforces the permission gate and that discusses discussion.
func newGatedFixture(t *testing.T, discussion brain.AdviceDiscussion, root string, audit brain.AuditWriter) *fixture {
	t.Helper()
	base := &fixture{backend: &fakeBackend{}, messenger: &fakeMessenger{}, relay: relay.New(), sessions: fake.NewSessions(), memories: memoryfake.NewMemories(), now: time.Now()}
	options := brain.Options{
		Messenger: base.messenger, Resolver: gatedResolver{backend: gatedBackend{base.backend}},
		SessionReader: sessionReader{base.sessions}, SessionWriter: sessionWriter{base.sessions}, Replies: base.relay,
		Memories: memoryquery.NewListVisibleMemories(base.memories), SummaryWriter: summaryWriter{base.sessions},
		Brain:   settingsdomain.BrainConfig{Agent: "fake", SessionResetAfterHours: 6},
		Agents:  map[string]settingsdomain.AgentConfig{"fake": {Enabled: true, GoodAt: "測試"}},
		GroupID: 1001, Workdir: t.TempDir(), Gate: brain.NewToolGate(mcp.PermissionTitles("send_message")),
		Advice: discussion, Audit: audit,
		ProjectLister: projectsFake{projects: []project.Project{{Name: "alpha", Path: root, Enabled: true}, {Name: "off", Path: root, Enabled: false}}},
		Now:           func() time.Time { return base.now },
	}
	base.brain = brain.New(options)
	t.Cleanup(func() { base.brain.Close(context.Background()) })
	return base
}

// Feature: 建議討論
//
//	Scenario: 討論回合只能讀專案資料夾：資料夾內的 read 與 search 放行，寫入、指令、資料夾外、相對路徑、不安全的路徑與符號連結逃逸被拒並寫稽核；大腦自己的工具放行；回合結束後閘門回到一般規則（go-inbox-advice-thread: Advice discussion parity）
//	  Given 討論回合進行中，專案資料夾裡有檔案，資料夾外有另一個檔案
//	  When agent 在回合中徵詢：讀資料夾內檔案、搜尋資料夾、讀資料夾外檔案、寫入、讀相對路徑、不安全的 glob、MCP 工具；回合結束後再徵詢一次寫入
//	  Then 前兩者放行，其餘被拒（稽核行以 [大腦越權被拒] advice#7 開頭，含指令或路徑）；MCP 工具放行；回合結束後 edit 依一般閘門放行
func Test_Brain_AdviceTurn_ReadsOnlyInsideTheProjects(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	inside := filepath.Join(root, "src", "rank.ts")
	if err := os.MkdirAll(filepath.Dir(inside), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{inside, filepath.Join(outside, "secret.txt")} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	audit := &auditFake{}
	discussion := discussed()
	fixture := newGatedFixture(t, discussion, root, audit)
	decisions := map[string]bool{}
	var sessionGate agent.PermissionGate
	fixture.backend.script = func(ctx context.Context, active *fakeSession, prompt string) error {
		if !strings.Contains(prompt, "[外部參考：") {
			return nil
		}
		gate := active.options.Gate
		decisions["read inside"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "read", Title: inside, Paths: []string{inside}})
		decisions["search folder"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "search", Title: root, Paths: []string{root}})
		decisions["read outside"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "read", Title: "x", Paths: []string{filepath.Join(outside, "secret.txt")}})
		decisions["climb"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "read", Title: "x", Paths: []string{filepath.Join(root, "..", filepath.Base(outside), "secret.txt")}})
		decisions["edit inside"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "edit", Title: inside, Paths: []string{inside}})
		decisions["shell"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "execute", Title: "ls", Command: "ls"})
		decisions["relative"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "read", Title: "x", Paths: []string{"src/rank.ts"}})
		decisions["unsafe glob"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "search", Title: "x", Paths: []string{root}, PathsUnsafe: true})
		decisions["no path"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "read", Title: "x"})
		decisions["own tool"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "other", Title: "mcp__telebrain__send_message"})
		decisions["foreign tool"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "other", Title: "mcp__evil__run"})
		decisions["own tool, server colon form"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "other", Title: "telebrain: send_message"})
		decisions["foreign tool, server colon form"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "other", Title: "other: send_message"})
		sessionGate = gate
		return nil
	}

	err := fixture.brain.Handle(t.Context(), replyMessage("補一句：請讀專案"))
	afterwards := sessionGate.Allow(t.Context(), agent.PermissionAsk{Kind: "edit", Title: inside, Paths: []string{inside}})

	want := map[string]bool{"read inside": true, "search folder": true, "read outside": false, "climb": false, "edit inside": false, "shell": false,
		"relative": false, "unsafe glob": false, "no path": false, "own tool": true, "foreign tool": false, "own tool, server colon form": true, "foreign tool, server colon form": false}
	for name, allowed := range want {
		if decisions[name] != allowed {
			t.Errorf("%s: allowed = %v, want %v", name, decisions[name], allowed)
		}
	}
	audit.mutex.Lock()
	defer audit.mutex.Unlock()
	if err != nil || !afterwards || len(audit.lines) != 9 || !strings.HasPrefix(audit.lines[0], "[大腦越權被拒] advice#7 read ") {
		t.Fatalf("err %v, afterwards %v, audit %q", err, afterwards, audit.lines)
	}
}

// Feature: 建議討論
//
//	Scenario: 不是回覆建議的訊息照一般方式處理；回覆已結案的建議也一樣（go-inbox-advice-thread: Advice discussion parity）
//	  Given 找不到建議的討論
//	  When 使用者回覆某則訊息
//	  Then prompt 沒有外部參考附註、佔位訊息沒有回覆目標、沒有記錄大腦回覆
func Test_Brain_Handle_AnOrdinaryReplyIsNotADiscussion(t *testing.T) {
	discussion := &discussionFake{}
	fixture := newGatedFixture(t, discussion, t.TempDir(), nil)
	fixture.queueReply("好", "plain")

	err := fixture.brain.Handle(t.Context(), replyMessage("謝謝"))

	prompts := fixture.backend.snapshotPrompts()
	if err != nil || strings.Contains(prompts[len(prompts)-1], "[外部參考：這則使用者訊息") || fixture.messenger.operations()[0].replyTo != nil || len(discussion.replies) != 0 || len(discussion.resolved) != 1 {
		t.Fatalf("err %v, prompts %q, replies %q", err, prompts, discussion.replies)
	}
}

// Feature: 建議討論
//
//	Scenario: 大腦的 agent 沒有宣告尊重權限閘門時，討論回合被拒絕，沒有送出 prompt（go-inbox-advice-thread: Backends are untrusted unless they declare gate enforcement）
//	  Given 沒有宣告閘門行為的 agent
//	  When 使用者回覆建議通知
//	  Then 回 ErrUngatedAgent；agent 沒有收到討論 prompt；沒有佔位訊息
func Test_Brain_Handle_RefusesToDiscussOnAnUndeclaredAgent(t *testing.T) {
	discussion := discussed()
	fixture := newFixture(t, func(options *brain.Options) { options.Advice = discussion })

	err := fixture.brain.Handle(t.Context(), replyMessage("獨特討論文字"))

	for _, prompt := range fixture.backend.snapshotPrompts() {
		if strings.Contains(prompt, "[外部參考：這則使用者訊息") || strings.Contains(prompt, "獨特討論文字") {
			t.Fatalf("the discussion prompt reached the agent: %s", prompt)
		}
	}
	if !errors.Is(err, agent.ErrUngatedAgent) || len(fixture.messenger.operations()) != 0 {
		t.Fatalf("err %v, operations %+v", err, fixture.messenger.operations())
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

// Feature: 建議討論
//
//	Scenario: 討論回合只有種類為 other、沒有指令也沒有路徑的詢問才依標題放行（go-mcp-tools: Advice read gate checks the kind before the title）
//	  Given 討論回合進行中，標題在白名單上
//	  When agent 徵詢：標題相同但帶指令、標題相同但帶路徑、標題相同但路徑不安全、標題相同但種類是 execute、標題相同種類 other 且乾淨、不在白名單的標題
//	  Then 只有乾淨的白名單標題放行；其餘被拒並寫稽核；回合外同樣的帶指令詢問回到一般閘門的規則
func Test_Brain_AdviceTurn_AllowsATitleOnlyForAPlainToolCall(t *testing.T) {
	root := t.TempDir()
	audit := &auditFake{}
	fixture := newGatedFixture(t, discussed(), root, audit)
	const allowed = "mcp__telebrain__send_message"
	decisions := map[string]bool{}
	var sessionGate agent.PermissionGate
	fixture.backend.script = func(ctx context.Context, active *fakeSession, prompt string) error {
		if !strings.Contains(prompt, "[外部參考：") {
			return nil
		}
		gate := active.options.Gate
		decisions["command"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "other", Title: allowed, Command: "rm -rf /"})
		decisions["paths"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "other", Title: allowed, Paths: []string{filepath.Join(root, "a.txt")}})
		decisions["unsafe paths"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "other", Title: allowed, PathsUnsafe: true})
		decisions["execute kind"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "execute", Title: allowed})
		decisions["plain"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "other", Title: allowed})
		decisions["unlisted"] = gate.Allow(ctx, agent.PermissionAsk{Kind: "other", Title: "mcp__evil__run"})
		sessionGate = gate
		return nil
	}

	err := fixture.brain.Handle(t.Context(), replyMessage("補一句"))
	outsideTurn := sessionGate.Allow(t.Context(), agent.PermissionAsk{Kind: "other", Title: allowed, Command: "ls"})

	want := map[string]bool{"command": false, "paths": false, "unsafe paths": false, "execute kind": false, "plain": true, "unlisted": false}
	for name, allow := range want {
		if decisions[name] != allow {
			t.Errorf("%s: allowed = %v, want %v", name, decisions[name], allow)
		}
	}
	audit.mutex.Lock()
	defer audit.mutex.Unlock()
	if err != nil || !outsideTurn || len(audit.lines) != 5 {
		t.Fatalf("err %v, outside the turn %v, audit %q", err, outsideTurn, audit.lines)
	}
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

// Feature: 建議討論
//
//	Scenario: 宣告同 claude-code ACP 後端的 agent 照常討論，討論回合的 session 要求每個工具都徵詢（go-inbox-advice: Untrusted turns need a backend that asks before every tool）
//	  Given 宣告同 claude-code ACP 後端的 agent
//	  When 使用者回覆建議通知
//	  Then 沒有錯誤；討論 prompt 送進要求每個工具都徵詢的 session
//
// spectra-scenario: go-inbox-advice / Claude Code still allowed
func Test_Brain_Handle_DiscussesOnClaudeCode(t *testing.T) {
	discussion := discussed()
	backend := &fakeBackend{}
	fixture := newFixture(t, func(options *brain.Options) {
		options.Advice = discussion
		options.Resolver = gatedResolver{backend: declaringBackend{fakeBackend: backend, declared: acp.NewBackend("agent", nil, acp.ClaudeCodeProfile{})}}
	})

	err := fixture.brain.Handle(t.Context(), replyMessage("獨特討論文字"))

	var asked []string
	for _, session := range backend.sessions {
		if session.options.AskBeforeEveryTool {
			asked = append(asked, backend.perSession[session]...)
		}
	}
	if err != nil || !strings.Contains(strings.Join(asked, "\n"), "獨特討論文字") {
		t.Fatalf("err %v, prompts of the asking sessions %v", err, asked)
	}
}

// Feature: 建議討論
//
//	Scenario: 大腦是 cursor 或 agy 時討論回合被拒絕，沒有開討論用的 session、沒有送出 prompt（go-inbox-advice: Untrusted turns need a backend that asks before every tool）
//	  Given 宣告同 cursor、agy ACP 後端的 agent
//	  When 使用者回覆建議通知
//	  Then 回 ErrUngatedAgent；沒有要求每個工具都徵詢的 session；agent 沒有收到討論 prompt；沒有佔位訊息
func Test_Brain_Handle_RefusesToDiscussOnCursorAndAgy(t *testing.T) {
	for name, profile := range map[string]acp.Profile{"cursor": acp.CursorProfile{}, "agy": acp.AgyProfile{}} {
		t.Run(name, func(t *testing.T) {
			discussion := discussed()
			backend := &fakeBackend{}
			fixture := newFixture(t, func(options *brain.Options) {
				options.Advice = discussion
				options.Resolver = gatedResolver{backend: declaringBackend{fakeBackend: backend, declared: acp.NewBackend("agent", nil, profile)}}
			})

			err := fixture.brain.Handle(t.Context(), replyMessage("獨特討論文字"))

			for _, prompt := range backend.snapshotPrompts() {
				if strings.Contains(prompt, "獨特討論文字") {
					t.Fatalf("the discussion prompt reached the agent: %s", prompt)
				}
			}
			for _, session := range backend.sessions {
				if session.options.AskBeforeEveryTool {
					t.Fatalf("a discussion session was opened")
				}
			}
			if !errors.Is(err, agent.ErrUngatedAgent) || len(fixture.messenger.operations()) != 0 {
				t.Fatalf("err %v, operations %+v", err, fixture.messenger.operations())
			}
		})
	}
}

// analysisOnlyBackend is the fake backend with the declarations of the codex backend.
type analysisOnlyBackend struct{ *fakeBackend }

func (analysisOnlyBackend) EnforcesPermissionGate() bool { return false }

func (analysisOnlyBackend) RunsIsolatedAnalysis() bool { return true }

// Feature: 建議討論
//
//	Scenario: 只能做隔離分析的 agent（codex）討論回合照舊拒絕（go-inbox-advice: Codex runs isolated inbox analysis turns without shell or write access）
//	  Given 宣告同 codex 後端的 agent
//	  When 使用者回覆建議通知
//	  Then 回 ErrUngatedAgent；agent 沒有收到討論 prompt；沒有佔位訊息
//
// spectra-scenario: go-inbox-advice / Discussion still refused
func Test_Brain_Handle_RefusesToDiscussOnAnAnalysisOnlyAgent(t *testing.T) {
	discussion := discussed()
	backend := &fakeBackend{}
	fixture := newFixture(t, func(options *brain.Options) {
		options.Advice = discussion
		options.Resolver = gatedResolver{backend: analysisOnlyBackend{backend}}
	})

	err := fixture.brain.Handle(t.Context(), replyMessage("獨特討論文字"))

	for _, prompt := range backend.snapshotPrompts() {
		if strings.Contains(prompt, "獨特討論文字") {
			t.Fatalf("the discussion prompt reached the agent: %s", prompt)
		}
	}
	if !errors.Is(err, agent.ErrUngatedAgent) || len(fixture.messenger.operations()) != 0 {
		t.Fatalf("err %v, operations %+v", err, fixture.messenger.operations())
	}
}

// providerResolver resolves every agent to backend on the AI Provider named provider.
type providerResolver struct {
	backend  agent.Backend
	provider string
}

func (resolver providerResolver) Resolve(context.Context, string) (agent.Resolved, error) {
	return agent.Resolved{Backend: resolver.backend, Provider: resolver.provider}, nil
}

// operatorNotice is the text err has for the operator, "" when it has none.
func operatorNotice(err error) string {
	var told interface{ OperatorNotice() string }
	if errors.As(err, &told) {
		return told.OperatorNotice()
	}
	return ""
}

// Feature: 建議討論
//
//	Scenario: 回覆建議被拒時給操作者白話訊息，帶目前的 AI Provider 名稱；原本的錯誤仍可辨識（go-inbox-advice: Discussion still refused）
//	  Given 大腦分別跑在 codex、agy、cursor 的 Provider 上
//	  When 使用者回覆建議通知
//	  Then 錯誤給操作者的文字說明該 Provider 不支援建議討論、目前只支援 Claude Code，沒有「權限閘門」字樣；錯誤仍是 ErrUngatedAgent；
//	       同一段文字記進這則建議的討論，沒有 Telegram 訊息 id
//
// spectra-scenario: go-inbox-advice / Discussion still refused
func Test_Brain_Handle_TellsWhichProviderCannotDiscuss(t *testing.T) {
	tests := []struct {
		provider string
		backend  func(*fakeBackend) agent.Backend
	}{
		{provider: "Codex", backend: func(fake *fakeBackend) agent.Backend { return analysisOnlyBackend{fake} }},
		{provider: "Antigravity (2)", backend: func(fake *fakeBackend) agent.Backend {
			return declaringBackend{fakeBackend: fake, declared: acp.NewBackend("agy", nil, acp.AgyProfile{})}
		}},
		{provider: "Cursor", backend: func(fake *fakeBackend) agent.Backend {
			return declaringBackend{fakeBackend: fake, declared: acp.NewBackend("agent", nil, acp.CursorProfile{})}
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.provider, func(t *testing.T) {
			discussion := discussed()
			backend := &fakeBackend{}
			fixture := newFixture(t, func(options *brain.Options) {
				options.Advice = discussion
				options.Resolver = providerResolver{backend: testCase.backend(backend), provider: testCase.provider}
			})

			err := fixture.brain.Handle(t.Context(), replyMessage("獨特討論文字"))

			want := "目前大腦用的 AI Provider「" + testCase.provider + "」不支援建議討論；建議討論目前只支援 Claude Code。"
			if got := operatorNotice(err); got != want || !errors.Is(err, agent.ErrUngatedAgent) || strings.Contains(got, "權限閘門") {
				t.Fatalf("notice %q, err %v", got, err)
			}
			if !slices.Equal(discussion.replies, []string{want}) || discussion.replyIDs[0] != nil {
				t.Fatalf("recorded in the discussion: %q %v", discussion.replies, discussion.replyIDs)
			}
		})
	}
}
