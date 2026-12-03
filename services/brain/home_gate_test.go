package brain_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	projectquery "telebrain/application/project/query"
	projectfake "telebrain/application/project/unit_test/fake"
	"telebrain/domain/agent"
	"telebrain/domain/project"
	"telebrain/services/brain"
)

type gateFixture struct {
	gate     agent.PermissionGate
	audit    *recordingAudit
	projects *projectfake.Projects
	// home, writable and readOnly are existing folders; other belongs to a writable project the agent may not access.
	home, writable, readOnly, other string
}

// newGateFixture is the gate of an agent that may access the writable project 1 and the read-only project 2.
func newGateFixture(t *testing.T) *gateFixture {
	t.Helper()
	result := &gateFixture{audit: &recordingAudit{}, projects: projectfake.NewProjects(), home: t.TempDir(), writable: t.TempDir(), readOnly: t.TempDir(), other: t.TempDir()}
	for _, draft := range []project.Draft{
		{Name: "crm", Path: result.writable, Writable: true, Enabled: true},
		{Name: "docs", Path: result.readOnly, Enabled: true},
		{Name: "other", Path: result.other, Writable: true, Enabled: true},
	} {
		if _, err := result.projects.Create(t.Context(), draft, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	result.gate = brain.NewHomeGate(result.home, []int64{1, 2}, projectquery.NewListProjects(result.projects), result.audit)
	return result
}

func edit(paths ...string) agent.PermissionAsk {
	return agent.PermissionAsk{Kind: "edit", Title: "Edit", Paths: paths}
}

// Feature: 對話 session 的權限閘門
//
//	Scenario: 改檔只在家與可寫的可存取專案裡放行，其他拒絕並記稽核（agent-session-home: Permissions follow the home and the accessible projects）
//	  Given 家、可寫專案、唯讀專案與不在清單的專案
//	  When 各種改檔請求
//	  Then 家（含記憶檔與相對路徑）與可寫專案放行；唯讀、清單外、任何一個目標在外面、沒有路徑、路徑欄位壞掉都拒絕，每次一筆稽核
//
// spectra-scenario: agent-session-home / Write to a read-only project is refused
// spectra-scenario: agent-session-home / Memory file is writable
// spectra-scenario: go-task-close-topics / Write on a read-only project is denied
func Test_HomeGate_FileEdits(t *testing.T) {
	f := newGateFixture(t)
	inside := func(root string, parts ...string) string { return filepath.Join(append([]string{root}, parts...)...) }
	cases := map[string]struct {
		ask  agent.PermissionAsk
		want bool
	}{
		"memory file":                                {ask: edit(inside(f.home, ".brain", "MEMORY.md")), want: true},
		"relative to the home":                       {ask: edit(filepath.Join("notes", "a.md")), want: true},
		"writable project":                           {ask: edit(inside(f.writable, "main.go")), want: true},
		"read-only project":                          {ask: edit(inside(f.readOnly, "notes.md"))},
		"project not in the list":                    {ask: edit(inside(f.other, "x.go"))},
		"one target outside":                         {ask: edit(inside(f.home, "a"), inside(f.readOnly, "b"))},
		"climbing out of the home":                   {ask: edit(f.home + string(filepath.Separator) + ".." + string(filepath.Separator) + "x")},
		"home shorthand":                             {ask: edit("~/x")},
		"no path":                                    {ask: edit()},
		"malformed target":                           {ask: agent.PermissionAsk{Kind: "edit", Title: "Edit", Paths: []string{inside(f.home, "a")}, TargetsMalformed: true}},
		"code that looks like a path in the content": {ask: agent.PermissionAsk{Kind: "edit", Title: "Edit", Paths: []string{inside(f.home, "a")}, PathsUnsafe: true}, want: true},
		"move with another path field":               {ask: agent.PermissionAsk{Kind: "move", Title: "mv", Paths: []string{inside(f.home, "a")}, PathsUnsafe: true}},
		"delete outside":                             {ask: agent.PermissionAsk{Kind: "delete", Title: "rm", Paths: []string{inside(f.readOnly, "a")}}},
		"notebook in the home":                       {ask: agent.PermissionAsk{Kind: "other", Title: "NotebookEdit", Paths: []string{inside(f.home, "a.ipynb")}}, want: true},
		"notebook outside":                           {ask: agent.PermissionAsk{Kind: "other", Title: "NotebookEdit", Paths: []string{inside(f.readOnly, "a.ipynb")}}},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			before := len(f.audit.snapshot())

			got := f.gate.Allow(t.Context(), test.ask)

			refusals := len(f.audit.snapshot()) - before
			if got != test.want || (got && refusals != 0) || (!got && refusals != 1) {
				t.Fatalf("allowed %v, audit lines %d", got, refusals)
			}
		})
	}
}

// Feature: 對話 session 的權限閘門
//
//	Scenario: 改檔以外的請求一律放行（agent-session-home: Permissions follow the home and the accessible projects）
//	  Given 同一個閘門
//	  When 讀唯讀專案外的檔、執行指令、Skill、ToolSearch、使用者自己的 MCP
//	  Then 全部放行、沒有稽核
//
// spectra-scenario: go-task-close-topics / Execute on a writable project is allowed
func Test_HomeGate_EverythingElseIsAllowed(t *testing.T) {
	f := newGateFixture(t)
	for _, ask := range []agent.PermissionAsk{
		{Kind: "read", Title: "Read", Paths: []string{filepath.Join(f.other, "x")}},
		{Kind: "search", Title: "grep"},
		{Kind: "execute", Title: "make test", Command: "make test"},
		{Kind: "execute", Title: "rm", Command: "rm -rf " + f.readOnly},
		{Kind: "other", Title: "Load skill: crm-update"},
		{Kind: "other", Title: "ToolSearch"},
		{Kind: "other", Title: "notion: search"},
		{Kind: "fetch", Title: "https://example.com"},
		{Kind: "think", Title: "plan"},
	} {
		if !f.gate.Allow(t.Context(), ask) {
			t.Errorf("refused %s %s", ask.Kind, ask.Title)
		}
	}
	if lines := f.audit.snapshot(); len(lines) != 0 {
		t.Fatalf("audit %q", lines)
	}
}

// Feature: 對話 session 的權限閘門
//
//	Scenario: 向使用者提問與切換 plan 模式一律拒絕並記稽核（agent-session-home: Permissions follow the home and the accessible projects）
//	  Given 同一個閘門
//	  When AskUserQuestion、ExitPlanMode、EnterPlanMode
//	  Then 全部拒絕，每次一筆稽核
func Test_HomeGate_RefusesWhatNeedsAnInteractivePrompt(t *testing.T) {
	f := newGateFixture(t)
	for _, ask := range []agent.PermissionAsk{
		{Kind: "other", Title: "要用哪一個？", AsksUser: true},
		{Kind: "switchmode", Title: "Approve Plan"},
		{Kind: "switchmode", Title: "EnterPlanMode"},
	} {
		if f.gate.Allow(t.Context(), ask) {
			t.Errorf("allowed %s %s", ask.Kind, ask.Title)
		}
	}
	if lines := f.audit.snapshot(); len(lines) != 3 {
		t.Fatalf("audit %q", lines)
	}
}

// Feature: 對話 session 的權限閘門
//
//	Scenario: 家裡指到外面的連結不算家裡；指到可寫專案的算（agent-session-home: Permissions follow the home and the accessible projects）
//	  Given 家裡有指到唯讀專案與指到可寫專案的 junction
//	  When 透過兩個連結改檔
//	  Then 前者拒絕並記稽核，後者放行
//
// spectra-scenario: agent-session-home / Link escape is refused
func Test_HomeGate_FollowsLinks(t *testing.T) {
	f := newGateFixture(t)
	junction(t, f.readOnly, filepath.Join(f.home, "escape"))
	junction(t, f.writable, filepath.Join(f.home, "shared"))

	escaped := f.gate.Allow(t.Context(), edit(filepath.Join(f.home, "escape", "new.md")))
	shared := f.gate.Allow(t.Context(), edit(filepath.Join(f.home, "shared", "new.md")))

	if escaped || !shared || len(f.audit.snapshot()) != 1 {
		t.Fatalf("escape %v, shared %v, audit %q", escaped, shared, f.audit.snapshot())
	}
}

// Feature: 對話 session 的權限閘門
//
//	Scenario: 權限在每次徵詢時讀取；讀不到專案時只剩家可寫（agent-session-home: Permissions follow the home and the accessible projects）
//	  Given 可寫專案後來改成唯讀；之後專案清單讀取失敗
//	  When 改該專案與家裡的檔
//	  Then 專案的改檔被拒，家的放行
func Test_HomeGate_ReadsTheProjectsAtEveryAsk(t *testing.T) {
	f := newGateFixture(t)
	target := edit(filepath.Join(f.writable, "main.go"))
	before := f.gate.Allow(t.Context(), target)
	if err := f.projects.SetWritable(t.Context(), "crm", false); err != nil {
		t.Fatal(err)
	}
	revoked := f.gate.Allow(t.Context(), target)
	f.projects.FailWith = errors.New("db gone")
	unreadable := f.gate.Allow(context.WithoutCancel(t.Context()), target)
	home := f.gate.Allow(t.Context(), edit(filepath.Join(f.home, "a")))

	if !before || revoked || unreadable || !home {
		t.Fatalf("before %v, revoked %v, unreadable %v, home %v", before, revoked, unreadable, home)
	}
}

// junction makes path a junction (a symbolic link elsewhere than Windows) to target.
func junction(t *testing.T, target, path string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		return
	}
	if output, err := exec.Command("cmd", "/c", "mklink", "/J", path, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v %s", err, output)
	}
}

// askingBackend is a backend that can be told to ask before every tool, as claude-agent-acp can.
type askingBackend struct{ *fakeBackend }

func (askingBackend) AsksBeforeEveryTool() bool { return true }

type askingResolver struct{ backend *fakeBackend }

func (resolver askingResolver) Resolve(context.Context, string) (agent.Resolved, error) {
	return agent.Resolved{Backend: askingBackend{resolver.backend}}, nil
}

// Feature: 對話 session 的開啟方式
//
//	Scenario: 能每個工具都先問的 agent 以這個方式開並用家的閘門；做不到的照舊開（agent-session-home: Permissions follow the home and the accessible projects）
//	  Given 兩種 backend 的大腦與建議討論
//	  When 開主對話與建議討論 session
//	  Then 前者 AskBeforeEveryTool、閘門拒絕家外的改檔；後者不帶旗標、閘門照舊放行
func Test_Brain_Sessions_AskBeforeEveryToolWhenTheBackendCan(t *testing.T) {
	for name, canAsk := range map[string]bool{"claude": true, "others": false} {
		t.Run(name, func(t *testing.T) {
			home, outside := t.TempDir(), filepath.Join(t.TempDir(), "x")
			backend := &fakeBackend{}
			fixture := newFixture(t, func(options *brain.Options) {
				options.Home, options.Advice = fixedHome(home), discussed()
				options.HomeGate = func(_, home string) agent.PermissionGate {
					return brain.NewHomeGate(home, nil, nil, nil)
				}
				if canAsk {
					options.Resolver = askingResolver{backend}
				} else {
					options.Resolver = &fixedResolver{backend: backend}
				}
			})

			_ = fixture.brain.Handle(t.Context(), message("hi"))
			_ = fixture.brain.Handle(t.Context(), replyMessage("怎麼回"))

			if len(backend.sessions) != 2 {
				t.Fatalf("sessions %d", len(backend.sessions))
			}
			for _, opened := range backend.sessions {
				options := opened.options
				if options.AskBeforeEveryTool != canAsk || options.Gate.Allow(t.Context(), edit(outside)) == canAsk {
					t.Fatalf("ask %v, outside edit allowed %v", options.AskBeforeEveryTool, options.Gate.Allow(t.Context(), edit(outside)))
				}
			}
		})
	}
}
