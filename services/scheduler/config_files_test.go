package scheduler_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"telebrain/domain/agent"
	"telebrain/domain/followup"
	"telebrain/services/brain"
)

// junction makes path a junction (a symbolic link elsewhere than Windows) to the folder target.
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

// Feature: 無人值守時家裡的 CLI 設定
//
//	Scenario: 排程與追蹤事項不能改家裡任何深度的 .claude、.agents、.cursor 與家裡的 .mcp.json，記憶仍可改，對話不受限（schedule-management: Agent schedule triggers execute via the catalog agent）
//	  Given 有可寫專案的 agent，家裡有 .claude、.agents 與指到它們的連結（一個在家裡、一個在可寫專案裡）
//	  When 排程與追蹤事項的閘門收到各種改檔請求，對話的閘門收到改設定檔與 skill
//	  Then 這些資料夾裡的任何檔案（含資料夾本身）與 .mcp.json 的任何寫法、經連結的路徑都拒絕並記稽核；記憶、名稱相近的資料夾、別處的同名檔放行；對話的閘門放行
func Test_Unattended_ConfigurationFilesOfTheHomeAreKept(t *testing.T) {
	for name, existing := range map[string]bool{"files exist": true, "files are new": false} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			_, writable := f.addProject(t, "crm", true, true)
			configuration := filepath.Join(f.home, ".claude")
			if err := os.MkdirAll(filepath.Join(configuration, "skills", "x"), 0o750); err != nil {
				t.Fatal(err)
			}
			if existing {
				for _, file := range []string{filepath.Join(configuration, "settings.json"), filepath.Join(configuration, "settings.local.json"), filepath.Join(f.home, ".mcp.json")} {
					if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			junction(t, configuration, filepath.Join(f.home, "alias"))
			shared := filepath.Join(f.home, ".agents")
			if err := os.MkdirAll(shared, 0o750); err != nil {
				t.Fatal(err)
			}
			junction(t, shared, filepath.Join(writable, "linked-agents"))
			junction(t, configuration, filepath.Join(writable, "linked"))
			deep := filepath.Join(f.home, "sub", ".claude")
			if err := os.MkdirAll(deep, 0o750); err != nil {
				t.Fatal(err)
			}
			junction(t, deep, filepath.Join(writable, "linked-deep"))
			f.putAgentSchedule()
			f.putFollowup(followup.Followup{})
			f.scheduler().Tick(t.Context())

			edit := func(path string) agent.PermissionAsk {
				return agent.PermissionAsk{Kind: "edit", Title: "Edit", Paths: []string{path}}
			}
			in := func(root string, parts ...string) string { return filepath.Join(append([]string{root}, parts...)...) }
			refused := map[string]agent.PermissionAsk{
				"settings":                 edit(in(configuration, "settings.json")),
				"local settings":           edit(in(configuration, "settings.local.json")),
				"mcp":                      edit(in(f.home, ".mcp.json")),
				"relative":                 edit(filepath.Join(".claude", "settings.json")),
				"another letter case":      edit(in(f.home, ".CLAUDE", "Settings.JSON")),
				"trailing dot":             edit(in(configuration, "settings.local.json") + "."),
				"trailing space":           edit(in(f.home, ".mcp.json") + " "),
				"data stream":              edit(in(f.home, ".mcp.json") + "::$DATA"),
				"dot on the folder":        edit(f.home + string(filepath.Separator) + ".claude." + string(filepath.Separator) + "settings.json"),
				"link in the home":         edit(in(f.home, "alias", "settings.json")),
				"link in a project":        edit(in(writable, "linked", "settings.local.json")),
				"one of two targets":       {Kind: "edit", Title: "Edit", Paths: []string{in(f.home, "notes.md"), in(f.home, ".mcp.json")}},
				"notebook tool":            {Kind: "other", Title: "NotebookEdit", Paths: []string{in(configuration, "settings.json")}},
				"delete":                   {Kind: "delete", Title: "rm", Paths: []string{in(f.home, ".mcp.json")}},
				"move onto the folder":     {Kind: "move", Title: "mv", Paths: []string{in(f.home, "prepared"), configuration}},
				"delete the folder":        {Kind: "delete", Title: "rm", Paths: []string{configuration}},
				"move the linked settings": {Kind: "move", Title: "mv", Paths: []string{in(f.home, "alias", "settings.json"), in(f.home, "x")}},
				"skill":                    edit(in(configuration, "skills", "x", "SKILL.md")),
				"hook script":              edit(in(configuration, "hooks", "x.js")),
				"subagent":                 edit(in(configuration, "agents", "y.md")),
				"skill of .agents":         edit(in(shared, "skills", "x", "SKILL.md")),
				"skill through the link":   edit(in(f.home, "alias", "skills", "x", "SKILL.md")),
				".agents through a link":   edit(in(writable, "linked-agents", "skills", "x", "SKILL.md")),
				".agents in other letters": edit(in(f.home, ".Agents", "y.md")),
				"removing a skill":         {Kind: "delete", Title: "rm", Paths: []string{in(configuration, "skills", "x", "SKILL.md")}},
				"delete .agents":           {Kind: "delete", Title: "rm", Paths: []string{shared}},
				"skill below the home":     edit(in(f.home, "sub", ".claude", "skills", "x", "SKILL.md")),
				".agents below the home":   edit(in(f.home, "a", "b", ".agents", "y.md")),
				"cursor hooks":             edit(in(f.home, ".cursor", "hooks.json")),
				"cursor below the home":    edit(in(f.home, "sub", ".Cursor.", "rules", "r.md")),
				"deep folder via a link":   edit(in(writable, "linked-deep", "settings.json")),
				"delete a deep folder":     {Kind: "delete", Title: "rm", Paths: []string{deep}},
			}
			allowed := map[string]agent.PermissionAsk{
				"memory":                    edit(in(f.home, ".brain", "MEMORY.md")),
				"a folder with a near name": edit(in(f.home, ".claude-notes", "a.md")),
				"same name elsewhere":       edit(in(f.home, "settings.json")),
				"mcp file below the home":   edit(in(f.home, "sub", ".mcp.json")),
				"settings of a project":     edit(in(writable, ".claude", "settings.json")),
				"notes below the home":      edit(in(f.home, "sub", "notes.md")),
				"a deeper near name":        edit(in(f.home, "sub", ".cursor-notes", "a.md")),
				"cursor rules of a project": edit(in(writable, ".cursor", "hooks.json")),
				"reading the settings":      {Kind: "read", Title: "Read", Paths: []string{in(configuration, "settings.json")}},
			}
			if len(f.backend.sessions) != 2 {
				t.Fatalf("sessions %d", len(f.backend.sessions))
			}
			for run, opened := range f.backend.sessions {
				for label, ask := range refused {
					before := f.auditLines(t)
					if opened.options.Gate.Allow(t.Context(), ask) || f.auditLines(t) != before+1 {
						t.Errorf("run %d, %s: must be refused and audited once (%d lines)", run, label, f.auditLines(t)-before)
					}
				}
				for label, ask := range allowed {
					if !opened.options.Gate.Allow(t.Context(), ask) {
						t.Errorf("run %d, %s: must be allowed", run, label)
					}
				}
			}
			conversation := brain.NewHomeGate(f.home, f.accessible, f.listProjects(), nil)
			for _, path := range []string{in(configuration, "settings.json"), in(configuration, "skills", "x", "SKILL.md")} {
				if !conversation.Allow(t.Context(), edit(path)) {
					t.Errorf("a conversation must still be able to edit %s", path)
				}
			}
		})
	}
}
