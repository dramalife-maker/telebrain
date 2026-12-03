package brain_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	projectquery "telebrain/application/project/query"
	projectfake "telebrain/application/project/unit_test/fake"
	"telebrain/domain/project"
	"telebrain/domain/session"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/brain"
)

// accessFixture is a brain whose agent test lives in home and may access the projects with the ids.
func accessFixture(t *testing.T, home string, ids []int64, drafts []project.Draft, mutate func(*brain.Options)) *fixture {
	t.Helper()
	projects := projectfake.NewProjects()
	for _, draft := range drafts {
		if _, err := projects.Create(t.Context(), draft, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	id := int64(7)
	agents := map[string]settingsdomain.AgentConfig{"test": {ID: &id, Enabled: true, Projects: &ids}}
	return newFixture(t, func(options *brain.Options) {
		options.Brain.Agent, options.Agents, options.Home = "test", agents, fixedHome(home)
		options.AccessNote = brain.AccessNote(projectquery.NewListProjects(projects), agents)
		if mutate != nil {
			mutate(options)
		}
	})
}

var accessDrafts = []project.Draft{
	{Name: "crm", Path: `D:\work\crm`, Writable: true, Enabled: true, Description: "客戶\n系統"},
	{Name: "docs", Path: `D:\work\docs`, Enabled: true},
	{Name: "secret", Path: `D:\work\secret`, Enabled: true},
	{Name: "off", Path: `D:\work\off`},
}

// Feature: 新 session 的可存取專案提示
//
//	Scenario: 一則靜默提示列出可存取的啟用專案與記憶檔，其他專案不列（agent-session-home: New sessions are told their projects and memory file）
//	  Given agent test 可存取 crm（可寫）、docs（唯讀）與停用的 off；另有不在清單的 secret
//	  When 主對話開新 session
//	  Then 第一則提示列出 crm 可寫、docs 唯讀與路徑、說明，寫出記憶檔路徑與可以讀寫；沒有 secret 與 off；之後才是開場說明與訊息
//
// spectra-scenario: agent-session-home / Two projects listed
func Test_Brain_NewSession_IsToldItsProjectsAndMemory(t *testing.T) {
	home := t.TempDir()
	fixture := accessFixture(t, home, []int64{1, 2, 4}, accessDrafts, nil)
	fixture.queueReply("好", "plain")

	if err := fixture.brain.Handle(t.Context(), message("hi")); err != nil {
		t.Fatal(err)
	}

	prompts := promptsOf(fixture, 0)
	want := "你可以存取的專案：\n" +
		"- crm（可寫）D:\\work\\crm：客戶 系統\n" +
		"- docs（唯讀）D:\\work\\docs\n" +
		"你的記憶檔是 " + filepath.Join(home, ".brain", "MEMORY.md") + "，可以讀取與更新。"
	if len(prompts) != 3 || prompts[0] != want || strings.Contains(prompts[0], "secret") {
		t.Fatalf("prompts %q", prompts)
	}
}

// Feature: 新 session 的可存取專案提示
//
//	Scenario: 沒有可存取專案時照樣告知記憶檔；接續的 session 不再送（agent-session-home: New sessions are told their projects and memory file）
//	  Given 沒有可存取專案的 agent；話題 11 有可接續的紀錄
//	  When 主對話開新 session；話題 11 傳訊息
//	  Then 主對話第一則提示寫沒有可存取的專案與記憶檔；話題只收到使用者訊息
func Test_Brain_AccessNote_NoProjectsAndResume(t *testing.T) {
	home, topic := t.TempDir(), "11"
	fixture := accessFixture(t, home, nil, accessDrafts, nil)
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", ThreadID: &topic, AgentSessionID: "acp-old", Agent: text("test")}, time.Now())
	fixture.queueReply("好", "plain")

	_ = fixture.brain.Handle(t.Context(), message("hi"))
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))

	want := "你目前沒有可存取的專案。\n你的記憶檔是 " + filepath.Join(home, ".brain", "MEMORY.md") + "，可以讀取與更新。"
	main, resumed := promptsOf(fixture, 0), promptsOf(fixture, 1)
	if main[0] != want || len(resumed) != 1 || resumed[0] != "[chat_id=1001 thread=11]\nping" {
		t.Fatalf("main %q, resumed %q", main, resumed)
	}
}

// Feature: 建議討論的可存取專案提示
//
//	Scenario: 新的建議討論 session 收到專案提示但沒有開場說明；接續時不再送（advice-discussion-session: Advice sessions start without home context）
//	  Given 建議 7 的討論
//	  When 同一則建議傳兩次訊息
//	  Then 第一個 session 先收到專案提示再收到訊息；第二個（接續）只收到訊息
//
// spectra-scenario: advice-discussion-session / New session gets no memories
func Test_Brain_Discussion_NewSessionIsToldItsProjects(t *testing.T) {
	home := t.TempDir()
	fixture := accessFixture(t, home, []int64{2}, accessDrafts, func(options *brain.Options) { options.Advice = discussed() })
	fixture.adviceReplies()

	_ = fixture.brain.Handle(t.Context(), replyMessage("怎麼回"))
	_ = fixture.brain.Handle(t.Context(), replyMessage("再想想"))

	first, second := promptsOf(fixture, 0), promptsOf(fixture, 1)
	if len(first) != 2 || !strings.HasPrefix(first[0], "你可以存取的專案：\n- docs（唯讀）") || len(second) != 1 {
		t.Fatalf("first %q, second %q", first, second)
	}
}
