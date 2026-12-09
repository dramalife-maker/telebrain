package scheduler_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"telebrain/domain/agent"
	"telebrain/domain/followup"
	"telebrain/domain/project"
	"telebrain/domain/schedule"
)

// addProject registers an enabled project in a new folder and returns its id and folder. accessible puts it in the
// list of the agent fake.
func (f *fixture) addProject(t *testing.T, name string, writable, accessible bool) (int64, string) {
	t.Helper()
	folder := t.TempDir()
	id, err := f.projects.Create(t.Context(), project.Draft{Name: name, Path: folder, Writable: writable, Enabled: true}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if accessible {
		f.accessible = append(f.accessible, id)
	}
	return id, folder
}

func (f *fixture) putAgentSchedule() {
	f.put(schedule.Schedule{ID: 1, Title: "t", Kind: "agent", Prompt: "做", Cron: "0 9 * * *", IsRecurring: true, NextRun: at("2026-08-01 01:00"), AgentType: text("fake")})
}

// Feature: 無人值守的 agent 執行
//
//	Scenario: 排程與追蹤事項在 agent 的家執行，開場附可存取專案與記憶檔；能每個工具都先問的 agent 以這個方式開（schedule-management: Agent schedule triggers execute via the catalog agent；async-mcp-followup: Due followups run a fresh short-lived agent）
//	  Given agent fake 的家與可存取的可寫專案 crm，另有不在清單的 secret
//	  When 到期的排程與追蹤事項各跑一次
//	  Then 兩個 session 的 cwd 都是家；prompt 列出 crm 與路徑、可寫、記憶檔，沒有 secret，原本的 briefing 在前、使用者的 prompt 在最後；只有能先問的 backend 帶 AskBeforeEveryTool
//
// spectra-scenario: schedule-management / Agent schedule runs in the agent home
// spectra-scenario: async-mcp-followup / Followup runs in the agent home
func Test_Unattended_RunsInTheAgentHomeAndIsTold(t *testing.T) {
	for name, asks := range map[string]bool{"asks every tool": true, "others": false} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.resolver.asks = asks
			_, folder := f.addProject(t, "crm", true, true)
			f.addProject(t, "secret", true, false)
			f.putAgentSchedule()
			f.putFollowup(followup.Followup{})

			f.scheduler().Tick(t.Context())

			if len(f.backend.sessions) != 2 || len(f.backend.prompts) != 2 {
				t.Fatalf("sessions %d, prompts %q", len(f.backend.sessions), f.backend.prompts)
			}
			for index, opened := range f.backend.sessions {
				if opened.options.Cwd != f.home || opened.options.AskBeforeEveryTool != asks {
					t.Errorf("session %d: cwd %q, ask %v", index, opened.options.Cwd, opened.options.AskBeforeEveryTool)
				}
			}
			for _, prompt := range f.backend.prompts {
				for _, want := range []string{"- crm（可寫）" + folder, filepath.Join(f.home, ".brain", "MEMORY.md")} {
					if !strings.Contains(prompt, want) {
						t.Errorf("prompt lacks %q: %q", want, prompt)
					}
				}
				endsWithTheirPrompt := strings.HasSuffix(prompt, "---\n\n做") || strings.HasSuffix(prompt, "---\n\n看 pipeline")
				if strings.Contains(prompt, "secret") || !strings.HasPrefix(prompt, "這是") || !endsWithTheirPrompt {
					t.Errorf("prompt = %q", prompt)
				}
			}
		})
	}
}

// Feature: 無人值守的 agent 執行
//
//	Scenario: 家無法使用時不開 session，排程與追蹤事項各自回報失敗（schedule-management: Agent schedule triggers execute via the catalog agent）
//	  Given agent fake 的家不是資料夾
//	  When 到期的排程與追蹤事項各跑一次
//	  Then 沒有 session；聊天收到排程的「觸發失敗」與追蹤事項的「執行失敗」，都帶原因
func Test_Unattended_UnusableHomeIsReported(t *testing.T) {
	f := newFixture(t)
	f.homeErr = errors.New("家不是資料夾")
	f.putAgentSchedule()
	f.putFollowup(followup.Followup{})

	f.scheduler().Tick(t.Context())

	texts := strings.Join(f.messenger.texts(), "|")
	if len(f.backend.sessions) != 0 || !strings.Contains(texts, "排程 S-1（t）觸發失敗：\n家不是資料夾") || !strings.Contains(texts, "followup F-1（查 CI）執行失敗：家不是資料夾") {
		t.Fatalf("sessions %d, sent %q", len(f.backend.sessions), texts)
	}
}

// Feature: 無人值守的權限
//
// spectra-scenario: go-schedules / Other server is allowed in a schedule
//
//	Scenario: 讀取放行；改檔限家與可寫的可存取專案；有可寫專案才能跑指令；MCP 全部放行；提問、切換模式與其他沒有種類的內建工具拒絕；拒絕都記稽核（schedule-management: Agent schedule triggers execute via the catalog agent）
//	  Given 沒有專案、只有唯讀專案（另有不在清單的可寫專案）、有可寫專案三種 agent
//	  When 排程與追蹤事項的閘門收到各種請求
//	  Then 指令只在有可寫的可存取專案時放行；改檔只在家與該專案放行；telebrain 與擁有者自己的 MCP、讀取、ToolSearch、Skill 放行；其他沒有種類的內建工具、AskUserQuestion、EnterPlanMode、ExitPlanMode 拒絕
func Test_Unattended_PermissionTable(t *testing.T) {
	for name, mode := range map[string]struct{ writable, readOnly bool }{
		"no project":        {},
		"read-only project": {readOnly: true},
		"writable project":  {writable: true, readOnly: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			_, unlisted := f.addProject(t, "unlisted", true, false)
			var writable, readOnly string
			if mode.writable {
				_, writable = f.addProject(t, "crm", true, true)
			} else {
				writable = filepath.Join(unlisted, "crm")
			}
			if mode.readOnly {
				_, readOnly = f.addProject(t, "docs", false, true)
			} else {
				readOnly = filepath.Join(unlisted, "docs")
			}
			f.putAgentSchedule()
			f.putFollowup(followup.Followup{})
			f.scheduler().Tick(t.Context())

			edit := func(root string) agent.PermissionAsk {
				return agent.PermissionAsk{Kind: "edit", Title: "Edit", Paths: []string{filepath.Join(root, "a.go")}}
			}
			table := []struct {
				name string
				ask  agent.PermissionAsk
				want bool
			}{
				{"listed mcp", agent.PermissionAsk{Kind: "other", Title: "telebrain: send_message"}, true},
				{"owner mcp", agent.PermissionAsk{Kind: "other", Title: "notion: search", MCPServer: "notion"}, true},
				{"owner mcp in the prefix form", agent.PermissionAsk{Kind: "other", Title: "mcp__notion__search"}, true},
				{"attached server in the colon form", agent.PermissionAsk{Kind: "other", Title: "telebrain: project_propose"}, true},
				{"attached server in the cursor form", agent.PermissionAsk{Kind: "other", Title: "telebrain-project_propose: project_propose"}, true},
				{"colon title of no attached server", agent.PermissionAsk{Kind: "other", Title: "notion: search"}, false},
				{"owner mcp with a command input", agent.PermissionAsk{Kind: "other", Title: "ssh: execute", MCPServer: "ssh", Command: "ls"}, true},
				{"built-in tool with a command input", agent.PermissionAsk{Kind: "other", Title: "Monitor", Command: "ls"}, false},
				{"unknown tool", agent.PermissionAsk{Kind: "other", Title: "CronCreate"}, false},
				{"no kind", agent.PermissionAsk{Title: "mystery"}, false},
				{"tool search", agent.PermissionAsk{Kind: "other", Title: "ToolSearch"}, true},
				{"skill", agent.PermissionAsk{Kind: "other", Title: "Load skill: crm"}, true},
				{"read", agent.PermissionAsk{Kind: "read", Title: "Read", Paths: []string{filepath.Join(unlisted, "x")}}, true},
				{"command named like a listed tool", agent.PermissionAsk{Kind: "execute", Title: "send_message", Command: "send_message"}, mode.writable},
				{"search", agent.PermissionAsk{Kind: "search", Title: "grep"}, true},
				{"fetch", agent.PermissionAsk{Kind: "fetch", Title: "https://example.com"}, true},
				{"think", agent.PermissionAsk{Kind: "think", Title: "plan"}, true},
				{"command", agent.PermissionAsk{Kind: "execute", Title: "make test", Command: "make test"}, mode.writable},
				{"edit home", edit(f.home), true},
				{"edit writable", edit(writable), mode.writable},
				{"edit read-only", edit(readOnly), false},
				{"edit unlisted", edit(unlisted), false},
				{"edit without a path", agent.PermissionAsk{Kind: "edit", Title: "Edit"}, false},
				{"delete outside", agent.PermissionAsk{Kind: "delete", Title: "rm", Paths: []string{filepath.Join(unlisted, "a")}}, false},
				{"notebook outside", agent.PermissionAsk{Kind: "other", Title: "NotebookEdit", Paths: []string{filepath.Join(unlisted, "a.ipynb")}}, false},
				{"question", agent.PermissionAsk{Kind: "other", Title: "要用哪一個？", AsksUser: true}, false},
				{"enter plan mode", agent.PermissionAsk{Kind: "switchmode", Title: "EnterPlanMode"}, false},
				{"exit plan mode", agent.PermissionAsk{Kind: "switchmode", Title: "Approve Plan"}, false},
				{"unknown kind", agent.PermissionAsk{Kind: "mystery", Title: "x"}, false},
			}
			if len(f.backend.sessions) != 2 {
				t.Fatalf("sessions %d", len(f.backend.sessions))
			}
			for run, opened := range f.backend.sessions {
				for _, test := range table {
					before := f.auditLines(t)
					got := opened.options.Gate.Allow(t.Context(), test.ask)
					audited := f.auditLines(t) - before
					if got != test.want || (got && audited != 0) || (!got && audited != 1) {
						t.Errorf("run %d, %s: allowed %v, audit lines %d", run, test.name, got, audited)
					}
				}
			}
		})
	}
}
