package brain_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"telebrain/domain/agent"
	"telebrain/services/brain"
)

// writeFiles creates the named files, given with slashes, under root.
func writeFiles(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// linkDirectory makes link lead to the directory target: a junction on Windows, which needs no privilege, else a
// symbolic link.
func linkDirectory(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v: %s", err, output)
		}
		t.Cleanup(func() { _ = os.Remove(link) })
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// permissionCase is one ask and whether the gate must allow it.
type permissionCase struct {
	name    string
	ask     agent.PermissionAsk
	allowed bool
}

func readOf(path string) agent.PermissionAsk {
	return agent.PermissionAsk{Kind: "read", Title: "Read", Paths: []string{path}}
}

func searchOf(path, filter string) agent.PermissionAsk {
	return agent.PermissionAsk{Kind: "search", Title: "Grep", Paths: []string{path}, Glob: filter}
}

// askDuringTheDiscussion asks every case while the discussion turn of fixture runs and returns the gate of the session.
func askDuringTheDiscussion(t *testing.T, target *fixture, cases []permissionCase) agent.PermissionGate {
	t.Helper()
	var sessionGate agent.PermissionGate
	target.backend.script = func(ctx context.Context, active *fakeSession, prompt string) error {
		if !strings.Contains(prompt, "[外部參考：") {
			return nil
		}
		sessionGate = active.options.Gate
		for _, test := range cases {
			if got := sessionGate.Allow(ctx, test.ask); got != test.allowed {
				t.Errorf("%s: allowed = %v, want %v", test.name, got, test.allowed)
			}
		}
		return nil
	}
	if err := target.brain.Handle(t.Context(), replyMessage("補一句：請讀專案")); err != nil {
		t.Fatal(err)
	}
	if sessionGate == nil {
		t.Fatal("the discussion turn never ran")
	}
	return sessionGate
}

func refusals(cases []permissionCase) int {
	count := 0
	for _, test := range cases {
		if !test.allowed {
			count++
		}
	}
	return count
}

// secretProject is a project folder with ordinary files, secret files and two links.
func secretProject(t *testing.T, root string) (outside string) {
	t.Helper()
	outside = t.TempDir()
	writeFiles(t, root, "README.md", "src/main.go", "telebrain.db", "web/.env", "data/account.session", "logs/app.txt", "docs/guide.md")
	writeFiles(t, outside, "elsewhere.txt", "other.db")
	linkDirectory(t, filepath.Join(root, "logs"), filepath.Join(root, "docs", "history"))
	linkDirectory(t, outside, filepath.Join(root, "docs", "shared"))
	linkDirectory(t, filepath.Join(outside, "missing"), filepath.Join(root, "docs", "gone"))
	// a link whose own name is secret and that leads to ordinary files
	linkDirectory(t, filepath.Join(root, "src"), filepath.Join(root, "docs", "webview"))
	// two links that lead to each other
	linkDirectory(t, filepath.Join(root, "docs", "loop-b"), filepath.Join(root, "docs", "loop-a"))
	linkDirectory(t, filepath.Join(root, "docs", "loop-a"), filepath.Join(root, "docs", "loop-b"))
	return outside
}

// Feature: 不可信回合讀不到機密檔
//
//	Scenario: 沒有綁定專案的討論回合：專案內的機密檔讀不到也搜不到，一般檔案照常（go-inbox-advice: Untrusted turns cannot read secret files）
//	  Given 已啟用專案的資料夾裡有一般檔案、資料庫、.env、session、logs，以及指向 logs 與專案外的資料夾連結
//	  When 討論回合徵詢讀取與搜尋
//	  Then 一般檔案與不涵蓋機密檔的搜尋放行；機密檔、涵蓋機密檔的搜尋、經連結指向機密檔或專案外的路徑被拒，每次拒絕寫一行稽核；回合結束後照一般規則
//
// spectra-scenario: go-inbox-advice / Database inside a registered project
// spectra-scenario: go-inbox-advice / Ordinary source file still readable
// spectra-scenario: go-inbox-advice / Normal turn unaffected
func Test_Brain_AdviceTurn_RefusesSecretFilesInAProject(t *testing.T) {
	root := t.TempDir()
	secretProject(t, root)
	in := func(name string) string { return filepath.Join(root, filepath.FromSlash(name)) }
	cases := []permissionCase{
		{"read the readme", readOf(in("README.md")), true},
		{"read a source file", readOf(in("src/main.go")), true},
		{"read a file that does not exist", readOf(in("src/new.go")), true},
		{"read the database", readOf(in("telebrain.db")), false},
		{"read the database in capitals", readOf(in("TELEBRAIN.DB")), false},
		{"read the database with a trailing dot", readOf(in("telebrain.db") + "."), false},
		{"read the environment file", readOf(in("web/.env")), false},
		{"read the session", readOf(in("data/account.session")), false},
		{"read a log", readOf(in("logs/app.txt")), false},
		{"read through a link to the logs", readOf(in("docs/history/app.txt")), false},
		{"read through a link out of the project", readOf(in("docs/shared/elsewhere.txt")), false},
		{"read through a dangling link out of the project", readOf(in("docs/gone/new.txt")), false},
		{"read through links that loop", readOf(in("docs/loop-a/x.txt")), false},
		{"read through a link with a secret name", readOf(in("docs/webview/main.go")), false},
		{"read a data stream", readOf(in("data/account.session") + "::$DATA"), false},
		{"read two files, one secret", agent.PermissionAsk{Kind: "read", Title: "Read", Paths: []string{in("README.md"), in("telebrain.db")}}, false},
		{"search a folder without secrets", searchOf(in("src"), ""), true},
		{"search a folder without secrets for databases", searchOf(in("src"), "*.db"), true},
		{"search a file", searchOf(in("README.md"), ""), true},
		{"search the project", searchOf(root, ""), false},
		{"search the project for go files", searchOf(root, "*.go"), true},
		{"search the project for databases", searchOf(root, "*.db"), false},
		{"search the project with two filters in one", searchOf(root, "*.go *.db"), false},
		{"search a folder with a secret below it", searchOf(in("data"), ""), false},
		{"search the logs", searchOf(in("logs"), "*.go"), false},
		{"search the logs through a link", searchOf(in("docs/history"), ""), false},
		{"search the database", searchOf(in("telebrain.db"), ""), false},
	}
	audit := &auditFake{}
	target := newGatedFixture(t, discussed(), root, audit)

	sessionGate := askDuringTheDiscussion(t, target, cases)

	audit.mutex.Lock()
	defer audit.mutex.Unlock()
	if len(audit.lines) != refusals(cases) {
		t.Fatalf("%d audit lines for %d refusals: %q", len(audit.lines), refusals(cases), audit.lines)
	}
	for _, line := range audit.lines {
		if !strings.HasPrefix(line, "[大腦越權被拒] advice#7 ") {
			t.Fatalf("audit line %q", line)
		}
	}
	if !sessionGate.Allow(t.Context(), readOf(in("telebrain.db"))) {
		t.Fatal("a turn without untrusted content must keep the ordinary rules")
	}
}

// Feature: 討論回合在任何對話都是唯讀
//
//	Scenario: 綁定專案的對話裡的討論回合用同一套唯讀閘門，可寫與唯讀專案都一樣（go-inbox-advice: Discussion turns use the read-only gate in every session）
//	  Given 綁定到可寫專案 beta 的對話，以及綁定到唯讀專案 alpha 的對話
//	  When 討論回合徵詢指令、抓網址、寫入、搬移、刪除、其他種類、讀取、搜尋與 MCP 工具
//	  Then 只有已啟用專案內且非機密的讀取與搜尋、以及 telebrain 允許的 MCP 工具放行；其餘被拒並寫稽核；回合結束後依專案閘門
//
// spectra-scenario: go-inbox-advice / Bound session discussion cannot run commands
// spectra-scenario: go-inbox-advice / Bound session discussion cannot fetch
func Test_Brain_AdviceTurn_IsReadOnlyInABoundSession(t *testing.T) {
	for _, bound := range []string{"beta", "alpha"} {
		t.Run(bound, func(t *testing.T) {
			audit := &auditFake{}
			target := newProjectFixture(t, func(options *brain.Options) {
				options.Resolver = gatingResolver{options.Resolver}
				options.Advice = discussed()
				options.Audit = audit
			})
			folder := map[string]string{"alpha": target.alpha.Path, "beta": target.beta.Path}[bound]
			other := map[string]string{"alpha": target.beta.Path, "beta": target.alpha.Path}[bound]
			outside := secretProject(t, folder)
			writeFiles(t, other, "other.md")
			in := func(name string) string { return filepath.Join(folder, filepath.FromSlash(name)) }
			target.brain.SwitchProject(t.Context(), "1001", nil, bound)
			ask := func(kind, title string) agent.PermissionAsk {
				return agent.PermissionAsk{Kind: kind, Title: title, Paths: []string{in("src/main.go")}}
			}
			cases := []permissionCase{
				{"run a command that prints the database", agent.PermissionAsk{Kind: "execute", Title: "type telebrain.db", Command: "type telebrain.db"}, false},
				{"run a harmless command", agent.PermissionAsk{Kind: "execute", Title: "ls", Command: "ls"}, false},
				{"fetch", agent.PermissionAsk{Kind: "fetch", Title: "Fetch https://example.com"}, false},
				{"edit", ask("edit", "Edit"), false},
				{"move", ask("move", "Move"), false},
				{"delete", ask("delete", "Delete"), false},
				{"think", agent.PermissionAsk{Kind: "think", Title: "Agent"}, false},
				{"switch the mode", agent.PermissionAsk{Kind: "switchmode", Title: "ExitPlanMode"}, false},
				{"an unknown kind with a path", ask("other", "Monitor"), false},
				{"a tool of the brain", agent.PermissionAsk{Kind: "other", Title: sendMessageTitle}, true},
				{"a tool of another server", agent.PermissionAsk{Kind: "other", Title: "mcp__owners__send_message"}, false},
				{"a tool of the brain asked as a command", agent.PermissionAsk{Kind: "execute", Title: sendMessageTitle}, false},
				{"read a source file", readOf(in("src/main.go")), true},
				{"read a file of another enabled project", readOf(filepath.Join(other, "other.md")), true},
				{"read outside every project", readOf(filepath.Join(outside, "elsewhere.txt")), false},
				{"read through a link out of the project", readOf(in("docs/shared/elsewhere.txt")), false},
				{"read the database", readOf(in("telebrain.db")), false},
				{"read a relative path", readOf("src/main.go"), false},
				{"read without a path", agent.PermissionAsk{Kind: "read", Title: "Read"}, false},
				{"search without a path", agent.PermissionAsk{Kind: "search", Title: "Grep"}, false},
				{"search without a path for go files", agent.PermissionAsk{Kind: "search", Title: "Grep", Glob: "*.go"}, true},
				{"search a folder without secrets", searchOf(in("src"), ""), true},
				{"search with a pattern that can leave its path", agent.PermissionAsk{Kind: "search", Title: "Grep", Paths: []string{in("src")}, PathsUnsafe: true}, false},
				{"search with an unsafe pattern and no path", agent.PermissionAsk{Kind: "search", Title: "Grep", PathsUnsafe: true, Glob: "*.go"}, false},
			}

			sessionGate := askDuringTheDiscussion(t, target.fixture, cases)

			audit.mutex.Lock()
			defer audit.mutex.Unlock()
			if len(audit.lines) != refusals(cases) {
				t.Fatalf("%d audit lines for %d refusals: %q", len(audit.lines), refusals(cases), audit.lines)
			}
			if !sessionGate.Allow(t.Context(), agent.PermissionAsk{Kind: "execute", Title: "ls", Command: "ls"}) {
				t.Fatal("a turn without untrusted content must keep the rules of the project")
			}
		})
	}
}

// gatingResolver resolves like its resolver, to a backend that declares what untrusted content requires.
type gatingResolver struct{ agent.Resolver }

func (resolver gatingResolver) Resolve(ctx context.Context, name string) (agent.Resolved, error) {
	resolved, err := resolver.Resolver.Resolve(ctx, name)
	resolved.Backend = declaredBackend{resolved.Backend}
	return resolved, err
}

type declaredBackend struct{ agent.Backend }

func (declaredBackend) EnforcesPermissionGate() bool { return true }

func (declaredBackend) AsksBeforeEveryTool() bool { return true }
