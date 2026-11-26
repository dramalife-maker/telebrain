package scheduler_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	auditcommand "telebrain/application/audit/command"
	auditfake "telebrain/application/audit/unit_test/fake"
	followupcommand "telebrain/application/followup/command"
	followupquery "telebrain/application/followup/query"
	followupfake "telebrain/application/followup/unit_test/fake"
	schedulecommand "telebrain/application/schedule/command"
	schedulequery "telebrain/application/schedule/query"
	schedulefake "telebrain/application/schedule/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/project"
	"telebrain/domain/relay"
	"telebrain/domain/schedule"
	"telebrain/services/mcp"
	"telebrain/services/scheduler"
)

func utc(text string) time.Time {
	parsed, err := time.Parse("2006-01-02 15:04", text)
	if err != nil {
		panic(err)
	}
	return parsed
}

type sentMessage struct {
	chatID string
	thread *string
	text   string
	format chat.Format
}

type fakeMessenger struct {
	mutex   sync.Mutex
	sent    []sentMessage
	failFor chat.Format
}

func (messenger *fakeMessenger) MaxMessageLength() int { return 4096 }

func (messenger *fakeMessenger) Send(_ context.Context, request chat.SendRequest) (string, error) {
	messenger.mutex.Lock()
	defer messenger.mutex.Unlock()
	if messenger.failFor != "" && request.Format == messenger.failFor {
		return "", errors.New("telegram error (HTTP 400): can't parse https://api.telegram.org/bot123456:ABCDEFGHIJKLMNOPQRSTUVWX/sendRichMessage")
	}
	messenger.sent = append(messenger.sent, sentMessage{chatID: request.ChatID, thread: request.ThreadID, text: request.Text, format: request.Format})
	return "1", nil
}

func (messenger *fakeMessenger) Edit(context.Context, string, string, string, chat.Format) error {
	return nil
}
func (messenger *fakeMessenger) Delete(context.Context, string, string) error { return nil }

func (messenger *fakeMessenger) texts() []string {
	messenger.mutex.Lock()
	defer messenger.mutex.Unlock()
	var texts []string
	for _, message := range messenger.sent {
		texts = append(texts, message.text)
	}
	return texts
}

type fakeSession struct {
	backend *fakeBackend
	id      string
	options agent.OpenOptions
	closed  bool
}

func (session *fakeSession) ID() string { return session.id }

func (session *fakeSession) Prompt(_ context.Context, text string) (agent.Finished, error) {
	session.backend.mutex.Lock()
	session.backend.prompts = append(session.backend.prompts, text)
	script := session.backend.script
	session.backend.mutex.Unlock()
	if script != nil {
		return script(session, text)
	}
	return agent.Finished{StopReason: "end_turn"}, nil
}

func (session *fakeSession) Cancel(context.Context) error { return nil }

func (session *fakeSession) Close(context.Context) error {
	session.backend.mutex.Lock()
	defer session.backend.mutex.Unlock()
	session.closed = true
	return nil
}

type fakeBackend struct {
	mutex    sync.Mutex
	sessions []*fakeSession
	prompts  []string
	resumed  int
	script   func(*fakeSession, string) (agent.Finished, error)
}

func (backend *fakeBackend) Open(_ context.Context, options agent.OpenOptions) (agent.Session, error) {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	session := &fakeSession{backend: backend, id: fmt.Sprintf("session-%d", len(backend.sessions)+1), options: options}
	backend.sessions = append(backend.sessions, session)
	return session, nil
}

func (backend *fakeBackend) Resume(context.Context, string, agent.OpenOptions) (agent.Session, error) {
	backend.mutex.Lock()
	defer backend.mutex.Unlock()
	backend.resumed++
	return nil, errors.New("schedules never resume")
}

type resolver struct {
	backend *fakeBackend
	err     map[string]error
}

func (resolver resolver) Resolve(_ context.Context, name string) (agent.Resolved, error) {
	if err := resolver.err[name]; err != nil {
		return agent.Resolved{}, err
	}
	model := "default-model"
	return agent.Resolved{Backend: resolver.backend, Model: &model}, nil
}

type fixture struct {
	repository *schedulefake.Schedules
	followups  *followupfake.Followups
	runs       *fakeRuns
	messenger  *fakeMessenger
	files      *fakeFiles
	backend    *fakeBackend
	replies    *relay.Relay
	audit      *auditfake.Log
	now        time.Time
	workdir    string
	projects   map[int64]project.Project
	resolver   resolver
}

type projectReader struct{ fixture *fixture }

func (reader projectReader) Handle(_ context.Context, id int64) (project.Project, error) {
	found, isKnown := reader.fixture.projects[id]
	if !isKnown {
		return project.Project{}, project.NotFoundID(id)
	}
	return found, nil
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	backend := &fakeBackend{}
	return &fixture{
		repository: schedulefake.NewSchedules(), followups: followupfake.NewFollowups(), runs: &fakeRuns{}, messenger: &fakeMessenger{}, files: &fakeFiles{}, backend: backend, replies: relay.New(), audit: auditfake.NewLog(),
		now: utc("2026-08-01 01:10"), workdir: t.TempDir(), projects: map[int64]project.Project{}, resolver: resolver{backend: backend, err: map[string]error{}},
	}
}

func (f *fixture) scheduler() *scheduler.Scheduler { return f.build(f.files) }

func (f *fixture) schedulerWithoutFiles() *scheduler.Scheduler { return f.build(nil) }

func (f *fixture) build(files chat.FileSender) *scheduler.Scheduler {
	publisher := &todofake.Publisher{}
	return scheduler.New(scheduler.Dependencies{
		Due: schedulequery.NewListDue(f.repository), Get: schedulequery.NewGetSchedule(f.repository),
		Claim: schedulecommand.NewClaimSchedule(f.repository, publisher), Record: schedulecommand.NewRecordScheduleRun(f.repository, publisher),
		Projects: projectReader{fixture: f}, Audit: auditcommand.NewAddAuditLog(f.audit, func() time.Time { return f.now }), Trim: auditcommand.NewTrimAuditLog(f.audit),
		Resolver: f.resolver, Replies: f.replies, Runs: f.runTokens(),
		Followups: scheduler.FollowupDependencies{
			Due: followupquery.NewListDueFollowups(f.followups), Get: followupquery.NewGetFollowup(f.followups),
			Claim: followupcommand.NewClaimFollowup(f.followups), Abandon: followupcommand.NewAbandonFollowup(f.followups),
		},
	}, scheduler.Options{
		PollInterval: time.Second, MaxLateness: 30 * time.Minute, Messenger: f.messenger, Files: files, Workdir: f.workdir,
		MCPServer: agent.MCPServer{Name: "telebrain", URL: "http://127.0.0.1:1/mcp", Token: "t"}, AllowedTitles: permissionTitles(mcp.ShortLivedTools(false)), FollowupTitles: permissionTitles(mcp.ShortLivedTools(true)),
		Now: func() time.Time { return f.now },
	})
}

// permissionTitles are the titles of the tools, as the conversation service lists them for the gates.
func permissionTitles(tools []string) []string {
	var titles []string
	for _, tool := range tools {
		titles = append(titles, mcp.PermissionTitles(tool)...)
	}
	return titles
}

func (f *fixture) put(row schedule.Schedule) {
	if row.Status == "" {
		row.Status = "active"
	}
	if row.Sphere == "" {
		row.Sphere = "personal"
	}
	if row.ChatID == 0 {
		row.ChatID = 1001
	}
	if row.Kind == "" {
		row.Kind = "static"
	}
	f.repository.Put(row)
}

func at(text string) *time.Time { value := utc(text); return &value }

func (f *fixture) get(t *testing.T, id int64) schedule.Schedule {
	t.Helper()
	row, err := f.repository.Get(t.Context(), id)
	if err != nil || row == nil {
		t.Fatalf("schedule %d: %v", id, err)
	}
	return *row
}

func text(value string) *string { return &value }

// Feature: 排程器依時間觸發
//
//	Scenario: 到期的 static 排程原文送出一次，週期排程推進下次、一次性轉 done，記錄結果 ok；暫停、未到期、已結束的不觸發（go-schedules: Time-driven trigger）
//	  Given 現在 2026-08-01 01:10 UTC；到期的週期 static、到期的一次性 static、暫停的、未到期的、已結束的各一筆（可注入的時鐘）
//	  When 排程器 tick 兩次
//	  Then 只送出兩筆到期的原文各一次（沒有 prompt 前綴）；週期的 next_run 變成隔天 01:00 UTC、一次性的 status 變 done；兩筆都記 ok 與時間；第二次 tick 不再送
func Test_Tick_FiresDueStaticSchedules_Once(t *testing.T) {
	f := newFixture(t)
	f.put(schedule.Schedule{ID: 1, Title: "喝水", Prompt: "記得喝水", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00")})
	f.put(schedule.Schedule{ID: 2, Title: "一次", Prompt: "一次提醒", Cron: "2026-08-01 09:05", NextRun: at("2026-08-01 01:05")})
	f.put(schedule.Schedule{ID: 3, Title: "暫停", Prompt: "不應送出", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00"), PausedAt: at("2026-08-01 00:00")})
	f.put(schedule.Schedule{ID: 4, Title: "未到", Prompt: "還沒", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-02 01:00")})
	f.put(schedule.Schedule{ID: 5, Title: "結束", Prompt: "結束了", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00"), Status: "done"})
	runner := f.scheduler()

	runner.Tick(t.Context())
	runner.Tick(t.Context())

	recurring, once := f.get(t, 1), f.get(t, 2)
	texts := f.messenger.texts()
	if len(texts) != 2 || texts[0] != "記得喝水" || texts[1] != "一次提醒" {
		t.Fatalf("sent %q", texts)
	}
	if !recurring.NextRun.Equal(utc("2026-08-02 01:00")) || recurring.Status != "active" || once.Status != "done" {
		t.Fatalf("recurring %+v, once %+v", recurring, once)
	}
	if *recurring.LastResult != "ok" || !recurring.LastRunAt.Equal(f.now) || *once.LastResult != "ok" || recurring.LastError != nil {
		t.Fatalf("recorded: %+v %+v", recurring, once)
	}
}

// Feature: 排程器依時間觸發
//
//	Scenario: 兩個排程器同時 tick 同一筆到期排程，只有一個認領到、只執行一次（go-schedules: A due schedule is claimed once）
//	  Given 一筆到期的 static 排程與兩個共用同一個資料庫的排程器
//	  When 兩個排程器同時 tick
//	  Then 原文只送出一次，排程只被推進一次
func Test_Tick_TwoSchedulersFireADueScheduleOnce(t *testing.T) {
	f := newFixture(t)
	f.put(schedule.Schedule{ID: 1, Title: "喝水", Prompt: "記得喝水", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00")})
	first, second := f.scheduler(), f.scheduler()
	var group sync.WaitGroup
	for _, runner := range []*scheduler.Scheduler{first, second, first, second} {
		group.Add(1)
		go func() {
			defer group.Done()
			runner.Tick(t.Context())
		}()
	}
	group.Wait()

	if texts := f.messenger.texts(); len(texts) != 1 {
		t.Fatalf("sent %q", texts)
	}
	if next := f.get(t, 1).NextRun; !next.Equal(utc("2026-08-02 01:00")) {
		t.Fatalf("next run = %v", next)
	}
}

// Feature: 排程器依時間觸發
//
//	Scenario: 遲到超過允許時間就跳過、通知聊天並記 skipped，但仍推進到下一次（go-schedules: Scheduler execution parity）
//	  Given 現在 2026-08-01 01:10 UTC，一筆原定 2026-07-31 23:00 UTC 的每日排程（晚了 2 小時 10 分鐘，上限 30 分鐘）
//	  When tick
//	  Then 聊天收到「排程 #1（喝水）錯過了：原定 2026-07-31 23:00:00 UTC，晚了 2 小時 10 分鐘，這次跳過。下次照常。」；不送出原文；記 skipped；next_run 推進到下一次
func Test_Tick_SkipsALateSchedule(t *testing.T) {
	f := newFixture(t)
	f.put(schedule.Schedule{ID: 1, Title: "喝水", Prompt: "記得喝水", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-07-31 23:00")})

	f.scheduler().Tick(t.Context())

	row := f.get(t, 1)
	texts := f.messenger.texts()
	if len(texts) != 1 || texts[0] != "排程 #1（喝水）錯過了：原定 2026-07-31 23:00:00 UTC，晚了 2 小時 10 分鐘，這次跳過。下次照常。" {
		t.Fatalf("sent %q", texts)
	}
	if *row.LastResult != "skipped" || row.LastError != nil || !row.NextRun.Equal(utc("2026-08-02 01:00")) {
		t.Fatalf("row = %+v", row)
	}
}

// Feature: 排程器依時間觸發
//
//	Scenario: 規則壞掉的週期排程被取消並寫稽核，不執行（go-schedules: Scheduler execution parity）
//	  Given 一筆到期、cron 讀不懂的週期排程
//	  When tick
//	  Then 排程轉 done、稽核紀錄有「[排程 #1 已取消] …」，沒有送出任何訊息
func Test_Tick_CancelsAScheduleWithABrokenRule(t *testing.T) {
	f := newFixture(t)
	f.put(schedule.Schedule{ID: 1, Title: "壞", Prompt: "x", Cron: "每天九點", IsRecurring: true, NextRun: at("2026-08-01 01:00")})

	f.scheduler().Tick(t.Context())

	lines, _ := f.audit.Recent(t.Context(), 10)
	if f.get(t, 1).Status != "done" || len(f.messenger.texts()) != 0 || len(lines) != 1 || !strings.HasPrefix(lines[0], "[排程 #1 已取消] cron 規格看不懂：") {
		t.Fatalf("status %s, sent %q, audit %q", f.get(t, 1).Status, f.messenger.texts(), lines)
	}
}

// Feature: agent 排程觸發
//
//	Scenario: agent 排程開全新 session（不 resume）、帶專案路徑與 MCP、依 Rust 版的 briefing 送出 prompt，agent 以 send_message 排入的回覆原樣送出，session 被關閉（go-schedules: Scheduler execution parity）
//	  Given 綁專案 alpha（可寫）的 agent 排程，agent 在回合中排入「待辦已整理」（richMessage）
//	  When tick 兩次（第二次把排程再設成到期）
//	  Then 兩次各開一個新 session（共 2 個、沒有 resume）；cwd 是專案路徑、模型是排程指定的、MCP 伺服器帶入；prompt 以「這是排程自動觸發」開頭、含 chat_id 與原 prompt；聊天收到「待辦已整理」（richMessage）；兩個 session 都已關閉；結果記 ok
func Test_Tick_RunsAnAgentScheduleInAFreshSession(t *testing.T) {
	f := newFixture(t)
	f.projects[3] = project.Project{ID: 3, Name: "alpha", Path: "/srv/alpha", Writable: true}
	f.backend.script = func(_ *fakeSession, _ string) (agent.Finished, error) {
		f.replies.Put("1001", nil, "待辦已整理", "richMessage")
		return agent.Finished{StopReason: "end_turn"}, nil
	}
	project := int64(3)
	f.put(schedule.Schedule{ID: 1, Title: "晨會", Kind: "agent", Prompt: "整理待辦", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00"), AgentType: text("fake"), AgentModel: text("opus"), ProjectID: &project})
	runner := f.scheduler()

	runner.Tick(t.Context())
	row := f.get(t, 1)
	row.NextRun = at("2026-08-01 01:05")
	f.repository.Put(row)
	runner.Tick(t.Context())

	if len(f.backend.sessions) != 2 || f.backend.resumed != 0 || !f.backend.sessions[0].closed || !f.backend.sessions[1].closed {
		t.Fatalf("sessions %d, resumed %d", len(f.backend.sessions), f.backend.resumed)
	}
	options := f.backend.sessions[0].options
	if options.Cwd != "/srv/alpha" || options.Model == nil || *options.Model != "opus" || len(options.MCPServers) != 1 || options.MCPServers[0].Name != "telebrain" || options.Gate == nil {
		t.Fatalf("options = %+v", options)
	}
	prompt := f.backend.prompts[0]
	if !strings.HasPrefix(prompt, "這是排程自動觸發，沒有人在線上：不要提問、不要要求確認，問了不會有人回答。\n最終產出必須呼叫 telebrain 的 send_message 或 send_file，帶 chat_id=1001，不要帶 thread；") || !strings.HasSuffix(prompt, "---\n\n整理待辦") {
		t.Fatalf("prompt = %q", prompt)
	}
	if texts := f.messenger.texts(); len(texts) != 2 || texts[0] != "待辦已整理" || f.messenger.sent[0].format != chat.FormatRichMessage {
		t.Fatalf("sent %+v", f.messenger.sent)
	}
	if *f.get(t, 1).LastResult != "ok" {
		t.Fatalf("row = %+v", f.get(t, 1))
	}
}

// Feature: agent 排程觸發
//
//	Scenario: 沒有專案時用大腦工作目錄；帶 thread 時 briefing 與送出都指向該話題（go-schedules: Scheduler execution parity）
//	  Given 沒有專案、thread 為 1348 的 agent 排程
//	  When tick
//	  Then session 的 cwd 是工作目錄、使用解析出的預設 model；briefing 含「thread=1348」；回覆送到 thread「1348」
func Test_Tick_AgentScheduleWithoutAProject_UsesTheWorkdirAndThread(t *testing.T) {
	f := newFixture(t)
	thread := int64(1348)
	f.backend.script = func(_ *fakeSession, _ string) (agent.Finished, error) {
		threadText := "1348"
		f.replies.Put("1001", &threadText, "好了", "plain")
		return agent.Finished{StopReason: "end_turn"}, nil
	}
	f.put(schedule.Schedule{ID: 1, Title: "t", Kind: "agent", Prompt: "做", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00"), AgentType: text("fake"), ThreadID: &thread})

	f.scheduler().Tick(t.Context())

	options := f.backend.sessions[0].options
	if options.Cwd != f.workdir || *options.Model != "default-model" || !strings.Contains(f.backend.prompts[0], "帶 chat_id=1001，thread=1348；") {
		t.Fatalf("options %+v, prompt %q", options, f.backend.prompts[0])
	}
	if len(f.messenger.sent) != 1 || f.messenger.sent[0].thread == nil || *f.messenger.sent[0].thread != "1348" {
		t.Fatalf("sent %+v", f.messenger.sent)
	}
}

// Feature: agent 排程失敗回報
//
//	Scenario: 回合出錯、agent 沒呼叫 send_message、stop reason 不是 end_turn、agent 解析失敗、專案不見了，都通知聊天並記 failed 與原因（go-schedules: Schedule trigger failures are reported via chat）
//	  Given 五種失敗的 agent 排程
//	  When 各 tick 一次
//	  Then 出錯／解析失敗／專案不見的送「排程 #N（標題）觸發失敗：…」並記錯誤文字；沒呼叫 send_message 與 stop reason 不對的送「⏰ 排程 #N（標題）failed：…」加 agent 輸出；全部記 failed 且 last_error 非空
func Test_Tick_ReportsAgentFailures_Table(t *testing.T) {
	tests := []struct {
		name       string
		script     func(*fakeSession, string) (agent.Finished, error)
		resolveErr error
		projectID  *int64
		wantNotice string
		wantDetail string
	}{
		{name: "turn error", script: func(*fakeSession, string) (agent.Finished, error) { return agent.Finished{}, errors.New("agent boom") }, wantNotice: "排程 #1（t）觸發失敗：\nagent boom", wantDetail: "agent boom"},
		{name: "no send_message", script: func(session *fakeSession, _ string) (agent.Finished, error) {
			session.options.OnEvent(agent.Event{Kind: agent.EventText, Text: "我只是說說"})
			return agent.Finished{StopReason: "end_turn"}, nil
		}, wantNotice: "⏰ 排程 #1（t）failed：agent 沒有呼叫 send_message\n我只是說說", wantDetail: "failed：agent 沒有呼叫 send_message\n我只是說說"},
		{name: "stop reason", script: func(*fakeSession, string) (agent.Finished, error) {
			return agent.Finished{StopReason: "max_tokens"}, nil
		}, wantNotice: "⏰ 排程 #1（t）failed：stop_reason=max_tokens\n（agent 沒有輸出文字）", wantDetail: "failed：stop_reason=max_tokens"},
		{name: "unknown agent", resolveErr: errors.New(`agent "fake" 已停用`), wantNotice: "排程 #1（t）觸發失敗：\nagent \"fake\" 已停用", wantDetail: `agent "fake" 已停用`},
		{name: "project gone", projectID: ptr(int64(99)), wantNotice: "排程 #1（t）觸發失敗：\n排程 #1 指向的專案不見了或被停用了", wantDetail: "排程 #1 指向的專案不見了或被停用了"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture(t)
			f.backend.script = testCase.script
			f.resolver.err["fake"] = testCase.resolveErr
			f.put(schedule.Schedule{ID: 1, Title: "t", Kind: "agent", Prompt: "做", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00"), AgentType: text("fake"), ProjectID: testCase.projectID})

			f.scheduler().Tick(t.Context())

			row := f.get(t, 1)
			texts := f.messenger.texts()
			if len(texts) != 1 || texts[0] != testCase.wantNotice {
				t.Fatalf("notice = %q, want %q", texts, testCase.wantNotice)
			}
			if *row.LastResult != "failed" || row.LastError == nil || *row.LastError != testCase.wantDetail {
				t.Fatalf("row = %+v (error %v)", row, row.LastError)
			}
		})
	}
}

func ptr[T any](value T) *T { return &value }

// Feature: agent 排程失敗回報
//
//	Scenario: 送出的格式被平台拒絕時以純文字重送，並遮蔽錯誤裡的 bot token（go-schedules: Schedule trigger failures are reported via chat）
//	  Given agent 排入 richMessage 回覆，平台拒絕 richMessage
//	  When tick
//	  Then 聊天收到「⏰ 排程 #1（t）格式 richMessage 被 Telegram 拒絕，以純文字重送」加原文；結果記 ok
func Test_Tick_FallsBackToPlainText_WhenTheFormatIsRefused(t *testing.T) {
	f := newFixture(t)
	f.messenger.failFor = chat.FormatRichMessage
	f.backend.script = func(*fakeSession, string) (agent.Finished, error) {
		f.replies.Put("1001", nil, "**重點**", "richMessage")
		return agent.Finished{StopReason: "end_turn"}, nil
	}
	f.put(schedule.Schedule{ID: 1, Title: "t", Kind: "agent", Prompt: "做", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00"), AgentType: text("fake")})

	f.scheduler().Tick(t.Context())

	texts := f.messenger.texts()
	if len(texts) != 1 || texts[0] != "⏰ 排程 #1（t）格式 richMessage 被 Telegram 拒絕，以純文字重送\n**重點**" || *f.get(t, 1).LastResult != "ok" {
		t.Fatalf("sent %q, row %+v", texts, f.get(t, 1))
	}
}

// Feature: agent 排程失敗回報
//
//	Scenario: 靜態排程送不出去時記 failed，原因不含 bot token（go-schedules: Schedule run outcome is recorded）
//	  Given 平台拒絕所有純文字訊息、錯誤文字帶有 bot token 的網址
//	  When tick 一筆 static 排程
//	  Then 結果記 failed，last_error 以「訊息送出失敗：」開頭且 token 被「bot***」取代
func Test_Tick_RecordsAFailedDelivery_WithoutTheBotToken(t *testing.T) {
	f := newFixture(t)
	f.messenger.failFor = chat.FormatPlain
	f.put(schedule.Schedule{ID: 1, Title: "t", Prompt: "x", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00")})

	f.scheduler().Tick(t.Context())

	row := f.get(t, 1)
	if *row.LastResult != "failed" || row.LastError == nil || !strings.HasPrefix(*row.LastError, "訊息送出失敗：") || strings.Contains(*row.LastError, "ABCDEFGH") || !strings.Contains(*row.LastError, "bot***") {
		t.Fatalf("row = %+v (%v)", row, row.LastError)
	}
}

// Feature: schedule_execute
//
//	Scenario: 立即執行 active 排程（含暫停中的）但不推進 next_run、不改 status、不改暫停狀態；回短字串並記 ok（go-schedules: Caller can force-execute an active schedule immediately without advancing lifecycle）
//	  Given 一筆 active 的 static 排程與一筆暫停中的排程
//	  When ExecuteNow 兩筆，再 ExecuteNow 不存在的與已結束的
//	  Then 原文送出；回「已執行排程 #1（喝水）。」；next_run、status、paused_at 都不變且記 ok；不存在回「錯誤：找不到排程 #999。」；已結束回「錯誤：排程 #3 不是 active（目前 done）。」
func Test_ExecuteNow_DoesNotAdvanceTheLifecycle(t *testing.T) {
	f := newFixture(t)
	f.put(schedule.Schedule{ID: 1, Title: "喝水", Prompt: "記得喝水", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-02 01:00")})
	f.put(schedule.Schedule{ID: 2, Title: "暫停", Prompt: "暫停內容", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-02 01:00"), PausedAt: at("2026-08-01 00:00")})
	f.put(schedule.Schedule{ID: 3, Title: "完", Prompt: "x", Cron: "0 9 * * *", IsRecurring: true, Status: "done"})
	runner := f.scheduler()

	first := runner.ExecuteNow(t.Context(), 1)
	second := runner.ExecuteNow(t.Context(), 2)
	missing := runner.ExecuteNow(t.Context(), 999)
	finished := runner.ExecuteNow(t.Context(), 3)

	row, paused := f.get(t, 1), f.get(t, 2)
	if first != "已執行排程 #1（喝水）。" || second != "已執行排程 #2（暫停）。" || missing != "錯誤：找不到排程 #999。" || finished != "錯誤：排程 #3 不是 active（目前 done）。" {
		t.Fatalf("replies %q %q %q %q", first, second, missing, finished)
	}
	if texts := f.messenger.texts(); len(texts) != 2 || texts[0] != "記得喝水" || texts[1] != "暫停內容" {
		t.Fatalf("sent %q", texts)
	}
	if !row.NextRun.Equal(utc("2026-08-02 01:00")) || row.Status != "active" || *row.LastResult != "ok" || paused.PausedAt == nil {
		t.Fatalf("row %+v, paused %+v", row, paused)
	}
}

// Feature: schedule_execute
//
//	Scenario: agent 排程執行失敗時通知聊天、記 failed 並回「錯誤：…」；之後成功就清掉原因（go-schedules: Schedule run outcome is recorded）
//	  Given 一筆會失敗的 agent 排程
//	  When ExecuteNow、修好後再 ExecuteNow
//	  Then 第一次回「錯誤：排程 #1 執行失敗：agent boom」、聊天收到「排程 #1（t）觸發失敗：」、記 failed 與原因；第二次回「已執行排程 #1（t）。」、記 ok 且原因清掉
func Test_ExecuteNow_ReportsAFailureAndClearsItAfterASuccess(t *testing.T) {
	f := newFixture(t)
	f.backend.script = func(*fakeSession, string) (agent.Finished, error) { return agent.Finished{}, errors.New("agent boom") }
	f.put(schedule.Schedule{ID: 1, Title: "t", Kind: "agent", Prompt: "做", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-02 01:00"), AgentType: text("fake")})
	runner := f.scheduler()

	failed := runner.ExecuteNow(t.Context(), 1)
	failedRow := f.get(t, 1)
	f.backend.script = func(*fakeSession, string) (agent.Finished, error) {
		f.replies.Put("1001", nil, "好了", "plain")
		return agent.Finished{StopReason: "end_turn"}, nil
	}
	succeeded := runner.ExecuteNow(t.Context(), 1)
	okRow := f.get(t, 1)

	if failed != "錯誤：排程 #1 執行失敗：agent boom" || succeeded != "已執行排程 #1（t）。" {
		t.Fatalf("replies %q, %q", failed, succeeded)
	}
	if texts := f.messenger.texts(); len(texts) != 2 || texts[0] != "排程 #1（t）觸發失敗：\nagent boom" || texts[1] != "好了" {
		t.Fatalf("sent %q", texts)
	}
	if *failedRow.LastResult != "failed" || *failedRow.LastError != "agent boom" || *okRow.LastResult != "ok" || okRow.LastError != nil {
		t.Fatalf("failed %+v, ok %+v", failedRow, okRow)
	}
}

// Feature: agent 排程觸發的權限
//
//	Scenario: 排程沒有人在線上：白名單工具放行，未知的 MCP 工具拒絕，其餘依排程觸發的規則判斷（go-schedules: Scheduler execution parity）
//	  Given 唯讀專案、可寫專案與沒有專案的 agent 排程，白名單含 mcp__telebrain__send_message
//	  When 各 session 的閘門收到白名單工具、未列出的 MCP 工具（kind other 與空 kind）、read、edit、execute、unknown kind 的請求
//	  Then 白名單與網頁讀取放行；kind other 與空 kind 拒絕；唯讀（或沒有專案）時 read 放行、edit 與 execute 拒絕；可寫專案時 read／edit／execute 都放行
func Test_Gate_ScheduleTriggerTable(t *testing.T) {
	asks := map[string]agent.PermissionAsk{
		"whitelisted":   {Kind: "other", Title: "mcp__telebrain__send_message"},
		"server colon":  {Kind: "other", Title: "telebrain: send_message"},
		"other server":  {Kind: "other", Title: "other: send_message"},
		"web":           {Kind: "fetch", Title: "Fetching web content"},
		"unlisted mcp":  {Kind: "other", Title: "mcp__other__tool"},
		"empty kind":    {Kind: "", Title: "mystery"},
		"read":          {Kind: "read", Title: "cat a"},
		"edit":          {Kind: "edit", Title: "a.go"},
		"execute":       {Kind: "execute", Title: "ls"},
		"unknown kind":  {Kind: "switch_mode", Title: "x"},
		"delete":        {Kind: "delete", Title: "a.go"},
		"search":        {Kind: "search", Title: "grep"},
		"think":         {Kind: "think", Title: "plan"},
		"move":          {Kind: "move", Title: "a b"},
		"web not named": {Kind: "fetch", Title: "https://example.com"},
	}
	readOnly := map[string]bool{"whitelisted": true, "server colon": true, "other server": false, "web": true, "unlisted mcp": false, "empty kind": false, "read": true, "edit": false, "execute": false, "unknown kind": false, "delete": false, "search": true, "think": true, "move": false, "web not named": true}
	writable := map[string]bool{"whitelisted": true, "server colon": true, "other server": false, "web": true, "unlisted mcp": false, "empty kind": false, "read": true, "edit": true, "execute": true, "unknown kind": true, "delete": true, "search": true, "think": true, "move": true, "web not named": true}
	for _, mode := range []struct {
		name     string
		project  *project.Project
		expected map[string]bool
	}{
		{name: "read-only project", project: &project.Project{ID: 3, Path: "/a"}, expected: readOnly},
		{name: "no project", expected: readOnly},
		{name: "writable project", project: &project.Project{ID: 3, Path: "/a", Writable: true}, expected: writable},
	} {
		t.Run(mode.name, func(t *testing.T) {
			f := newFixture(t)
			row := schedule.Schedule{ID: 1, Title: "t", Kind: "agent", Prompt: "做", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00"), AgentType: text("fake")}
			if mode.project != nil {
				f.projects[3] = *mode.project
				row.ProjectID = ptr(int64(3))
			}
			f.backend.script = func(*fakeSession, string) (agent.Finished, error) {
				f.replies.Put("1001", nil, "好了", "plain")
				return agent.Finished{StopReason: "end_turn"}, nil
			}
			f.put(row)
			f.scheduler().Tick(t.Context())
			gate := f.backend.sessions[0].options.Gate

			for name, ask := range asks {
				if got := gate.Allow(t.Context(), ask); got != mode.expected[name] {
					t.Errorf("%s: Allow = %v, want %v", name, got, mode.expected[name])
				}
			}
		})
	}
}

// Feature: 排程器維護
//
//	Scenario: 每次 tick 修剪稽核紀錄到最近 10000 筆（go-schedules: Audit log is bounded）
//	  Given 稽核紀錄有 10003 行
//	  When tick 一次
//	  Then 只剩最新的 10000 行
func Test_Tick_TrimsTheAuditLog(t *testing.T) {
	f := newFixture(t)
	for line := 1; line <= auditcommand.MaxAuditLines+3; line++ {
		_ = f.audit.Add(t.Context(), fmt.Sprintf("line %d", line), f.now)
	}

	f.scheduler().Tick(t.Context())

	left, _ := f.audit.Recent(t.Context(), auditcommand.MaxAuditLines+100)
	if len(left) != auditcommand.MaxAuditLines || left[0] != "line 4" {
		t.Fatalf("left %d starting %q", len(left), left[0])
	}
}

// Feature: 排程器生命週期
//
//	Scenario: 服務啟動後定時 tick、可由 schedule_execute 的執行器執行，停止時分離並結束（go-schedules: Scheduler execution parity）
//	  Given 一筆到期的排程與每 10 毫秒輪詢的服務（最短間隔 1 秒，所以只驗證第一次 tick 與停止）
//	  When 啟動服務、透過 Executor 執行排程、停止服務
//	  Then 啟動後立刻 tick 一次送出原文；Executor 在服務存在時能執行、停止後回「錯誤：排程執行器未就緒。」；停止會等 goroutine 結束
func Test_Service_StartsTicksAndStops(t *testing.T) {
	f := newFixture(t)
	f.put(schedule.Schedule{ID: 1, Title: "喝水", Prompt: "記得喝水", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00")})
	executor := scheduler.NewExecutor()
	publisher := &todofake.Publisher{}
	service := scheduler.NewService(scheduler.Dependencies{
		Due: schedulequery.NewListDue(f.repository), Get: schedulequery.NewGetSchedule(f.repository),
		Claim: schedulecommand.NewClaimSchedule(f.repository, publisher), Record: schedulecommand.NewRecordScheduleRun(f.repository, publisher),
		Projects: projectReader{fixture: f}, Audit: auditcommand.NewAddAuditLog(f.audit, time.Now), Trim: auditcommand.NewTrimAuditLog(f.audit),
		Resolver: f.resolver, Replies: f.replies, Runs: f.runTokens(),
	}, executor)
	before := executor.ExecuteNow(t.Context(), 1)

	stop := service.Start(t.Context(), scheduler.Options{PollInterval: time.Hour, MaxLateness: time.Hour, Messenger: f.messenger, Workdir: f.workdir, Now: func() time.Time { return f.now }})
	deadline := time.Now().Add(5 * time.Second)
	for len(f.messenger.texts()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	during := executor.ExecuteNow(t.Context(), 1)
	stop()
	after := executor.ExecuteNow(t.Context(), 1)

	if before != "錯誤：排程執行器未就緒。" || during != "已執行排程 #1（喝水）。" || after != "錯誤：排程執行器未就緒。" {
		t.Fatalf("before %q, during %q, after %q", before, during, after)
	}
	if texts := f.messenger.texts(); len(texts) != 2 || texts[0] != "記得喝水" {
		t.Fatalf("sent %q", texts)
	}
}
