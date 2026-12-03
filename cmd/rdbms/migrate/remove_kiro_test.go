package migrate

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"
)

// shapeAfterKiro are the agents columns right after the removal of Kiro.
var shapeAfterKiro = []string{"name", "provider_id", "model", "effort", "good_at", "enabled"}

// removeKiroVersion is the migration that removes Kiro.
const removeKiroVersion = 1796129152

// openBeforeKiroRemoval is an upgraded database as the former version left it: providers still allows kiro.
func openBeforeKiroRemoval(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	ctx, db := openBeforeProviders(t)
	earlier := slices.DeleteFunc(slices.Clone(versions), func(version Version) bool { return version.ID >= removeKiroVersion })
	if err := runVersions(ctx, db, io.Discard, earlier); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	useLegacyAppSettings(ctx, t, db)
	execAll(ctx, t, db, `INSERT INTO app_settings (id, chat_token, chat_group_id, chat_admin_id, mcp_token, brain_agent) VALUES (1, 'secret-chat-token', 1, 1, 'secret-mcp-token', 'claude-code')`)
	return ctx, db
}

func scheduleOf(id, agent, status string) string {
	return `INSERT INTO schedules (id, title, kind, prompt, cron, is_recurring, status, chat_id, sphere, agent_type, agent_model)
		VALUES (` + id + `, 't', 'agent', 'p', '0 0 9 * * *', 1, '` + status + `', 1, 'work', '` + agent + `', 'old-model')`
}

func followupOf(id, agent, status string) string {
	return `INSERT INTO followups (id, title, prompt, chat_id, agent_type, agent_model, next_run, status)
		VALUES (` + id + `, 't', 'p', 1, '` + agent + `', 'old-model', '2026-11-05 10:00:00+08:00', '` + status + `')`
}

// migrateAndReadLog applies the pending versions up to the removal of Kiro and returns what was logged meanwhile; later
// versions are left out because they turn app_settings into key-value rows.
func migrateAndReadLog(ctx context.Context, t *testing.T, db *gorm.DB) string {
	t.Helper()
	logged := &bytes.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, nil)))
	defer slog.SetDefault(previous)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(removeKiroVersion)); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return logged.String()
}

const (
	brainRow     = `SELECT brain_agent || '|' || ifnull(brain_model, 'NULL') || '|' || ifnull(brain_effort, 'NULL') FROM app_settings`
	scheduleRows = `SELECT id || '|' || ifnull(agent_type, 'NULL') || '|' || ifnull(agent_model, 'NULL') FROM schedules ORDER BY id`
	followupRows = `SELECT id || '|' || agent_type || '|' || ifnull(agent_model, 'NULL') FROM followups ORDER BY id`
	agentRows    = `SELECT a.name || '|' || p.name || '|' || ifnull(a.model, 'NULL') || '|' || ifnull(a.effort, 'NULL') || '|' || a.enabled
		FROM agents a JOIN providers p ON p.id = a.provider_id ORDER BY a.name`
	auditRows   = `SELECT content FROM audit_log ORDER BY id`
	kiroLeft    = `SELECT 'provider' FROM providers WHERE kind = 'kiro' UNION ALL SELECT 'model' FROM agent_models WHERE profile = 'kiro'`
	insertKiro  = `INSERT INTO providers (kind, name) VALUES ('kiro', 'Kiro again')`
	providersDB = `SELECT sql FROM sqlite_master WHERE name = 'providers'`
)

func assertRows(ctx context.Context, t *testing.T, db *gorm.DB, query string, want ...string) {
	t.Helper()
	got := readText(ctx, t, db, query)
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s\n got %q\nwant %q", query, got, want)
	}
}

func assertKiroRefused(ctx context.Context, t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.WithContext(ctx).Exec(insertKiro).Error; err == nil {
		t.Fatal("a kiro provider was accepted")
	}
}

// Feature: 移除 Kiro 的資料
//
//	Scenario: 大腦、排程與追蹤指向 Kiro agent（settings-sqlite-store: Brain and schedule pointed at a Kiro agent）
//	  Given 升級來的資料庫有非預設 id 的 Kiro Provider「Kiro (2)」與兩個 Kiro agent；大腦（含 model、effort）、一筆 active 排程、一筆 done 追蹤指向它們；
//	        啟用的 claude-code agent，另有名稱排序在前的 claude agent；Kiro 與非 Kiro 的 session、模型列
//	  When Migrate
//	  Then 三筆改指 claude-code 且 model、effort 為 NULL，各一筆 audit_log（表、id、舊與新 agent、+08:00 時間，不含秘密）；
//	       Kiro 的 provider、agent、session、模型列都不在；其他列不變；providers 的序號、外鍵與索引保留且不再接受 kiro；log 只多一行筆數
//
// spectra-scenario: settings-sqlite-store / Brain and schedule pointed at a Kiro agent
func Test_Migrate_RemovesKiro_RepointsEveryReference(t *testing.T) {
	ctx, db := openBeforeKiroRemoval(t)
	execAll(ctx, t, db,
		`INSERT INTO providers (id, kind, name, command) VALUES (9, 'kiro', 'Kiro (2)', 'kiro-cli')`,
		`INSERT INTO providers (id, kind, name) VALUES (12, 'codex', 'gone')`,
		`DELETE FROM providers WHERE id = 12`,
		`INSERT INTO agents (name, provider_id, model, effort) VALUES ('claude-code', 1, 'haiku', NULL), ('a-claude', 1, NULL, NULL), ('kiro', 4, 'm', 'high'), ('kiro-two', 9, NULL, NULL), ('cursor', 2, 'c', NULL)`,
		`UPDATE app_settings SET brain_agent = 'kiro', brain_model = 'claude-haiku-5.5', brain_effort = 'high'`,
		scheduleOf("3", "kiro-two", "active"),
		scheduleOf("4", "cursor", "active"),
		followupOf("5", "kiro", "done"),
		followupOf("6", "cursor", "active"),
		`INSERT INTO sessions (chat_id, agent_session_id, agent) VALUES (1, 'a', 'kiro'), (2, 'b', 'cursor'), (3, 'c', NULL), (4, 'd', 'kiro-two'), (5, 'e', 'claude-code')`,
		`INSERT INTO agent_models (profile, model_id, label, source) VALUES ('kiro', 'auto', 'Auto', 'cli'), ('cursor', 'auto', 'Auto', 'cli')`,
	)
	otherSessions := `SELECT id || '|' || chat_id || '|' || agent_session_id || '|' || ifnull(agent, '-') || '|' || updated_at FROM sessions WHERE chat_id IN (2, 3, 5) ORDER BY id`
	sessionsBefore := readText(ctx, t, db, otherSessions)
	sequenceBefore := readText(ctx, t, db, `SELECT seq FROM sqlite_sequence WHERE name = 'providers'`)

	logged := migrateAndReadLog(ctx, t, db)

	assertRows(ctx, t, db, brainRow, "claude-code|NULL|NULL")
	assertRows(ctx, t, db, scheduleRows, "3|claude-code|NULL", "4|cursor|old-model")
	assertRows(ctx, t, db, followupRows, "5|claude-code|NULL", "6|cursor|old-model")
	assertRows(ctx, t, db, auditRows,
		"移除 Kiro：app_settings 1 的 agent 由 kiro 改指 claude-code",
		"移除 Kiro：schedules 3 的 agent 由 kiro-two 改指 claude-code",
		"移除 Kiro：followups 5 的 agent 由 kiro 改指 claude-code")
	assertRows(ctx, t, db, `SELECT COUNT(*) FROM audit_log WHERE created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9] [0-9][0-9]:[0-9][0-9]:[0-9][0-9]+08:00'`, "3")
	assertRows(ctx, t, db, kiroLeft)
	assertRows(ctx, t, db, agentRows, "a-claude|Claude Code|NULL|NULL|1", "claude-code|Claude Code|haiku|NULL|1", "cursor|Cursor|c|NULL|1")
	assertRows(ctx, t, db, `SELECT chat_id FROM sessions ORDER BY chat_id`, "2", "3", "5")
	if after := readText(ctx, t, db, otherSessions); len(after) != 3 || !reflect.DeepEqual(after, sessionsBefore) {
		t.Fatalf("other sessions changed: %v, before %v", after, sessionsBefore)
	}
	assertRows(ctx, t, db, `SELECT profile FROM agent_models WHERE profile = 'cursor'`, "cursor")
	assertRows(ctx, t, db, `SELECT id FROM providers ORDER BY id`, "1", "2", "3", "5")
	if len(sequenceBefore) != 1 || sequenceBefore[0] != "12" {
		t.Fatalf("sequence before = %v", sequenceBefore)
	}
	assertRows(ctx, t, db, `SELECT seq FROM sqlite_sequence WHERE name = 'providers'`, "12")
	assertShape(ctx, t, db, shapeAfterKiro...)
	assertKiroRefused(ctx, t, db)
	lines := strings.Split(strings.TrimSpace(logged), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], `msg="移除 Kiro：改指 3 筆、刪除 Provider 2 筆"`) {
		t.Fatalf("log = %q", logged)
	}
	written := logged + strings.Join(readText(ctx, t, db, auditRows), "\n")
	if strings.Contains(written, "secret") || strings.Contains(logged, "kiro") {
		t.Fatalf("log and audit_log = %q", written)
	}
}

// Feature: 移除 Kiro 的資料
//
//	Scenario: 沒有可用的 claude-code agent（settings-sqlite-store: No usable claude-code agent）
//	  Given 大腦指向 Kiro agent；Claude Code Provider 上唯一的 agent 停用且名稱是 claude-code
//	  When Migrate
//	  Then 在 id 最小的 claude-code Provider 上建立啟用、沒有 model 與 effort 的 claude-code-2，大腦指向它
//
// spectra-scenario: settings-sqlite-store / No usable claude-code agent
func Test_Migrate_RemovesKiro_CreatesAReplacement(t *testing.T) {
	ctx, db := openBeforeKiroRemoval(t)
	execAll(ctx, t, db,
		`INSERT INTO providers (id, kind, name) VALUES (8, 'claude-code', 'Claude Code (2)')`,
		`INSERT INTO agents (name, provider_id, model, enabled) VALUES ('claude-code', 1, 'haiku', 0), ('kiro', 4, NULL, 1)`,
		`UPDATE app_settings SET brain_agent = 'kiro'`,
	)

	migrateAndReadLog(ctx, t, db)

	assertRows(ctx, t, db, brainRow, "claude-code-2|NULL|NULL")
	assertRows(ctx, t, db, agentRows, "claude-code|Claude Code|haiku|NULL|0", "claude-code-2|Claude Code|NULL|NULL|1")
	assertShape(ctx, t, db, shapeAfterKiro...)
}

// Feature: 移除 Kiro 的資料
//
//	Scenario: 替代 agent 的選法與命名邊界
//	  Given 各種既有的 agent 與 Provider，大腦指向名為 old 或 claude-code 的 Kiro agent
//	  When Migrate
//	  Then 啟用的 claude-code Provider agent 先取名為 claude-code 的、否則名稱排序第一個；沒有就新建，名稱用 claude-code（Kiro agent 刪掉後空出來的也算），
//	       被其他 agent 占用時依序加號碼；沒有 claude-code Provider 時先建一個名稱未被占用、指令與參數用預設的 Provider
func Test_Migrate_RemovesKiro_ChoosesTheReplacement(t *testing.T) {
	const newProviders = `SELECT kind || '|' || name || '|' || command || '|' || ifnull(args_json, 'NULL') || '|' || env_json FROM providers WHERE id > 5 ORDER BY id`
	for name, test := range map[string]struct {
		statements    []string
		wantBrain     string
		wantProviders []string
		wantAgent     string
	}{
		"the agent named claude-code before the first by name": {
			statements: []string{`INSERT INTO agents (name, provider_id) VALUES ('a-claude', 1), ('claude-code', 1), ('old', 4)`},
			wantBrain:  "claude-code",
		},
		"otherwise the first enabled one by name, on any claude-code provider": {
			statements: []string{
				`INSERT INTO providers (id, kind, name) VALUES (8, 'claude-code', 'Claude Code (2)')`,
				`INSERT INTO agents (name, provider_id, enabled) VALUES ('c', 1, 1), ('a', 1, 0), ('b', 8, 1), ('old', 4, 1)`,
			},
			wantBrain: "b", wantProviders: []string{"claude-code|Claude Code (2)||NULL|{}"},
		},
		"an agent of another provider named claude-code is no replacement": {
			statements: []string{`INSERT INTO agents (name, provider_id) VALUES ('claude-code', 2), ('claude-code-2', 2), ('old', 4)`},
			wantBrain:  "claude-code-3", wantAgent: "claude-code-3|Claude Code",
		},
		"the name a Kiro agent held is free again": {
			statements: []string{`INSERT INTO agents (name, provider_id) VALUES ('claude-code', 4)`},
			wantBrain:  "claude-code", wantAgent: "claude-code|Claude Code",
		},
		"without a claude-code provider one is created": {
			statements: []string{`DELETE FROM providers WHERE id = 1`, `INSERT INTO agents (name, provider_id) VALUES ('old', 4)`},
			wantBrain:  "claude-code", wantProviders: []string{"claude-code|Claude Code||NULL|{}"}, wantAgent: "claude-code|Claude Code",
		},
		"a taken provider name gets a number": {
			statements: []string{`DELETE FROM providers WHERE id = 1`, `UPDATE providers SET name = 'Claude Code' WHERE id = 2`, `INSERT INTO agents (name, provider_id) VALUES ('old', 4)`},
			wantBrain:  "claude-code", wantProviders: []string{"claude-code|Claude Code (2)||NULL|{}"}, wantAgent: "claude-code|Claude Code (2)",
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, db := openBeforeKiroRemoval(t)
			execAll(ctx, t, db, test.statements...)
			execAll(ctx, t, db, `UPDATE app_settings SET brain_agent = (SELECT a.name FROM agents a JOIN providers p ON p.id = a.provider_id WHERE p.kind = 'kiro')`)
			agentsBefore := readText(ctx, t, db, `SELECT COUNT(*) FROM agents WHERE provider_id != 4`)

			migrateAndReadLog(ctx, t, db)

			assertRows(ctx, t, db, `SELECT brain_agent FROM app_settings`, test.wantBrain)
			assertRows(ctx, t, db, newProviders, test.wantProviders...)
			if test.wantAgent == "" {
				assertRows(ctx, t, db, `SELECT COUNT(*) FROM agents`, agentsBefore...)
			} else {
				assertRows(ctx, t, db, `SELECT a.name || '|' || p.name FROM agents a JOIN providers p ON p.id = a.provider_id WHERE p.kind = 'claude-code' AND a.enabled = 1`, test.wantAgent)
			}
			assertShape(ctx, t, db, shapeAfterKiro...)
		})
	}
}

// Feature: 移除 Kiro 的資料
//
//	Scenario: 沒有 Kiro 資料的資料庫（settings-sqlite-store: Database without Kiro data）
//	  Given 升級來、沒有 Kiro Provider 的資料庫，也沒有任何 claude-code agent；另一個資料庫只有沒被參照的 Kiro agent
//	  When Migrate
//	  Then 其他列不變、不建立 agent、沒有 audit_log，之後無法寫入 kind kiro
//
// spectra-scenario: settings-sqlite-store / Database without Kiro data
func Test_Migrate_RemovesKiro_ChangesNothingElse(t *testing.T) {
	for name, kiroRows := range map[string][]string{
		"no Kiro provider":  {`DELETE FROM providers WHERE kind = 'kiro'`},
		"unreferenced Kiro": {`INSERT INTO agents (name, provider_id) VALUES ('idle', 4)`},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, db := openBeforeKiroRemoval(t)
			execAll(ctx, t, db, kiroRows...)
			execAll(ctx, t, db,
				`INSERT INTO agents (name, provider_id, model, effort) VALUES ('cursor', 2, 'c', 'low')`,
				`UPDATE app_settings SET brain_agent = 'cursor', brain_model = 'm', brain_effort = 'low'`,
				scheduleOf("3", "cursor", "done"),
				followupOf("5", "cursor", "active"),
				`INSERT INTO sessions (chat_id, agent_session_id, agent) VALUES (2, 'b', 'cursor')`,
			)
			const otherProviders = `SELECT id || '|' || kind || '|' || name FROM providers WHERE kind != 'kiro' ORDER BY id`
			providersBefore := readText(ctx, t, db, otherProviders)
			sessionsBefore := readText(ctx, t, db, sessionSnapshot)

			logged := migrateAndReadLog(ctx, t, db)

			assertRows(ctx, t, db, otherProviders, providersBefore...)
			assertRows(ctx, t, db, `SELECT id || '|' || kind || '|' || name FROM providers ORDER BY id`, providersBefore...)
			assertRows(ctx, t, db, sessionSnapshot, sessionsBefore...)
			assertRows(ctx, t, db, agentRows, "cursor|Cursor|c|low|1")
			assertRows(ctx, t, db, brainRow, "cursor|m|low")
			assertRows(ctx, t, db, scheduleRows, "3|cursor|old-model")
			assertRows(ctx, t, db, followupRows, "5|cursor|old-model")
			assertRows(ctx, t, db, auditRows)
			assertShape(ctx, t, db, shapeAfterKiro...)
			assertKiroRefused(ctx, t, db)
			if !strings.Contains(logged, "改指 0 筆") {
				t.Fatalf("log = %q", logged)
			}
		})
	}
}

// Feature: 移除 Kiro 的資料
//
//	Scenario: 新資料庫與重跑
//	  Given 空資料庫
//	  When Migrate，接著直接再執行一次這個版本
//	  Then 沒有 Kiro、kind kiro 寫不進去，第二次不報錯也不改任何列
func Test_Migrate_RemovesKiro_FreshDatabaseAndRerun(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	assertRows(ctx, t, db, kiroLeft)
	assertKiroRefused(ctx, t, db)
	assertFinalShape(ctx, t, db)
	shape, rows := readText(ctx, t, db, providersDB), readText(ctx, t, db, providerRows)
	index := slices.IndexFunc(versions, func(version Version) bool { return version.ID == removeKiroVersion })
	if index < 0 {
		t.Fatal("the version is not listed")
	}

	if err := versions[index].Func.Up(db.WithContext(ctx)); err != nil {
		t.Fatalf("run again: %v", err)
	}

	assertRows(ctx, t, db, providersDB, shape...)
	assertRows(ctx, t, db, providerRows, rows...)
	assertRows(ctx, t, db, auditRows)
	assertFinalShape(ctx, t, db)
}

// Feature: 移除 Kiro 的資料
//
//	Scenario: 中途失敗整個回滾
//	  Given 大腦指向 Kiro agent，且另有一個表參照 providers，使重建被拒
//	  When Migrate
//	  Then 回錯誤，大腦、agent、Provider、audit_log 都和之前一樣
func Test_Migrate_RemovesKiro_RollsBackAsAWhole(t *testing.T) {
	ctx, db := openBeforeKiroRemoval(t)
	execAll(ctx, t, db,
		`INSERT INTO agents (name, provider_id) VALUES ('old', 4)`,
		`UPDATE app_settings SET brain_agent = 'old'`,
		`INSERT INTO sessions (chat_id, agent_session_id, agent) VALUES (1, 'a', 'old')`,
		`CREATE TABLE blocker (provider_id INTEGER REFERENCES providers(id))`,
	)
	providersBefore := readText(ctx, t, db, providerRows)

	err := Run(ctx, db, io.Discard)

	if err == nil || !strings.Contains(err.Error(), "blocker") {
		t.Fatalf("error = %v", err)
	}
	assertRows(ctx, t, db, brainRow, "old|NULL|NULL")
	assertRows(ctx, t, db, providerRows, providersBefore...)
	assertRows(ctx, t, db, agentRows, "old|Kiro|NULL|NULL|1")
	assertRows(ctx, t, db, `SELECT agent FROM sessions`, "old")
	assertRows(ctx, t, db, auditRows)
}
