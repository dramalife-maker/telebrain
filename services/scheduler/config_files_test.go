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

// Feature: 無人值守時家裡的 CLI 設定檔
//
//	Scenario: 排程與追蹤事項不能改家裡會讓 CLI 執行指令或載入 MCP 的設定檔，記憶與 skill 仍可改，對話不受限（schedule-management: Agent schedule triggers execute via the catalog agent）
//	  Given 有可寫專案的 agent，家裡有 .claude 與指到它的連結（一個在家裡、一個在可寫專案裡）
//	  When 排程與追蹤事項的閘門收到各種改檔請求，對話的閘門收到改 .claude\settings.json
//	  Then 三個設定檔的任何寫法與經連結的路徑、刪除或搬動 .claude 資料夾都拒絕並記稽核；記憶、skill、別處的同名檔放行；對話的閘門放行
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
			junction(t, configuration, filepath.Join(writable, "linked"))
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
			}
			allowed := map[string]agent.PermissionAsk{
				"memory":                   edit(in(f.home, ".brain", "MEMORY.md")),
				"skill":                    edit(in(configuration, "skills", "x", "SKILL.md")),
				"skill through the link":   edit(in(f.home, "alias", "skills", "x", "SKILL.md")),
				"same name elsewhere":      edit(in(f.home, "settings.json")),
				"mcp file below the home":  edit(in(f.home, "sub", ".mcp.json")),
				"settings of a project":    edit(in(writable, ".claude", "settings.json")),
				"reading the settings":     {Kind: "read", Title: "Read", Paths: []string{in(configuration, "settings.json")}},
				"removing a skill's files": {Kind: "delete", Title: "rm", Paths: []string{in(configuration, "skills", "x", "SKILL.md")}},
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
			if !conversation.Allow(t.Context(), edit(in(configuration, "settings.json"))) {
				t.Error("a conversation must still be able to edit the settings of its home")
			}
		})
	}
}
