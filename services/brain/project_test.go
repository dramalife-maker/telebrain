package brain_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	projectquery "telebrain/application/project/query"
	projectfake "telebrain/application/project/unit_test/fake"
	"telebrain/domain/agent"
	"telebrain/domain/project"
	"telebrain/domain/session"
	"telebrain/services/brain"
)

const (
	alphaPrompt  = "alpha 提示"
	betaPrompt   = "beta 提示"
	threadPrompt = "thread 規則"
)

type projectFixture struct {
	*fixture
	topics    *recordingTopics
	audit     *recordingAudit
	deleteErr error
	projects  *projectfake.Projects
	workdir   string
	alpha     project.Project
	beta      project.Project
}

// newProjectFixture builds a brain with the projects alpha, beta (both enabled, with default prompts) and off (disabled).
func newProjectFixture(t *testing.T, mutate func(*brain.Options)) *projectFixture {
	t.Helper()
	projects := projectfake.NewProjects()
	create := func(name, prompt string, enabled, writable bool) project.Project {
		draft := project.Draft{Name: name, Path: t.TempDir(), Enabled: enabled, Writable: writable}
		if prompt != "" {
			draft.SystemPrompt = &prompt
		}
		id, err := projects.Create(t.Context(), draft, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return project.Project{ID: id, Name: name, Path: draft.Path, Enabled: enabled, SystemPrompt: draft.SystemPrompt}
	}
	result := &projectFixture{projects: projects, workdir: t.TempDir(), topics: &recordingTopics{}, audit: &recordingAudit{}}
	result.alpha, result.beta = create("alpha", alphaPrompt, true, false), create("beta", betaPrompt, true, true)
	create("off", "", false, false)
	result.fixture = newFixture(t, func(options *brain.Options) {
		withCursor(options)
		options.Workdir = result.workdir
		options.Projects = projectquery.NewGetProject(projects)
		options.ProjectFinder = projectquery.NewFindProject(projects)
		options.ProjectLister = projectquery.NewListProjects(projects)
		options.Topics = result.topics
		options.ProjectGate = func(target project.Project) agent.PermissionGate {
			return brain.NewProjectGate(target, []string{sendMessageTitle}, result.audit)
		}
		options.SessionDeleter = sessionDeleter{result}
		if mutate != nil {
			mutate(options)
		}
	})
	return result
}

// sessionDeleter deletes session records from the fixture, or fails with its deleteErr.
type sessionDeleter struct{ fixture *projectFixture }

func (deleter sessionDeleter) Handle(ctx context.Context, chatID string, threadID *string) error {
	if deleter.fixture.deleteErr != nil {
		return deleter.fixture.deleteErr
	}
	return deleter.fixture.sessions.Delete(ctx, chatID, threadID)
}

func (fixture *projectFixture) cwdOf(index int) string {
	fixture.backend.mutex.Lock()
	defer fixture.backend.mutex.Unlock()
	return fixture.backend.sessions[index].options.Cwd
}

func (fixture *projectFixture) record(t *testing.T, threadID *string) session.Record {
	t.Helper()
	record, err := fixture.sessions.Get(t.Context(), "1001", threadID)
	if err != nil || record == nil {
		t.Fatalf("no session record: %v", err)
	}
	return *record
}

// Feature: /project switch
//
//	Scenario: 主聊天切到專案：記錄綁定、以專案路徑重開 session、先送專案與 thread 兩層提示詞再送開場說明（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 主聊天有 session，紀錄有 thread 提示詞，專案 alpha 有預設提示詞
//	  When 呼叫 SwitchProject 切到 alpha
//	  Then 回「已切換到專案 alpha 並重建 session。」；舊 session 不送摘要請求就被關閉；新 session 的工作目錄是專案路徑；依序收到 alpha 提示詞、thread 提示詞、開場說明；紀錄綁定 alpha 並保留 thread 提示詞
func Test_Brain_SwitchProject_MainChat_RebindsAndSendsBothLayers(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	_ = fixture.brain.Handle(t.Context(), message("ping"))
	prompt := threadPrompt
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", AgentSessionID: "acp-1", Agent: text("fake"), SystemPrompt: &prompt}, time.Now())

	reply := fixture.brain.SwitchProject(t.Context(), "1001", nil, "ALPHA")

	old, fresh := promptsOf(fixture.fixture, 0), promptsOf(fixture.fixture, 1)
	record := fixture.record(t, nil)
	if reply != "已切換到專案 alpha 並重建 session。" {
		t.Fatalf("reply = %q", reply)
	}
	if !fixture.backend.sessions[0].closed || strings.Contains(strings.Join(old, "\n"), summaryRequestMarker) {
		t.Fatalf("old session: closed %v prompts %q", fixture.backend.sessions[0].closed, old)
	}
	if fixture.cwdOf(1) != fixture.alpha.Path {
		t.Fatalf("cwd = %q, want %q", fixture.cwdOf(1), fixture.alpha.Path)
	}
	if len(fresh) != 3 || fresh[0] != alphaPrompt || fresh[1] != threadPrompt || !strings.Contains(fresh[2], "你是 telebrain 的協調者") {
		t.Fatalf("new session prompts = %q", fresh)
	}
	if record.ProjectID == nil || *record.ProjectID != fixture.alpha.ID || record.SystemPrompt == nil || *record.SystemPrompt != threadPrompt || record.AgentSessionID != "acp-2" {
		t.Fatalf("record = %+v", record)
	}
}

// Feature: /project switch none
//
//	Scenario: none（不分大小寫）清除專案綁定並回到大腦工作目錄（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 綁定專案 alpha 的主聊天 session
//	  When 呼叫 SwitchProject 切到 NONE
//	  Then 回「已切換到專案 none（已清除專案綁定） 並重建 session。」；紀錄的專案為空；新 session 的工作目錄是大腦工作目錄；不再送 alpha 提示詞
func Test_Brain_SwitchProject_None_ClearsBinding(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", Agent: text("fake"), ProjectID: &fixture.alpha.ID}, time.Now())
	_ = fixture.brain.Handle(t.Context(), message("ping"))

	reply := fixture.brain.SwitchProject(t.Context(), "1001", nil, "NONE")

	if reply != "已切換到專案 none（已清除專案綁定） 並重建 session。" {
		t.Fatalf("reply = %q", reply)
	}
	if fixture.cwdOf(0) != fixture.alpha.Path || fixture.cwdOf(1) != fixture.workdir || fixture.record(t, nil).ProjectID != nil {
		t.Fatalf("cwds %q %q, record %+v", fixture.cwdOf(0), fixture.cwdOf(1), fixture.record(t, nil))
	}
	if strings.Contains(strings.Join(promptsOf(fixture.fixture, 1), "\n"), alphaPrompt) {
		t.Fatalf("new session prompts = %q", promptsOf(fixture.fixture, 1))
	}
}

// Feature: /project switch
//
//	Scenario: 話題切換保留 agent，新 session 依序收到新專案與 thread 兩層提示詞且沒有開場說明（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 話題 11 綁定 agent cursor、專案 alpha，thread 提示詞 T
//	  When 切到 beta
//	  Then 用 cursor 解析 agent、紀錄的 agent 仍是 cursor、專案是 beta；新 session 只收到 beta 提示詞與 T（不再送 alpha 提示詞）
func Test_Brain_SwitchProject_Topic_KeepsAgentAndOrdersLayers(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	topic, prompt := "11", "T"
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", ThreadID: &topic, Agent: text("cursor"), ProjectID: &fixture.alpha.ID, SystemPrompt: &prompt}, time.Now())
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))
	fixture.resolver.names = nil

	reply := fixture.brain.SwitchProject(t.Context(), "1001", &topic, "beta")

	record := fixture.record(t, &topic)
	fresh := promptsOf(fixture.fixture, 1)
	if reply != "已切換到專案 beta 並重建 session。" || len(fresh) != 2 || fresh[0] != betaPrompt || fresh[1] != "T" {
		t.Fatalf("reply %q, new session prompts %q", reply, fresh)
	}
	if len(fixture.resolver.names) != 1 || fixture.resolver.names[0] != "cursor" || record.Agent == nil || *record.Agent != "cursor" || *record.ProjectID != fixture.beta.ID {
		t.Fatalf("resolved %v, record %+v", fixture.resolver.names, record)
	}
}

// Feature: /project switch
//
//	Scenario: 找不到或已停用的專案不改 session（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 綁定 alpha 的主聊天 session
//	  When 切到不存在的 ghost 與已停用的 off
//	  Then 回「找不到專案 "名稱"。」；舊 session 沒被關閉、沒有開新 session、紀錄的專案不變
func Test_Brain_SwitchProject_UnknownOrDisabled_ChangesNothing(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", Agent: text("fake"), ProjectID: &fixture.alpha.ID}, time.Now())
	_ = fixture.brain.Handle(t.Context(), message("ping"))

	unknown := fixture.brain.SwitchProject(t.Context(), "1001", nil, "ghost")
	disabled := fixture.brain.SwitchProject(t.Context(), "1001", nil, "off")

	if unknown != `找不到專案 "ghost"。` || disabled != `找不到專案 "off"。` {
		t.Fatalf("replies = %q, %q", unknown, disabled)
	}
	if len(fixture.backend.sessions) != 1 || fixture.backend.sessions[0].closed || *fixture.record(t, nil).ProjectID != fixture.alpha.ID {
		t.Fatalf("sessions %d, record %+v", len(fixture.backend.sessions), fixture.record(t, nil))
	}
}

// Feature: 新底層 session 的兩層提示詞
//
//	Scenario: 紀錄綁定專案且 resume 失敗時，新 session 以專案路徑開啟並依序收到專案、thread 提示詞再收到訊息（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 話題 11 的紀錄綁定 alpha 並有 thread 提示詞，resume 會失敗
//	  When 話題送出訊息
//	  Then 新 session 的工作目錄是專案路徑；依序收到 alpha 提示詞、thread 提示詞、帶前綴的訊息
func Test_Brain_Handle_NewSession_ReceivesProjectThenThreadPrompt(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	fixture.backend.resumeErr = errors.New("gone")
	topic, prompt := "11", threadPrompt
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", ThreadID: &topic, AgentSessionID: "acp-old", Agent: text("fake"), ProjectID: &fixture.alpha.ID, SystemPrompt: &prompt}, time.Now())

	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))

	fresh := promptsOf(fixture.fixture, 0)
	if fixture.cwdOf(0) != fixture.alpha.Path || len(fresh) != 3 || fresh[0] != alphaPrompt || fresh[1] != threadPrompt || fresh[2] != "[chat_id=1001 thread=11]\nping" {
		t.Fatalf("cwd %q, prompts %q", fixture.cwdOf(0), fresh)
	}
}

// Feature: 新底層 session 的兩層提示詞
//
//	Scenario: resume 成功時不重送提示詞，但仍以專案路徑恢復（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 話題 11 的紀錄綁定 alpha 並有 thread 提示詞，resume 會成功
//	  When 話題送出訊息
//	  Then 以 acp-old 恢復、工作目錄是專案路徑；agent 只收到帶前綴的訊息
func Test_Brain_Handle_ResumedSession_DoesNotResendPrompts(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	topic, prompt := "11", threadPrompt
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", ThreadID: &topic, AgentSessionID: "acp-old", Agent: text("fake"), ProjectID: &fixture.alpha.ID, SystemPrompt: &prompt}, time.Now())

	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))

	prompts := promptsOf(fixture.fixture, 0)
	if len(fixture.backend.resumed) != 1 || fixture.cwdOf(0) != fixture.alpha.Path || len(prompts) != 1 || prompts[0] != "[chat_id=1001 thread=11]\nping" {
		t.Fatalf("resumed %v, cwd %q, prompts %q", fixture.backend.resumed, fixture.cwdOf(0), prompts)
	}
}

// Feature: 專案綁定的後備
//
//	Scenario: 綁定的專案已不存在時退回大腦工作目錄，讀取失敗則回錯誤（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 紀錄綁定不存在的專案 99；之後專案庫讀取失敗
//	  When 主聊天送出訊息，再於另一個話題送出訊息
//	  Then 前者以大腦工作目錄開 session 且只收到開場說明與訊息；後者回傳錯誤、不開 session
func Test_Brain_Handle_MissingProject_FallsBackToWorkdir(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	missing := int64(99)
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", Agent: text("fake"), ProjectID: &missing}, time.Now())

	firstErr := fixture.brain.Handle(t.Context(), message("ping"))
	fixture.projects.FailWith = context.DeadlineExceeded
	topic := "12"
	other := int64(1)
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", ThreadID: &topic, Agent: text("fake"), ProjectID: &other}, time.Now())
	secondErr := fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))

	if firstErr != nil || fixture.cwdOf(0) != fixture.workdir || len(fixture.backend.sessions) != 1 {
		t.Fatalf("first: %v cwd %q sessions %d", firstErr, fixture.cwdOf(0), len(fixture.backend.sessions))
	}
	if secondErr == nil || !errors.Is(secondErr, context.DeadlineExceeded) {
		t.Fatalf("second error = %v", secondErr)
	}
}

// Feature: /system
//
//	Scenario: 設定、覆寫、清除 thread 提示詞；設定時立刻送到 live session，清除不送，agent 的回覆不會當成聊天訊息送出（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 話題 11 有 live session，agent 對提示詞排入一則 send_message 回覆
//	  When 設定「請簡短」、覆寫成「第二版」、再清除
//	  Then 回「system prompt 已更新。」兩次與「system prompt 已清除。」；live session 依序收到兩個提示詞且清除時沒有新的 prompt；紀錄的提示詞跟著變且 session id 不變；排入的回覆被丟棄、沒有新的聊天訊息
func Test_Brain_SetSystemPrompt_SetOverwriteClear(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	topic := "11"
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if prompt == "請簡短" || prompt == "第二版" {
			fixture.relay.Put("1001", &topic, "不該送出", "plain")
		}
		return nil
	}
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))
	operationsBefore := len(fixture.messenger.operations())
	idBefore := fixture.record(t, &topic).AgentSessionID

	first := fixture.brain.SetSystemPrompt(t.Context(), "1001", &topic, "請簡短")
	firstRecord := fixture.record(t, &topic)
	second := fixture.brain.SetSystemPrompt(t.Context(), "1001", &topic, "第二版")
	secondRecord := fixture.record(t, &topic)
	promptsBeforeClear := len(promptsOf(fixture.fixture, 0))
	cleared := fixture.brain.SetSystemPrompt(t.Context(), "1001", &topic, "")

	prompts := promptsOf(fixture.fixture, 0)
	if first != "system prompt 已更新。" || second != "system prompt 已更新。" || cleared != "system prompt 已清除。" {
		t.Fatalf("replies = %q %q %q", first, second, cleared)
	}
	if len(prompts) != promptsBeforeClear || prompts[len(prompts)-2] != "請簡短" || prompts[len(prompts)-1] != "第二版" {
		t.Fatalf("prompts = %q", prompts)
	}
	if firstRecord.SystemPrompt == nil || *firstRecord.SystemPrompt != "請簡短" || *secondRecord.SystemPrompt != "第二版" ||
		fixture.record(t, &topic).SystemPrompt != nil || firstRecord.AgentSessionID != idBefore {
		t.Fatalf("records = %+v %+v %+v", firstRecord, secondRecord, fixture.record(t, &topic))
	}
	if _, isQueued := fixture.relay.Pop("1001", &topic); isQueued || len(fixture.messenger.operations()) != operationsBefore {
		t.Fatalf("queued reply left over or chat operations grew: %d → %d", operationsBefore, len(fixture.messenger.operations()))
	}
}

// Feature: /system
//
//	Scenario: 沒有 live session 時先開 session 再送提示詞，之後的訊息不會重複送（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 話題 12 還沒有 session
//	  When 設定 thread 提示詞「請簡短」，再送出訊息
//	  Then 開了一個 session 並收到「請簡短」；紀錄存有提示詞；之後的訊息只多收到帶前綴的那則
func Test_Brain_SetSystemPrompt_OpensSessionWhenNoneIsLive(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	topic := "12"

	reply := fixture.brain.SetSystemPrompt(t.Context(), "1001", &topic, "請簡短")
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))

	prompts := promptsOf(fixture.fixture, 0)
	record := fixture.record(t, &topic)
	if reply != "system prompt 已更新。" || len(fixture.backend.sessions) != 1 || len(prompts) != 2 || prompts[0] != "請簡短" || prompts[1] != "[chat_id=1001 thread=12]\nping" {
		t.Fatalf("reply %q, sessions %d, prompts %q", reply, len(fixture.backend.sessions), prompts)
	}
	if record.SystemPrompt == nil || *record.SystemPrompt != "請簡短" || record.AgentSessionID != "acp-1" {
		t.Fatalf("record = %+v", record)
	}
}

// Feature: /agent 重建後的兩層提示詞
//
//	Scenario: 切換 agent 後新 session 先收到專案提示詞再收到 thread 提示詞，工作目錄仍是專案路徑（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 話題 11 綁定專案 alpha 並設定了 thread 提示詞，已有 live session
//	  When 切換到 cursor
//	  Then 新 session 的工作目錄是專案路徑；依序收到 alpha 提示詞、thread 提示詞；紀錄仍綁定 alpha
func Test_Brain_SwitchAgent_ResendsProjectThenThreadPrompt(t *testing.T) {
	fixture := newProjectFixture(t, nil)
	topic := "11"
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", ThreadID: &topic, Agent: text("fake"), ProjectID: &fixture.alpha.ID}, time.Now())
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))
	_ = fixture.brain.SetSystemPrompt(t.Context(), "1001", &topic, threadPrompt)

	reply := fixture.brain.SwitchAgent(t.Context(), "1001", &topic, "cursor")

	fresh := promptsOf(fixture.fixture, 1)
	if reply != switchedReply || fixture.cwdOf(1) != fixture.alpha.Path || len(fresh) != 2 || fresh[0] != alphaPrompt || fresh[1] != threadPrompt {
		t.Fatalf("reply %q, cwd %q, new session prompts %q", reply, fixture.cwdOf(1), fresh)
	}
	if record := fixture.record(t, &topic); record.ProjectID == nil || *record.ProjectID != fixture.alpha.ID {
		t.Fatalf("record = %+v", record)
	}
}
