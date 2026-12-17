package migrate

import (
	"context"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"

	"telebrain/database/repository"
	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
	agentservice "telebrain/services/agent"

	"gorm.io/gorm"
)

// providersVersion is the migration that moves the launch settings of the agents into providers.
const providersVersion = 1795850875

// legacyAgent is one agents row of the former shape and what the migration must give it.
type legacyAgent struct {
	name, profile, command string
	args                   any // nil is SQL NULL
	enabled                int
	wantProvider           string
	// wantArgv is the command line the former resolver built from the row.
	wantArgv []string
}

const customCommand = `D:\tools\claude-agent-acp.cmd`

// legacyAgents are in rowid order, which differs from their name order.
var legacyAgents = []legacyAgent{
	{name: "expanded", profile: "claude-code", command: "claude-agent-acp", args: `["--allowedTools","mcp__*"]`, enabled: 1, wantProvider: "Claude Code", wantArgv: []string{"claude-agent-acp", "--allowedTools", "mcp__*"}},
	{name: "blank-command", profile: "claude-code", command: "", enabled: 1, wantProvider: "Claude Code", wantArgv: []string{"claude-agent-acp", "--allowedTools", "mcp__*"}},
	{name: "spaces-command", profile: "cursor", command: "   ", enabled: 1, wantProvider: "Cursor", wantArgv: []string{"agent", "acp"}},
	{name: "null-args", profile: "agy", command: "agy", enabled: 1, wantProvider: "Antigravity", wantArgv: []string{"agy", "acp"}},
	{name: "no-args", profile: "cursor", command: "agent", args: `[]`, enabled: 1, wantProvider: "Cursor (2)", wantArgv: []string{"agent"}},
	{name: "custom-args", profile: "cursor", command: "agent", args: `["acp","--fast"]`, enabled: 1, wantProvider: "Cursor (3)", wantArgv: []string{"agent", "acp", "--fast"}},
	{name: "codex-no-args", profile: "codex", command: "codex", args: `[]`, enabled: 1, wantProvider: "Codex", wantArgv: []string{"codex"}},
	{name: "shared-first", profile: "claude-code", command: customCommand, enabled: 1, wantProvider: "Claude Code (2)", wantArgv: []string{customCommand, "--allowedTools", "mcp__*"}},
	{name: "also-shared", profile: "claude-code", command: " " + customCommand + " ", args: `[ "--allowedTools", "mcp__*" ]`, enabled: 1, wantProvider: "Claude Code (2)", wantArgv: []string{customCommand, "--allowedTools", "mcp__*"}},
	{name: "disabled", profile: "agy", command: "agy", args: `["acp"]`, enabled: 0, wantProvider: "Antigravity"},
}

// openBeforeProviders is a database in the state the former version left it: every earlier migration applied to a
// database whose agents table still has the launch columns.
func openBeforeProviders(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	ctx, db := openTemporaryDatabase(t)
	if err := db.WithContext(ctx).Exec(legacyAgentsTable).Error; err != nil {
		t.Fatal(err)
	}
	earlier := slices.DeleteFunc(slices.Clone(versions), func(version Version) bool { return version.ID >= providersVersion })
	if err := runVersions(ctx, db, io.Discard, earlier); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	// the initial schema of this version creates providers; the former one did not
	execAll(ctx, t, db, `DROP TABLE providers`)
	return ctx, db
}

// readText returns the single text column of the rows of query.
func readText(ctx context.Context, t *testing.T, db *gorm.DB, query string) []string {
	t.Helper()
	var rows []string
	if err := db.WithContext(ctx).Raw(query).Scan(&rows).Error; err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return rows
}

const providerRows = `SELECT id || '|' || kind || '|' || name || '|' || command || '|' || ifnull(args_json, 'NULL') || '|' || env_json FROM providers ORDER BY id`

var seededProviderRows = []string{
	"1|claude-code|Claude Code||NULL|{}", "2|cursor|Cursor||NULL|{}", "3|agy|Antigravity||NULL|{}", "5|codex|Codex||NULL|{}",
}

const sessionForeignKeys = `SELECT "from" || ' -> ' || "table" || '(' || "to" || ') ' || on_update || ' / ' || on_delete FROM pragma_foreign_key_list('sessions') ORDER BY "from"`

// wantSessionForeignKeys are the keys of sessions while they are bound to a project.
var wantSessionForeignKeys = []string{"agent -> agents(name) CASCADE / SET NULL", "project_id -> projects(id) NO ACTION / SET NULL"}

// tableShapes describes the columns and foreign keys of the tables the providers migration creates or rebuilds.
const tableShapes = `SELECT m.name || ' column ' || c.cid || ' ' || c.name || ' ' || c.type || ' ' || c."notnull" || ' ' || ifnull(c.dflt_value, '-') || ' ' || c.pk
	FROM sqlite_master m, pragma_table_info(m.name) c WHERE m.name IN ('providers', 'agents', 'sessions')
	UNION ALL SELECT m.name || ' key ' || f."from" || ' ' || f."table" || ' ' || f.on_update || ' ' || f.on_delete
	FROM sqlite_master m, pragma_foreign_key_list(m.name) f WHERE m.name IN ('providers', 'agents', 'sessions') ORDER BY 1`

// sessionSnapshot is every column of every session.
const sessionSnapshot = `SELECT id || '|' || chat_id || '|' || ifnull(thread_id, '-') || '|' || agent_session_id || '|' || ifnull(agent, '-') || '|' ||
	ifnull(project_id, '-') || '|' || ifnull(system_prompt, '-') || '|' || ifnull(summary, '-') || '|' || updated_at FROM sessions ORDER BY id`

// assertFinalShape checks the columns, indexes and foreign keys every migrated database ends with.
func assertFinalShape(ctx context.Context, t *testing.T, db *gorm.DB) {
	t.Helper()
	assertTables(ctx, t, db, []string{"agent -> agents(name) CASCADE / SET NULL"}, "id", "name", "provider_id", "model", "effort", "good_at", "enabled", "home_dir")
}

// assertShape is assertFinalShape for a database of a former version, whose agents table has the columns and whose
// sessions are bound to a project.
func assertShape(ctx context.Context, t *testing.T, db *gorm.DB, want ...string) {
	t.Helper()
	assertTables(ctx, t, db, wantSessionForeignKeys, want...)
}

func assertTables(ctx context.Context, t *testing.T, db *gorm.DB, sessionKeys []string, want ...string) {
	t.Helper()
	columns := readText(ctx, t, db, `SELECT name FROM pragma_table_info('agents') ORDER BY cid`)
	if !reflect.DeepEqual(columns, want) {
		t.Fatalf("agents columns = %v", columns)
	}
	agentKeys := readText(ctx, t, db, `SELECT "from" || ' -> ' || "table" || '(' || "to" || ') ' || on_delete FROM pragma_foreign_key_list('agents')`)
	if want := []string{"provider_id -> providers(id) RESTRICT"}; !reflect.DeepEqual(agentKeys, want) {
		t.Fatalf("agents foreign keys = %v", agentKeys)
	}
	if got := readText(ctx, t, db, sessionForeignKeys); !reflect.DeepEqual(got, sessionKeys) {
		t.Fatalf("sessions foreign keys = %v", got)
	}
	indexes := readText(ctx, t, db, `SELECT name FROM sqlite_master WHERE type = 'index' AND name IN ('idx_agents_provider_id', 'idx_sessions_conversation') ORDER BY name`)
	if len(indexes) != 2 {
		t.Fatalf("indexes = %v", indexes)
	}
	if violations := readText(ctx, t, db, `SELECT "table" FROM pragma_foreign_key_check`); len(violations) != 0 {
		t.Fatalf("foreign key violations in %v", violations)
	}
	if left := readText(ctx, t, db, `SELECT name FROM sqlite_master WHERE name LIKE '%legacy%' OR name LIKE '%provider_map%' UNION ALL SELECT name FROM sqlite_temp_master`); len(left) != 0 {
		t.Fatalf("tables left behind: %v", left)
	}
}

// Feature: AI Provider 資料表
//
//	Scenario: 新資料庫有四個預設 Provider（settings-sqlite-store: AI Providers hold how a tool is launched）
//	  Given 空資料庫
//	  When Migrate 兩次
//	  Then providers 每個 kind 一筆，指令空白、args 為 NULL、沒有環境變數；agents、sessions 是最終結構
//
// spectra-scenario: settings-sqlite-store / Fresh database has four providers
func Test_Migrate_FreshDatabase_HasFourDefaultProviders(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)

	for range 2 {
		if err := Run(ctx, db, io.Discard); err != nil {
			t.Fatal(err)
		}
	}

	if got := readText(ctx, t, db, providerRows); !reflect.DeepEqual(got, seededProviderRows) {
		t.Fatalf("providers = %v", got)
	}
	assertFinalShape(ctx, t, db)
}

// Feature: AI Provider 資料表
//
//	Scenario: providers 與 agents 的約束
//	  Given 遷移完成的資料庫
//	  When 寫入不合法的 Provider、指到不存在 Provider 的 agent，或刪掉仍被引用的 Provider
//	  Then 全部被資料庫拒絕
func Test_Migrate_ProviderConstraints(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	execAll(ctx, t, db, `INSERT INTO agents (name, provider_id) VALUES ('worker', 1)`)

	for name, statement := range map[string]string{
		"unknown kind":           `INSERT INTO providers (kind, name) VALUES ('other', 'Other')`,
		"duplicate name":         `INSERT INTO providers (kind, name) VALUES ('codex', 'Codex')`,
		"blank name":             `INSERT INTO providers (kind, name) VALUES ('codex', '   ')`,
		"env is not an object":   `INSERT INTO providers (kind, name, env_json) VALUES ('codex', 'E', '[]')`,
		"env is not JSON":        `INSERT INTO providers (kind, name, env_json) VALUES ('codex', 'E', 'x')`,
		"args are not an array":  `INSERT INTO providers (kind, name, args_json) VALUES ('codex', 'A', '{}')`,
		"args are not JSON":      `INSERT INTO providers (kind, name, args_json) VALUES ('codex', 'A', 'x')`,
		"agent without provider": `INSERT INTO agents (name) VALUES ('lost')`,
		"unknown provider":       `INSERT INTO agents (name, provider_id) VALUES ('lost', 99)`,
		"referenced provider":    `DELETE FROM providers WHERE id = 1`,
	} {
		if err := db.WithContext(ctx).Exec(statement).Error; err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	execAll(ctx, t, db, `INSERT INTO providers (kind, name) VALUES ('codex', 'Codex (2)')`)
	if got := readText(ctx, t, db, `SELECT id FROM providers WHERE name = 'Codex (2)'`); !reflect.DeepEqual(got, []string{"6"}) {
		t.Fatalf("id = %v", got)
	}
}

// Feature: agents 併入 AI Provider
//
//	Scenario: 依有效指令與參數分組，啟動方式不變（settings-sqlite-store: Migration groups agents into providers without changing behavior）
//	  Given 舊版資料庫：展開的預設值、空白或只有空格的指令、NULL 與 [] 的 args、自訂 args、兩個 agent 共用自訂指令、停用的 agent，各有 session
//	  When Migrate 兩次
//	  Then 等於預設值的接到預設 Provider；其他依出現順序各建一筆「顯示名 (n)」；每個 agent 以真正的 resolver 算出的指令列與遷移前相同；session 的 agent 不變
//
// spectra-scenario: settings-sqlite-store / Default agents join the default provider
// spectra-scenario: settings-sqlite-store / Custom command gets its own provider
// spectra-scenario: settings-sqlite-store / Empty array args_json is explicit
func Test_Migrate_GroupsAgentsIntoProviders_KeepsEveryCommandLine(t *testing.T) {
	ctx, db := openBeforeProviders(t)
	var wantSessions []string
	for index, agent := range legacyAgents {
		if err := db.WithContext(ctx).Exec(`INSERT INTO agents (name, profile, command, args_json, model, effort, good_at, enabled) VALUES (?, ?, ?, ?, ?, 'high', ?, ?)`,
			agent.name, agent.profile, agent.command, agent.args, "model-"+agent.name, "good at "+agent.name, agent.enabled).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.WithContext(ctx).Exec(`INSERT INTO sessions (chat_id, agent_session_id, agent) VALUES (?, 'id', ?)`, index+1, agent.name).Error; err != nil {
			t.Fatal(err)
		}
		wantSessions = append(wantSessions, agent.name)
	}
	execAll(ctx, t, db,
		`INSERT INTO projects (id, name, path) VALUES (3, 'demo', 'demo-directory')`,
		`INSERT INTO sessions (chat_id, thread_id, agent_session_id, agent, project_id, system_prompt, summary, updated_at)
			VALUES (99, 7, 'topic', 'shared-first', 3, 'topic prompt', 'topic summary', '2026-11-05 10:00:00+08:00')`,
		`INSERT INTO sessions (chat_id, agent_session_id, agent) VALUES (100, 'id', NULL)`,
		`DROP TABLE app_settings`,
		`CREATE TABLE app_settings (id INTEGER PRIMARY KEY CHECK (id = 1), chat_token TEXT NOT NULL DEFAULT '', chat_group_id INTEGER NOT NULL DEFAULT 0, chat_admin_id INTEGER NOT NULL DEFAULT 0, mcp_token TEXT NOT NULL DEFAULT '', brain_agent TEXT NOT NULL DEFAULT 'claude-code')`,
		`INSERT INTO app_settings (id, chat_token, chat_group_id, chat_admin_id, mcp_token, brain_agent) VALUES (1, 'token', 1, 1, 'mcp', 'expanded')`,
		`INSERT INTO chat_allowed (chat_id, user_ids_json) VALUES (1, '[1]')`)
	wantSessions = append(wantSessions, "shared-first", "-")
	sessionsBefore := readText(ctx, t, db, unboundSessions)

	for range 2 {
		if err := Run(ctx, db, io.Discard); err != nil {
			t.Fatal(err)
		}
	}

	assertFinalShape(ctx, t, db)
	freshCtx, fresh := openTemporaryDatabase(t)
	if err := Run(freshCtx, fresh, io.Discard); err != nil {
		t.Fatal(err)
	}
	if upgraded, created := readText(ctx, t, db, tableShapes), readText(freshCtx, t, fresh, tableShapes); !reflect.DeepEqual(upgraded, created) {
		t.Fatalf("upgraded shape\n%s\nfresh shape\n%s", strings.Join(upgraded, "\n"), strings.Join(created, "\n"))
	}
	got := readText(ctx, t, db, providerRows)
	wantRows := append(slices.Clone(seededProviderRows),
		`6|cursor|Cursor (2)|agent|[]|{}`,
		`7|cursor|Cursor (3)|agent|["acp","--fast"]|{}`,
		`8|claude-code|Claude Code (2)|`+customCommand+`|["--allowedTools","mcp__*"]|{}`)
	if !reflect.DeepEqual(got, wantRows) {
		t.Fatalf("providers =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(wantRows, "\n"))
	}
	if sessions := readText(ctx, t, db, `SELECT ifnull(agent, '-') FROM sessions ORDER BY chat_id`); !reflect.DeepEqual(sessions, wantSessions) {
		t.Fatalf("session agents = %v, want %v", sessions, wantSessions)
	}
	if after := readText(ctx, t, db, unboundSessions); len(after) != len(legacyAgents)+2 || !reflect.DeepEqual(after, sessionsBefore) {
		t.Fatalf("sessions changed:\n%s\nbefore\n%s", strings.Join(after, "\n"), strings.Join(sessionsBefore, "\n"))
	}
	settings := repository.NewSettingsRepository(db)
	loaded, err := settings.Load(ctx)
	if err != nil || loaded.State != settingsdomain.LoadStateLoaded || len(loaded.Config.Agents) != len(legacyAgents) {
		t.Fatalf("Load = %+v %v", loaded, err)
	}
	resolver := agentservice.NewResolver(settings, nil)
	for _, want := range legacyAgents {
		agent := loaded.Config.Agents[want.name]
		provider, found := loaded.Config.Provider(agent.ProviderID)
		if !found || provider.Name != want.wantProvider || string(provider.Kind) != want.profile {
			t.Errorf("%s: provider = %+v, want %s of %s", want.name, provider, want.wantProvider, want.profile)
		}
		if agent.Model == nil || *agent.Model != "model-"+want.name || agent.Effort == nil || *agent.Effort != "high" || agent.GoodAt != "good at "+want.name || agent.Enabled != (want.enabled == 1) {
			t.Errorf("%s: agent = %+v", want.name, agent)
		}
		if !agent.Enabled {
			continue
		}
		resolved, err := resolver.Resolve(ctx, want.name)
		if err != nil {
			t.Fatalf("%s: %v", want.name, err)
		}
		run := resolved.Backend
		if logged, ok := run.(interface{ Unwrap() domain.Backend }); ok {
			run = logged.Unwrap()
		}
		backend, hasCommandLine := run.(interface{ CommandLine() []string })
		if !hasCommandLine || !reflect.DeepEqual(backend.CommandLine(), want.wantArgv) {
			t.Errorf("%s: command line = %v, want %v", want.name, backend.CommandLine(), want.wantArgv)
		}
	}
	execAll(ctx, t, db, `DELETE FROM agents WHERE name = 'expanded'`)
	if cleared := readText(ctx, t, db, `SELECT ifnull(agent, '-') FROM sessions WHERE chat_id = 1`); !reflect.DeepEqual(cleared, []string{"-"}) {
		t.Fatalf("removing an agent left its session with %v", cleared)
	}
}

// Feature: agents 併入 AI Provider
//
//	Scenario: 壞掉的 args_json 讓整個遷移失敗
//	  Given 舊版資料庫有一筆 args_json 不是字串陣列的 agent
//	  When Migrate
//	  Then 回錯誤並點名該 agent，不含 args 內容；agents、sessions 與資料不變，沒有留下 providers
func Test_Migrate_UnreadableArgs_ChangesNothing(t *testing.T) {
	for name, args := range map[string]string{"not JSON": `secret-flag`, "not strings": `[1,"secret-flag"]`, "not an array": `{"a":"secret-flag"}`} {
		t.Run(name, func(t *testing.T) {
			ctx, db := openBeforeProviders(t)
			if err := db.WithContext(ctx).Exec(`INSERT INTO agents (name, profile, args_json) VALUES ('broken', 'cursor', ?)`, args).Error; err != nil {
				t.Fatal(err)
			}
			execAll(ctx, t, db, `INSERT INTO sessions (chat_id, agent_session_id, agent) VALUES (1, 'id', 'broken')`)
			sessionsBefore := readText(ctx, t, db, sessionSnapshot)

			err := Run(ctx, db, io.Discard)

			if err == nil || !strings.Contains(err.Error(), "broken") || strings.Contains(err.Error(), "secret-flag") {
				t.Fatalf("error = %v", err)
			}
			if got := readText(ctx, t, db, `SELECT a.name || '|' || a.profile || '|' || s.agent FROM agents a, sessions s`); !reflect.DeepEqual(got, []string{"broken|cursor|broken"}) {
				t.Fatalf("rows = %v", got)
			}
			if tables := readText(ctx, t, db, `SELECT name FROM sqlite_master WHERE name = 'providers'`); len(tables) != 0 {
				t.Fatalf("providers was left behind")
			}
			if after := readText(ctx, t, db, sessionSnapshot); !reflect.DeepEqual(after, sessionsBefore) {
				t.Fatalf("sessions changed: %v", after)
			}
		})
	}
}
