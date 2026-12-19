package migrate

import (
	"io"
	"strings"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"
)

const (
	// studioTablesVersion is the migration that creates the studio tables, studioRunsVersion the one that adds the studio
	// to ai_runs.
	studioTablesVersion = 1797900000
	studioRunsVersion   = 1798000000
	// studioProviderVersion is the migration that adds the provider and the projects of a studio.
	studioProviderVersion = 1798100000
	// studioPMLayoutVersion is the migration of the standing PM and the tasks of a studio.
	studioPMLayoutVersion = 1798200000
)

// Feature: 工作室資料表
//
//	Scenario: 前一版資料庫升級後有三張表，重跑沒有變化；名稱不分大小寫不可重複、狀態與結束時間要一致、窗口沒有 parent 而 worker 有、同一個工作室只能有一個執行中的窗口、事件欄位各有限制
//	  Given 前一版的資料庫
//	  When 遷移兩次，再寫入各種列
//	  Then 第二次沒有改結構；合法列可寫入；不合格的列被拒；窗口結束後可以再開一個；刪除有 session 的工作室被拒、刪除 session 帶走它的事件
//
// spectra-scenario: studios / Duplicate name is refused
func Test_Migrate_StudioTables_CreatedWithTheirChecks(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(studioTablesVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}

	err := runVersions(ctx, db, io.Discard, versionsThrough(studioTablesVersion))
	schema := func() string {
		return strings.Join(scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name LIKE 'studio%' AND sql IS NOT NULL ORDER BY name`), "\n")
	}
	first := schema()
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(studioTablesVersion))

	if err != nil || againErr != nil || first != schema() {
		t.Fatalf("run %v, again %v, schema changed %v", err, againErr, first != schema())
	}
	assertRows(ctx, t, db, `SELECT group_concat(name) FROM (SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name LIKE 'studio%' AND sql IS NOT NULL ORDER BY name)`,
		"idx_studio_events_created_at,idx_studio_events_reports,idx_studio_events_session,idx_studio_events_undelivered,idx_studio_events_unread_decisions,"+
			"idx_studio_sessions_one_window,idx_studio_sessions_parent,idx_studio_sessions_running")
	at := "'2026-12-18 10:00:00+08:00'"
	session := func(studio, role, parent, status, ended string) string {
		return `INSERT INTO studio_sessions (studio_id, role, parent_id, task, task_text, status, started_at, ended_at, last_event_at)
			VALUES (` + studio + `, '` + role + `', ` + parent + `, '整理', '整理 TODO', '` + status + `', ` + at + `, ` + ended + `, ` + at + `)`
	}
	event := func(columns, values string) string {
		return `INSERT INTO studio_events (studio_id, session_id, created_at, ` + columns + `) VALUES (1, 1, ` + at + `, ` + values + `)`
	}
	execAll(ctx, t, db,
		`INSERT INTO studios (name, purpose, created_at, updated_at) VALUES ('整理 Ops', '整理專案 TODO', `+at+`, `+at+`)`,
		`INSERT INTO studios (name, purpose, created_at, updated_at) VALUES ('`+strings.Repeat("名", 40)+`', '`+strings.Repeat("用", 200)+`', `+at+`, `+at+`)`,
		session("1", "window", "NULL", "running", "NULL"),
		session("1", "worker", "1", "idle", "NULL"),
		event("kind, summary", `'progress', '`+strings.Repeat("摘", 200)+`'`),
		event("kind, summary, report_json", `'report', 'x', '"`+strings.Repeat("x", 3998)+`"'`),
		event("kind, summary", `'assigned', '指派'`),
		event("kind, summary, report_json, needs_decision, notify", `'report', '完成', '{"conclusion":"完成"}', 1, 1`),
		event("kind, summary, notify, delivered_at", `'failed', '沒有交回報', 1, `+at),
	)
	rejected := map[string]string{
		"same name in another letter case":         `INSERT INTO studios (name, created_at, updated_at) VALUES ('整理 OPS', ` + at + `, ` + at + `)`,
		"blank name":                               `INSERT INTO studios (name, created_at, updated_at) VALUES (' ', ` + at + `, ` + at + `)`,
		"padded name":                              `INSERT INTO studios (name, created_at, updated_at) VALUES (' x', ` + at + `, ` + at + `)`,
		"name of 41 characters":                    `INSERT INTO studios (name, created_at, updated_at) VALUES ('` + strings.Repeat("名", 41) + `', ` + at + `, ` + at + `)`,
		"unknown studio status":                    `UPDATE studios SET status = 'archived'`,
		"time without a zone":                      `INSERT INTO studios (name, created_at, updated_at) VALUES ('z', '2026-12-18 10:00:00', ` + at + `)`,
		"window with a parent":                     session("1", "window", "1", "running", "NULL"),
		"worker without a parent":                  session("1", "worker", "NULL", "running", "NULL"),
		"done without an end":                      session("1", "worker", "1", "done", "NULL"),
		"running with an end":                      session("1", "worker", "1", "running", at),
		"unknown session status":                   session("1", "worker", "1", "paused", "NULL"),
		"second running window":                    session("1", "window", "NULL", "idle", "NULL"),
		"session of no studio":                     session("99", "window", "NULL", "running", "NULL"),
		"worker of no window":                      session("1", "worker", "99", "running", "NULL"),
		"empty task":                               `INSERT INTO studio_sessions (studio_id, role, task, task_text, status, started_at, last_event_at) VALUES (1, 'window', '', 'x', 'idle', ` + at + `, ` + at + `)`,
		"unknown event kind":                       event("kind, summary", `'chat', 'x'`),
		"empty summary":                            event("kind, summary", `'progress', ''`),
		"summary of 201 characters":                event("kind, summary", `'progress', '`+strings.Repeat("摘", 201)+`'`),
		"report without json":                      event("kind, summary", `'report', 'x'`),
		"json on a progress":                       event("kind, summary, report_json", `'progress', 'x', '{}'`),
		"report json that is not json":             event("kind, summary, report_json", `'report', 'x', '{'`),
		"report json over 4000":                    event("kind, summary, report_json", `'report', 'x', '"`+strings.Repeat("x", 3999)+`"'`),
		"needs decision on a progress":             event("kind, summary, needs_decision", `'progress', 'x', 1`),
		"read a progress":                          event("kind, summary, read_at", `'progress', 'x', `+at),
		"notice of a progress":                     event("kind, summary, notify", `'progress', 'x', 1`),
		"delivery without a notice":                event("kind, summary, delivered_at", `'failed', 'x', `+at),
		"event of no session":                      `INSERT INTO studio_events (studio_id, session_id, kind, summary, created_at) VALUES (1, 99, 'progress', 'x', ` + at + `)`,
		"worker of a window of another studio":     session("2", "worker", "1", "running", "NULL"),
		"event of another studio than its session": `INSERT INTO studio_events (studio_id, session_id, kind, summary, created_at) VALUES (2, 1, 'progress', 'x', ` + at + `)`,
		"empty agent session id":                   `UPDATE studio_sessions SET acp_session_id = '' WHERE id = 1`,
		"delete a studio with sessions":            `DELETE FROM studios WHERE id = 1`,
		"delete a window with its workers":         `DELETE FROM studio_sessions WHERE id = 1`,
	}
	for name, statement := range rejected {
		if db.WithContext(ctx).Exec(statement).Error == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	execAll(ctx, t, db,
		`UPDATE studio_sessions SET status = 'done', ended_at = `+at+` WHERE id = 2`,
		`UPDATE studio_sessions SET status = 'failed', ended_at = `+at+` WHERE id = 1`,
		session("1", "window", "NULL", "running", "NULL"),
	)
	assertRows(ctx, t, db, `SELECT count(*) FROM studio_sessions WHERE role = 'window' AND ended_at IS NULL`, "1")
	execAll(ctx, t, db, `DELETE FROM studio_sessions WHERE id = 2`)
	assertRows(ctx, t, db, `SELECT count(*) FROM studio_events WHERE session_id = 2`, "0")
}

// Feature: 工作室用量欄位
//
//	Scenario: ai_runs 多 studio_id 與 studio_name，舊資料為空，重跑不出錯；工作室名稱不可是空字串
//	  Given 已有一筆用量的前一版資料庫
//	  When 遷移兩次
//	  Then 舊資料兩欄為空；新資料可帶工作室；空字串的工作室名稱被拒
//
// spectra-scenario: studios / Sub-worker turn is recorded
func Test_Migrate_AIRunsStudio_AddedOnce(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(studioRunsVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db, `INSERT INTO ai_runs (ended_at, kind, ok) VALUES ('2026-12-17 10:00:00+08:00', 'chat', 1)`)

	err := runVersions(ctx, db, io.Discard, versionsThrough(studioRunsVersion))
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(studioRunsVersion))

	if err != nil || againErr != nil {
		t.Fatalf("run %v, again %v", err, againErr)
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM ai_runs WHERE studio_id IS NULL AND studio_name IS NULL`, "1")
	assertRows(ctx, t, db, `SELECT count(*) FROM pragma_table_info('ai_runs') WHERE name IN ('studio_id', 'studio_name')`, "2")
	execAll(ctx, t, db, `INSERT INTO ai_runs (ended_at, kind, ok, studio_id, studio_name) VALUES ('2026-12-18 10:00:00+08:00', 'studio_window', 1, 3, '整理')`)
	if db.WithContext(ctx).Exec(`INSERT INTO ai_runs (ended_at, kind, ok, studio_id, studio_name) VALUES ('2026-12-18 10:00:00+08:00', 'studio_window', 1, 3, '')`).Error == nil {
		t.Error("an empty studio name was accepted")
	}
}

// Feature: 工作室的 AI Provider 與專案
//
//	Scenario: 前一版有工作室的資料庫升級後，既有工作室的 provider_id 是空的；重跑沒有變化；專案清單隨專案或工作室刪除而消失
//	  Given 已有一個工作室的前一版資料庫與兩個專案
//	  When 遷移兩次，再把專案加進工作室
//	  Then provider_id 為空；同一個專案不能加兩次；刪專案帶走它的列、刪沒有 session 的工作室帶走它的列；provider_id 不可為 0
//
// spectra-scenario: studios / Removed provider blocks messages
// spectra-scenario: studios / Adding a writable project allows commands
func Test_Migrate_StudioProviderAndProjects_AddedOnce(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(studioProviderVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	at := "'2026-12-18 10:00:00+08:00'"
	execAll(ctx, t, db,
		`INSERT INTO studios (name, created_at, updated_at) VALUES ('舊的', `+at+`, `+at+`)`,
		`INSERT INTO projects (name, path, description, enabled, writable) VALUES ('a', 'C:\a', '', 1, 1)`,
		`INSERT INTO projects (name, path, description, enabled, writable) VALUES ('b', 'C:\b', '', 1, 0)`,
	)

	err := runVersions(ctx, db, io.Discard, versionsThrough(studioProviderVersion))
	schema := func() string {
		return strings.Join(scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name IN ('studios', 'studio_projects') AND sql IS NOT NULL ORDER BY name`), "\n")
	}
	first := schema()
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(studioProviderVersion))

	if err != nil || againErr != nil || first != schema() {
		t.Fatalf("run %v, again %v, schema changed %v", err, againErr, first != schema())
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM studios WHERE provider_id IS NULL`, "1")
	execAll(ctx, t, db,
		`UPDATE studios SET provider_id = 1 WHERE id = 1`,
		`INSERT INTO studios (name, provider_id, created_at, updated_at) VALUES ('新的', 5, `+at+`, `+at+`)`,
		`INSERT INTO studio_projects (studio_id, project_id) VALUES (1, 1), (1, 2), (2, 1)`,
	)
	if db.WithContext(ctx).Exec(`INSERT INTO studio_projects (studio_id, project_id) VALUES (1, 1)`).Error == nil {
		t.Error("a project was added to a studio twice")
	}
	if db.WithContext(ctx).Exec(`INSERT INTO studio_projects (studio_id, project_id) VALUES (1, 99)`).Error == nil {
		t.Error("a project that does not exist was added to a studio")
	}
	for _, bad := range []string{"0", "-1", "'abc'", "1.5"} {
		if db.WithContext(ctx).Exec(`UPDATE studios SET provider_id = `+bad+` WHERE id = 1`).Error == nil {
			t.Errorf("provider %s was accepted", bad)
		}
	}
	if db.WithContext(ctx).Exec(`INSERT INTO studio_projects (studio_id, project_id) VALUES (99, 1)`).Error == nil {
		t.Error("a project was added to a studio that does not exist")
	}
	if err := (&files.Migrate1798100000{}).Up(db.WithContext(ctx)); err != nil || first != schema() {
		t.Errorf("running the migration itself again: %v, schema changed %v", err, first != schema())
	}
	execAll(ctx, t, db, `INSERT INTO studio_sessions (studio_id, role, task, task_text, status, started_at, last_event_at) VALUES (2, 'window', 't', 't', 'idle', `+at+`, `+at+`)`)
	if db.WithContext(ctx).Exec(`DELETE FROM studios WHERE id = 2`).Error == nil {
		t.Error("a studio with a session was deleted")
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM studio_projects WHERE studio_id = 2`, "1")
	execAll(ctx, t, db, `DELETE FROM studio_sessions WHERE studio_id = 2`)
	execAll(ctx, t, db, `DELETE FROM projects WHERE id = 2`)
	assertRows(ctx, t, db, `SELECT count(*) FROM studio_projects`, "2")
	execAll(ctx, t, db, `DELETE FROM studios WHERE id = 2`)
	assertRows(ctx, t, db, `SELECT studio_id || '>' || project_id FROM studio_projects`, "1>1")
	assertRows(ctx, t, db, `SELECT name FROM sqlite_master WHERE type = 'index' AND name = 'idx_studio_projects_project'`, "idx_studio_projects_project")
}

// Feature: 工作室任務資料表
//
//	Scenario: 前一版資料庫升級後多了任務、PM 對話與 worker 輸出三張表，session 重建後有 task_id 並保留 id 與 parent，舊事件保留 id 且沒有任務；重跑沒有變化；各欄位有限制；session、事件與輸出不能掛到別的工作室或別的任務
//	  Given 前一版的資料庫，有兩個工作室、一個結束的窗口與它的 worker、窗口的兩筆事件
//	  When 遷移兩次，再寫入各種列
//	  Then 第二次沒有改結構；session 與舊事件 id 不變、task_id 為空、序號保留；合法列可寫入；不合格與跨工作室的列被拒；刪任務帶走它的 session、事件與輸出
//
// spectra-scenario: studios / Third task is queued
// spectra-scenario: studios / Old output is removed first
func Test_Migrate_StudioPMLayout_AddsTheTaskTables(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(studioPMLayoutVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	at := "'2026-12-18 10:00:00+08:00'"
	execAll(ctx, t, db,
		`INSERT INTO studios (name, created_at, updated_at) VALUES ('整理', `+at+`, `+at+`)`,
		`INSERT INTO studios (name, created_at, updated_at) VALUES ('別的', `+at+`, `+at+`)`,
		`INSERT INTO studio_sessions (studio_id, role, task, task_text, status, started_at, ended_at, last_event_at) VALUES (1, 'window', 't', 't', 'done', `+at+`, `+at+`, `+at+`)`,
		`INSERT INTO studio_sessions (id, studio_id, role, parent_id, task, task_text, status, started_at, ended_at, last_event_at) VALUES (9, 1, 'worker', 1, 'w', 'w', 'done', `+at+`, `+at+`, `+at+`)`,
		`INSERT INTO studio_events (id, studio_id, session_id, kind, summary, created_at) VALUES (7, 1, 1, 'assigned', '指派', `+at+`)`,
		`INSERT INTO studio_events (id, studio_id, session_id, kind, summary, report_json, notify, created_at) VALUES (8, 1, 1, 'report', '完成', '{}', 1, `+at+`)`,
	)

	err := runVersions(ctx, db, io.Discard, versionsThrough(studioPMLayoutVersion))
	schema := func() string {
		return strings.Join(scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name LIKE 'studio%' AND sql IS NOT NULL ORDER BY name`), "\n")
	}
	first := schema()
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(studioPMLayoutVersion))
	itselfErr := (&files.Migrate1798200000{}).Up(db.WithContext(ctx))

	if err != nil || againErr != nil || itselfErr != nil || first != schema() {
		t.Fatalf("run %v, again %v, itself %v, schema changed %v", err, againErr, itselfErr, first != schema())
	}
	assertRows(ctx, t, db, `SELECT group_concat(id || ':' || coalesce(task_id, '-') || ':' || notify) FROM (SELECT * FROM studio_events ORDER BY id)`, "7:-:0,8:-:1")
	assertRows(ctx, t, db, `SELECT group_concat(id || ':' || coalesce(parent_id, '-') || ':' || coalesce(task_id, '-')) FROM (SELECT * FROM studio_sessions ORDER BY id)`, "1:-:-,9:1:-")
	assertRows(ctx, t, db, `SELECT seq FROM sqlite_sequence WHERE name = 'studio_sessions'`, "9")
	assertRows(ctx, t, db, `SELECT group_concat(name) FROM (SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name IN ('studio_sessions','studio_logs') AND sql IS NOT NULL ORDER BY name)`,
		"idx_studio_logs_created_at,idx_studio_logs_session,idx_studio_logs_task,idx_studio_sessions_one_window,idx_studio_sessions_parent,idx_studio_sessions_running,idx_studio_sessions_task")
	assertRows(ctx, t, db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")

	task := func(status, extra, values string) string {
		return `INSERT INTO studio_tasks (studio_id, title, task_text, status, created_at` + extra + `) VALUES (1, '整理 TODO', '整理 TODO', '` + status + `', ` + at + values + `)`
	}
	execAll(ctx, t, db,
		task("queued", "", ""),
		task("running", ", started_at, steps_json", ", "+at+`, '[{"text":"讀","mark":"done"}]'`),
		task("needs_you", ", started_at, question, options_json, asked_at", ", "+at+`, '要合併嗎', '[{"label":"合併"},{"label":"保留"}]', `+at),
		task("done", ", started_at, ended_at, answer, waited_seconds, result_event_id", ", "+at+", "+at+", 1, 30, 8"),
		`INSERT INTO studio_sessions (studio_id, role, task, task_text, status, started_at, last_event_at) VALUES (1, 'window', 'PM', 'PM', 'idle', `+at+`, `+at+`)`,
		`INSERT INTO studio_sessions (studio_id, role, parent_id, task_id, task, task_text, status, started_at, last_event_at) VALUES (1, 'worker', 10, 2, 't', 't', 'running', `+at+`, `+at+`)`,
		`INSERT INTO studio_sessions (studio_id, role, parent_id, task_id, task, task_text, status, started_at, last_event_at) VALUES (1, 'worker', 11, 2, 't', 't', 'running', `+at+`, `+at+`)`,
		`INSERT INTO studio_events (studio_id, task_id, kind, summary, created_at) VALUES (1, 2, 'answered', '保留', `+at+`)`,
		`INSERT INTO studio_events (studio_id, session_id, task_id, kind, summary, created_at) VALUES (1, 11, 2, 'steps', '步驟 1 項', `+at+`)`,
		`INSERT INTO studio_messages (studio_id, role, body, task_ids_json, created_at) VALUES (1, 'pm', '開了一件任務', '[2]', `+at+`)`,
		`INSERT INTO studio_logs (session_id, task_id, kind, body, created_at) VALUES (12, 2, 'tool', 'Read TODO.md', `+at+`)`,
		`INSERT INTO studio_tasks (studio_id, title, task_text, status, created_at) VALUES (2, '別的', '別的', 'queued', `+at+`)`,
	)
	rejected := map[string]string{
		"blank title":                      `INSERT INTO studio_tasks (studio_id, title, task_text, status, created_at) VALUES (1, ' ', 'x', 'queued', ` + at + `)`,
		"title of 61 characters":           `INSERT INTO studio_tasks (studio_id, title, task_text, status, created_at) VALUES (1, '` + strings.Repeat("名", 61) + `', 'x', 'queued', ` + at + `)`,
		"unknown task status":              task("paused", ", started_at", ", "+at),
		"queued with a start":              task("queued", ", started_at", ", "+at),
		"running without a start":          task("running", "", ""),
		"done without an end":              task("done", ", started_at", ", "+at),
		"needs_you without a question":     task("needs_you", ", started_at", ", "+at),
		"question without options":         task("needs_you", ", started_at, question, asked_at", ", "+at+", '要合併嗎', "+at),
		"one option":                       task("needs_you", ", started_at, question, options_json, asked_at", ", "+at+`, '要合併嗎', '[{"label":"合併"}]', `+at),
		"21 steps":                         task("running", ", started_at, steps_json", ", "+at+", '["+strings.TrimSuffix(strings.Repeat(`{},`, 21), ",")+"]'"),
		"answer 4":                         task("done", ", started_at, ended_at, answer", ", "+at+", "+at+", 4"),
		"task of no studio":                `INSERT INTO studio_tasks (studio_id, title, task_text, status, created_at) VALUES (99, 'x', 'x', 'queued', ` + at + `)`,
		"event with no session or task":    `INSERT INTO studio_events (studio_id, kind, summary, created_at) VALUES (1, 'progress', 'x', ` + at + `)`,
		"event of no task":                 `INSERT INTO studio_events (studio_id, task_id, kind, summary, created_at) VALUES (1, 99, 'answered', 'x', ` + at + `)`,
		"unknown message role":             `INSERT INTO studio_messages (studio_id, role, body, created_at) VALUES (1, 'worker', 'x', ` + at + `)`,
		"message of 4001 characters":       `INSERT INTO studio_messages (studio_id, role, body, created_at) VALUES (1, 'pm', '` + strings.Repeat("字", 4001) + `', ` + at + `)`,
		"message with six tasks":           `INSERT INTO studio_messages (studio_id, role, body, task_ids_json, created_at) VALUES (1, 'pm', 'x', '[1,2,3,4,5,6]', ` + at + `)`,
		"unknown log kind":                 `INSERT INTO studio_logs (session_id, task_id, kind, body, created_at) VALUES (11, 2, 'thought', 'x', ` + at + `)`,
		"empty log":                        `INSERT INTO studio_logs (session_id, task_id, kind, body, created_at) VALUES (11, 2, 'text', '', ` + at + `)`,
		"log of no session":                `INSERT INTO studio_logs (session_id, task_id, kind, body, created_at) VALUES (99, 2, 'text', 'x', ` + at + `)`,
		"log without a task":               `INSERT INTO studio_logs (session_id, kind, body, created_at) VALUES (11, 'text', 'x', ` + at + `)`,
		"log of another task":              `INSERT INTO studio_logs (session_id, task_id, kind, body, created_at) VALUES (11, 3, 'text', 'x', ` + at + `)`,
		"session of no task":               `UPDATE studio_sessions SET task_id = 99 WHERE id = 11`,
		"session of another studio's task": `UPDATE studio_sessions SET task_id = 5 WHERE id = 11`,
		"event of another studio's task":   `INSERT INTO studio_events (studio_id, task_id, kind, summary, created_at) VALUES (1, 5, 'answered', 'x', ` + at + `)`,
		"delete a studio with tasks":       `DELETE FROM studios WHERE id = 1`,
		"empty PM prompt":                  `INSERT INTO studio_pm_queue (studio_id, body, created_at) VALUES (1, '', ` + at + `)`,
		"PM prompt of no studio":           `INSERT INTO studio_pm_queue (studio_id, body, created_at) VALUES (99, 'x', ` + at + `)`,
		"PM prompt for task 0":             `INSERT INTO studio_pm_queue (studio_id, body, done_task, created_at) VALUES (1, 'x', 0, ` + at + `)`,
	}
	for name, statement := range rejected {
		if db.WithContext(ctx).Exec(statement).Error == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	execAll(ctx, t, db, `INSERT INTO studio_pm_queue (studio_id, body, done_task, created_at) VALUES (1, '[擁有者訊息 #1]', 2, `+at+`)`)
	assertRows(ctx, t, db, `SELECT name FROM sqlite_master WHERE type = 'index' AND name = 'idx_studio_pm_queue_studio'`, "idx_studio_pm_queue_studio")
	execAll(ctx, t, db, `DELETE FROM studio_sessions WHERE id = 12`, `DELETE FROM studio_tasks WHERE id = 2`)
	assertRows(ctx, t, db, `SELECT (SELECT count(*) FROM studio_sessions WHERE task_id = 2) || ',' || (SELECT count(*) FROM studio_events WHERE task_id = 2) || ',' ||
		(SELECT count(*) FROM studio_logs) || ',' || (SELECT count(*) FROM studio_messages)`, "0,0,0,1")
}
