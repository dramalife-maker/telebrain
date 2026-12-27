package brain_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	memoryquery "telebrain/application/memory/query"
	memoryfake "telebrain/application/memory/unit_test/fake"
	"telebrain/application/session/unit_test/fake"
	"telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/hometopic"
	"telebrain/domain/relay"
	"telebrain/domain/session"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/brain"
)

// fakeSession is an agent session whose turns call script.
type fakeSession struct {
	id      string
	backend *fakeBackend
	options agent.OpenOptions
	closed  bool
	// pendingID becomes the session id once the first turn has run.
	pendingID string
}

func (fake *fakeSession) ID() string {
	fake.backend.mutex.Lock()
	defer fake.backend.mutex.Unlock()
	return fake.id
}

func (fake *fakeSession) Prompt(ctx context.Context, text string) (agent.Finished, error) {
	fake.backend.mutex.Lock()
	fake.backend.prompts = append(fake.backend.prompts, text)
	fake.backend.kinds = append(fake.backend.kinds, agent.RunKindOf(ctx))
	if fake.backend.perSession == nil {
		fake.backend.perSession = map[*fakeSession][]string{}
	}
	fake.backend.perSession[fake] = append(fake.backend.perSession[fake], text)
	if fake.pendingID != "" {
		fake.id, fake.pendingID = fake.pendingID, ""
	}
	script := fake.backend.script
	fake.backend.mutex.Unlock()
	if script != nil {
		if err := script(ctx, fake, text); err != nil {
			return agent.Finished{}, err
		}
	}
	return agent.Finished{StopReason: "end_turn"}, nil
}

func (fake *fakeSession) Cancel(context.Context) error {
	fake.backend.mutex.Lock()
	onCancel := fake.backend.onCancel
	fake.backend.mutex.Unlock()
	if onCancel != nil {
		onCancel()
	}
	return nil
}

func (fake *fakeSession) Close(context.Context) error {
	fake.backend.mutex.Lock()
	defer fake.backend.mutex.Unlock()
	fake.closed = true
	return nil
}

// fakeBackend opens fakeSessions and records what the brain asks of it.
type fakeBackend struct {
	mutex   sync.Mutex
	prompts []string
	// kinds are the run kinds of the contexts of prompts, in the same order.
	kinds    []agent.RunKind
	opened   int
	resumed  []string
	sessions []*fakeSession
	script   func(ctx context.Context, session *fakeSession, text string) error
	onCancel func()
	// perSession holds the prompts of each session.
	perSession map[*fakeSession][]string
	// lateID makes new sessions start without an id and take this one after their first turn.
	lateID string
	// resumeErr makes every Resume fail with it.
	resumeErr error
	// openErr makes every Open fail with it.
	openErr error
	// images holds the images of every turn that carried some.
	images [][]string
}

func (backend *fakeBackend) Open(_ context.Context, options agent.OpenOptions) (agent.Session, error) {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	if backend.openErr != nil {
		return nil, backend.openErr
	}
	backend.opened++
	opened := &fakeSession{id: "acp-" + string(rune('0'+backend.opened)), backend: backend, options: options}
	if backend.lateID != "" {
		opened.id, opened.pendingID = "", backend.lateID
	}
	backend.sessions = append(backend.sessions, opened)
	return opened, nil
}

func (backend *fakeBackend) Resume(_ context.Context, id string, options agent.OpenOptions) (agent.Session, error) {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	backend.resumed = append(backend.resumed, id)
	if backend.resumeErr != nil {
		return nil, backend.resumeErr
	}
	resumed := &fakeSession{id: id, backend: backend, options: options}
	backend.sessions = append(backend.sessions, resumed)
	return resumed, nil
}

func (backend *fakeBackend) snapshotKinds() []agent.RunKind {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	return append([]agent.RunKind(nil), backend.kinds...)
}

func (backend *fakeBackend) snapshotPrompts() []string {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	return append([]string(nil), backend.prompts...)
}

type fixedResolver struct {
	mutex   sync.Mutex
	backend *fakeBackend
	names   []string
}

func (resolver *fixedResolver) Resolve(_ context.Context, name string) (agent.Resolved, error) {
	resolver.mutex.Lock()
	defer resolver.mutex.Unlock()
	resolver.names = append(resolver.names, name)
	return agent.Resolved{Backend: resolver.backend}, nil
}

// operation is one call the brain made to the messenger.
type operation struct {
	kind      string
	chatID    string
	messageID string
	text      string
	format    chat.Format
	threadID  *string
	replyTo   *string
	// topic is the home topic a sent message is marked with.
	topic hometopic.Kind
}

type fakeMessenger struct {
	mutex sync.Mutex
	log   []operation
	next  int
	// failSends makes the next that many Sends fail.
	failSends int
}

func (messenger *fakeMessenger) MaxMessageLength() int { return 4096 }

func (messenger *fakeMessenger) Send(ctx context.Context, request chat.SendRequest) (string, error) {
	messenger.mutex.Lock()
	defer messenger.mutex.Unlock()
	if messenger.failSends > 0 {
		messenger.failSends--
		return "", errors.New("send failed")
	}
	messenger.next++
	id := string(rune('0' + messenger.next))
	messenger.log = append(messenger.log, operation{kind: "send", chatID: request.ChatID, messageID: id, text: request.Text, format: request.Format, threadID: request.ThreadID, replyTo: request.ReplyToMessageID, topic: hometopic.Of(ctx)})
	return id, nil
}

func (messenger *fakeMessenger) Edit(_ context.Context, chatID, messageID, text string, format chat.Format) error {
	messenger.mutex.Lock()
	defer messenger.mutex.Unlock()
	messenger.log = append(messenger.log, operation{kind: "edit", chatID: chatID, messageID: messageID, text: text, format: format})
	return nil
}

func (messenger *fakeMessenger) Delete(_ context.Context, chatID, messageID string) error {
	messenger.mutex.Lock()
	defer messenger.mutex.Unlock()
	messenger.log = append(messenger.log, operation{kind: "delete", chatID: chatID, messageID: messageID})
	return nil
}

func (messenger *fakeMessenger) operations() []operation {
	messenger.mutex.Lock()
	defer messenger.mutex.Unlock()
	return append([]operation(nil), messenger.log...)
}

type sessionWriter struct{ repository *fake.Sessions }

func (writer sessionWriter) Handle(ctx context.Context, record session.Record) error {
	return writer.repository.Upsert(ctx, record, time.Now())
}

type summaryWriter struct{ repository *fake.Sessions }

func (writer summaryWriter) Handle(ctx context.Context, chatID string, threadID *string, summary string) error {
	return writer.repository.SetSummary(ctx, chatID, threadID, summary, time.Now())
}

type sessionReader struct{ repository *fake.Sessions }

func (reader sessionReader) Handle(ctx context.Context, chatID string, threadID *string) (*session.Record, error) {
	return reader.repository.Get(ctx, chatID, threadID)
}

type fixture struct {
	brain     *brain.Brain
	backend   *fakeBackend
	resolver  *fixedResolver
	messenger *fakeMessenger
	relay     *relay.Relay
	sessions  *fake.Sessions
	memories  *memoryfake.Memories
	now       time.Time
}

// fixedHome gives every agent the folder home.
func fixedHome(home string) func(string) (string, error) {
	return func(string) (string, error) { return home, nil }
}

func newFixture(t *testing.T, mutate func(*brain.Options)) *fixture {
	t.Helper()
	result := &fixture{
		backend: &fakeBackend{}, messenger: &fakeMessenger{}, relay: relay.New(), sessions: fake.NewSessions(), memories: memoryfake.NewMemories(), now: time.Now(),
	}
	result.resolver = &fixedResolver{backend: result.backend}
	options := brain.Options{
		Messenger: result.messenger, Resolver: result.resolver,
		SessionReader: sessionReader{result.sessions}, SessionWriter: sessionWriter{result.sessions},
		Replies: result.relay, Memories: memoryquery.NewListActiveMemories(result.memories, func() time.Time { return result.now }), SummaryWriter: summaryWriter{result.sessions},
		Brain:   settingsdomain.BrainConfig{Agent: "fake", SessionResetAfterHours: 6},
		Agents:  map[string]settingsdomain.AgentConfig{"fake": {Enabled: true, GoodAt: "測試"}},
		GroupID: 1001, Home: fixedHome(t.TempDir()),
		MCPServers: []agent.MCPServer{{Name: "telebrain", URL: "http://127.0.0.1:1/mcp", Token: "t"}},
		Gate:       brain.NewToolGate(nil),
		Now:        func() time.Time { return result.now },
	}
	if mutate != nil {
		mutate(&options)
	}
	result.brain = brain.New(options)
	t.Cleanup(func() { result.brain.Close(context.Background()) })
	return result
}

func message(text string) chat.IncomingMessage {
	return chat.IncomingMessage{ConversationID: "1001", MessageID: "5", SenderID: "7", Text: text}
}

// queueReply makes every turn of the fake agent queue text as send_message would.
func (fixture *fixture) queueReply(text, format string) {
	fixture.backend.script = func(_ context.Context, active *fakeSession, prompt string) error {
		if strings.Contains(prompt, "[chat_id=") {
			fixture.relay.Put("1001", nil, text, format)
		}
		return nil
	}
}

// Feature: 大腦對話往返
//
//	Scenario: 第一則訊息開 session、送開場說明、再送帶前綴的訊息，回覆改寫佔位訊息（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 主對話的新 session，agent 在回合中用 send_message 排入「pong」
//	  When 允許的使用者送出「ping」
//	  Then agent 先收到開場說明、再收到「[chat_id=1001 thread=]\nping」；先送佔位訊息「…」，最後把它改寫成「pong」；sessions 記錄該 chat 的 ACP session 與 agent
func Test_Brain_Handle_RoundTrip(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.queueReply("pong", "plain")

	err := fixture.brain.Handle(t.Context(), message("ping"))

	if err != nil {
		t.Fatal(err)
	}
	prompts := fixture.backend.snapshotPrompts()
	if len(prompts) != 2 || !strings.Contains(prompts[0], "你是 telebrain 的協調者") || prompts[1] != "[chat_id=1001 thread=]\nping" {
		t.Fatalf("prompts = %q", prompts)
	}
	operations := fixture.messenger.operations()
	if len(operations) != 2 || operations[0].kind != "send" || operations[0].text != "…" ||
		operations[1].kind != "edit" || operations[1].messageID != operations[0].messageID || operations[1].text != "pong" {
		t.Fatalf("operations = %+v", operations)
	}
	record, _ := fixture.sessions.Get(t.Context(), "1001", nil)
	if record == nil || record.AgentSessionID != "acp-1" || record.Agent == nil || *record.Agent != "fake" {
		t.Fatalf("record = %+v", record)
	}
	if got := fixture.backend.sessions[0].options.MCPServers; len(got) != 1 || got[0].Token != "t" {
		t.Fatalf("session options = %+v", fixture.backend.sessions[0].options)
	}
}

// Feature: 大腦對話往返
//
//	Scenario: 第二則訊息沿用同一個 session，不再送開場說明（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 已開啟的主對話 session
//	  When 再送一則訊息
//	  Then 沒有再開 session，agent 只多收到帶前綴的那則
func Test_Brain_Handle_ReusesSession(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.queueReply("好", "plain")

	_ = fixture.brain.Handle(t.Context(), message("一"))
	_ = fixture.brain.Handle(t.Context(), message("二"))

	if fixture.backend.opened != 1 || len(fixture.backend.snapshotPrompts()) != 3 {
		t.Fatalf("opened=%d prompts=%q", fixture.backend.opened, fixture.backend.snapshotPrompts())
	}
}

// Feature: 大腦對話往返
//
//	Scenario: 重啟後以記錄的 session id 恢復，不送開場說明（go-telegram-brain: Agent session and brain round trip parity）
//	  Given sessions 表已有 chat 1001 的記錄 acp-old（agent 為 other）
//	  When 送出訊息
//	  Then 以 acp-old 恢復而不是開新 session，用 other 解析 agent，agent 只收到帶前綴的訊息
func Test_Brain_Handle_ResumesRecordedSession(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.queueReply("好", "plain")
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", AgentSessionID: "acp-old", Agent: stringPointer("other")}, time.Now())

	_ = fixture.brain.Handle(t.Context(), message("ping"))

	if len(fixture.backend.resumed) != 1 || fixture.backend.resumed[0] != "acp-old" || fixture.backend.opened != 0 {
		t.Fatalf("resumed=%v opened=%d", fixture.backend.resumed, fixture.backend.opened)
	}
	if len(fixture.resolver.names) != 1 || fixture.resolver.names[0] != "other" || len(fixture.backend.snapshotPrompts()) != 1 {
		t.Fatalf("names=%v prompts=%q", fixture.resolver.names, fixture.backend.snapshotPrompts())
	}
}

// Feature: 大腦對話往返
//
//	Scenario: 話題訊息帶 thread 前綴且不送開場說明（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 群組 1001 的話題 "42"，主對話是 General
//	  When 話題內送出訊息
//	  Then 前綴為「[chat_id=1001 thread=42]」，佔位訊息送到同一個話題，沒有開場說明
func Test_Brain_Handle_TopicHasNoBriefing(t *testing.T) {
	fixture := newFixture(t, nil)
	topic := "42"
	incoming := chat.IncomingMessage{ConversationID: "1001", ThreadID: &topic, Text: "ping"}

	_ = fixture.brain.Handle(t.Context(), incoming)

	prompts := fixture.backend.snapshotPrompts()
	operations := fixture.messenger.operations()
	if len(prompts) != 1 || prompts[0] != "[chat_id=1001 thread=42]\nping" || operations[0].threadID == nil || *operations[0].threadID != "42" {
		t.Fatalf("prompts=%q operations=%+v", prompts, operations)
	}
}

// Feature: 大腦回覆來源
//
//	Scenario: 沒有 send_message 時退回串流文字，再退回固定文字（go-telegram-brain: Agent session and brain round trip parity）
//	  Given agent 只串流文字、或什麼都沒做
//	  When 送出訊息
//	  Then 最終訊息分別是串流文字與「（沒有回應）」
func Test_Brain_Handle_FallsBackToStreamedText_Table(t *testing.T) {
	tests := []struct {
		name   string
		script func(ctx context.Context, session *fakeSession, text string) error
		want   string
	}{
		{name: "streamed text", script: func(_ context.Context, active *fakeSession, text string) error {
			if strings.Contains(text, "[chat_id=") {
				active.options.OnEvent(agent.Event{Kind: agent.EventText, Text: " 串流"})
				active.options.OnEvent(agent.Event{Kind: agent.EventText, Text: "回覆 "})
			}
			return nil
		}, want: "串流回覆"},
		{name: "nothing", script: nil, want: "（沒有回應）"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fixture := newFixture(t, nil)
			fixture.backend.script = testCase.script

			_ = fixture.brain.Handle(t.Context(), message("ping"))

			operations := fixture.messenger.operations()
			if last := operations[len(operations)-1]; last.kind != "edit" || last.text != testCase.want {
				t.Fatalf("operations = %+v", operations)
			}
		})
	}
}

// Feature: 大腦回覆格式
//
//	Scenario: richMessage 回覆刪除佔位訊息後另送新訊息，html 直接改寫（go-telegram-brain: Agent session and brain round trip parity）
//	  Given agent 排入 richMessage 或 html 的回覆
//	  When 送出訊息
//	  Then richMessage：先刪佔位訊息再送 richMessage；html：改寫佔位訊息並帶 html 格式
func Test_Brain_Handle_DeliversByFormat(t *testing.T) {
	t.Run("rich message", func(t *testing.T) {
		fixture := newFixture(t, nil)
		fixture.queueReply("**粗體**", "richMessage")

		_ = fixture.brain.Handle(t.Context(), message("ping"))

		operations := fixture.messenger.operations()
		if len(operations) != 3 || operations[1].kind != "delete" || operations[1].messageID != operations[0].messageID ||
			operations[2].kind != "send" || operations[2].format != chat.FormatRichMessage || operations[2].text != "**粗體**" {
			t.Fatalf("operations = %+v", operations)
		}
	})
	t.Run("html", func(t *testing.T) {
		fixture := newFixture(t, nil)
		fixture.queueReply("<b>x</b>", "html")

		_ = fixture.brain.Handle(t.Context(), message("ping"))

		operations := fixture.messenger.operations()
		if last := operations[len(operations)-1]; last.kind != "edit" || last.format != chat.FormatHTML {
			t.Fatalf("operations = %+v", operations)
		}
	})
}

// Feature: 大腦錯誤處理
//
//	Scenario: 回合出錯時回報錯誤與登入提示（go-telegram-brain: Agent session and brain round trip parity）
//	  Given agent 這一輪回傳「dispatch failure」錯誤
//	  When 送出訊息
//	  Then 佔位訊息被改寫為「助理出錯：」加上登入提示與錯誤文字
func Test_Brain_Handle_ReportsAgentError(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.backend.script = func(_ context.Context, _ *fakeSession, text string) error {
		if strings.Contains(text, "[chat_id=") {
			return errors.New("Internal error: dispatch failure")
		}
		return nil
	}

	err := fixture.brain.Handle(t.Context(), message("ping"))

	operations := fixture.messenger.operations()
	last := operations[len(operations)-1]
	if err != nil || last.kind != "edit" || !strings.HasPrefix(last.text, "助理出錯：\n⚠️ 可能是 agent CLI 登入過期") || !strings.HasSuffix(last.text, "dispatch failure") {
		t.Fatalf("err=%v operations=%+v", err, operations)
	}
}

// Feature: 大腦逾時復原
//
//	Scenario: prompt 逾時後關閉並重開 session（go-telegram-brain: Agent session and brain round trip parity）
//	  Given agent 這一輪回傳 prompt 逾時
//	  When 送出訊息
//	  Then 回報逾時文字，原 session 被關閉並另開新 session
func Test_Brain_Handle_RecoversAfterPromptTimeout(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.backend.script = func(_ context.Context, _ *fakeSession, text string) error {
		if strings.Contains(text, "[chat_id=") {
			return &agent.TimeoutError{Phase: agent.PhasePrompt, Seconds: 600}
		}
		return nil
	}

	_ = fixture.brain.Handle(t.Context(), message("ping"))

	operations := fixture.messenger.operations()
	last := operations[len(operations)-1]
	if !strings.Contains(last.text, "執行逾時（prompt 執行，超過 600 秒無活動）") {
		t.Fatalf("operations = %+v", operations)
	}
	if fixture.backend.opened != 2 || !fixture.backend.sessions[0].closed {
		t.Fatalf("opened=%d first closed=%v", fixture.backend.opened, fixture.backend.sessions[0].closed)
	}
}

// Feature: 大腦 session 壽命
//
//	Scenario: 超過重置時數就換掉行程並以記錄的 session id 恢復（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 重置時數 6 小時的主對話 session
//	  When 5 小時後與 7 小時後各送一則訊息
//	  Then 5 小時後沿用；7 小時後關閉舊的並以記錄的 session id 恢復
func Test_Brain_Handle_ResetsExpiredSession(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.queueReply("好", "plain")

	_ = fixture.brain.Handle(t.Context(), message("一"))
	fixture.now = fixture.now.Add(5 * time.Hour)
	_ = fixture.brain.Handle(t.Context(), message("二"))
	openedBefore := fixture.backend.opened
	fixture.now = fixture.now.Add(2 * time.Hour)
	_ = fixture.brain.Handle(t.Context(), message("三"))

	if openedBefore != 1 || fixture.backend.opened != 1 || !fixture.backend.sessions[0].closed ||
		len(fixture.backend.resumed) != 1 || fixture.backend.resumed[0] != "acp-1" {
		t.Fatalf("openedBefore=%d opened=%d resumed=%v", openedBefore, fixture.backend.opened, fixture.backend.resumed)
	}
}

// Feature: 大腦權限閘
//
//	Scenario: 清單內的 MCP 工具與非 MCP 工具放行，其餘 MCP 請求拒絕（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 只允許 mcp__telebrain__send_message
//	  When 徵詢清單內工具、execute 類工具、清單外的 MCP 工具
//	  Then 前兩者允許，後者拒絕
func Test_ToolGate_Allow_Table(t *testing.T) {
	gate := brain.NewToolGate([]string{"mcp__telebrain__send_message"})
	tests := []struct {
		name string
		ask  agent.PermissionAsk
		want bool
	}{
		{name: "listed tool", ask: agent.PermissionAsk{Kind: "other", Title: "mcp__telebrain__send_message"}, want: true},
		{name: "non MCP kind", ask: agent.PermissionAsk{Kind: "execute", Title: "ls"}, want: true},
		{name: "unlisted MCP tool", ask: agent.PermissionAsk{Kind: "other", Title: "mcp__other__tool"}, want: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := gate.Allow(t.Context(), testCase.ask); got != testCase.want {
				t.Fatalf("Allow = %v, want %v", got, testCase.want)
			}
		})
	}
}

// brainOptions lets a test mutate the options a fixture builds the brain with.
type brainOptions = brain.Options

func chatMessage(text string, threadID *string) chat.IncomingMessage {
	return chat.IncomingMessage{ConversationID: "1001", MessageID: "5", SenderID: "7", Text: text, ThreadID: threadID}
}

// promptsOf returns the prompts the index-th agent session received.
func promptsOf(fixture *fixture, index int) []string {
	fixture.backend.mutex.Lock()
	defer fixture.backend.mutex.Unlock()
	if index >= len(fixture.backend.sessions) {
		return nil
	}
	target := fixture.backend.sessions[index]
	return append([]string(nil), fixture.backend.perSession[target]...)
}
