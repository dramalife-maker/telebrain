package migrate

import (
	"io"
	"strings"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"
)

// coordinatorStudioVersion is the migration of the owner messages of the main conversation and the coordinator's
// handovers.
const coordinatorStudioVersion = 1798300000

// Feature: 協調者派工給工作室的資料表
//
//	Scenario: 前一版資料庫升級後有 home_messages；工作室訊息保留 id 並以建立時間當說話時間；舊事件保留；任務與 PM 佇列多了來源；重跑沒有變化；各欄位有限制
//	  Given 前一版的資料庫，有一個工作室、一則擁有者訊息、一筆回報事件與一個排隊中的 PM 提示
//	  When 遷移兩次，再寫入各種列
//	  Then 第二次沒有改結構；舊訊息 said_at 等於 created_at、舊事件與序號保留；合法的協調者訊息、主場原話、handover 與問題通知可寫入；不合格的列被拒
//
// spectra-scenario: home-message-ids / Owner's message gets an id
func Test_Migrate_CoordinatorStudioTools(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(coordinatorStudioVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	at := "'2026-12-19 10:00:00+08:00'"
	execAll(ctx, t, db,
		`INSERT INTO studios (name, created_at, updated_at) VALUES ('整理', `+at+`, `+at+`)`,
		`INSERT INTO studio_sessions (studio_id, role, task, task_text, status, started_at, last_event_at) VALUES (1, 'window', 'PM', 'PM', 'running', `+at+`, `+at+`)`,
		`INSERT INTO studio_messages (id, studio_id, role, body, created_at) VALUES (5, 1, 'owner', '你好', `+at+`)`,
		`INSERT INTO studio_events (id, studio_id, session_id, kind, summary, report_json, notify, created_at) VALUES (8, 1, 1, 'report', '完成', '{}', 1, `+at+`)`,
		`INSERT INTO studio_pm_queue (studio_id, body, created_at) VALUES (1, '[擁有者訊息 #5]', `+at+`)`,
	)

	err := runVersions(ctx, db, io.Discard, versionsThrough(coordinatorStudioVersion))
	schema := func() string {
		return strings.Join(scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE (tbl_name LIKE 'studio%' OR tbl_name = 'home_messages') AND sql IS NOT NULL ORDER BY name`), "\n")
	}
	first := schema()
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(coordinatorStudioVersion))
	itselfErr := (&files.Migrate1798300000{}).Up(db.WithContext(ctx))

	if err != nil || againErr != nil || itselfErr != nil || first != schema() {
		t.Fatalf("run %v, again %v, itself %v, schema changed %v", err, againErr, itselfErr, first != schema())
	}
	assertRows(ctx, t, db, `SELECT id || ':' || role || ':' || said_at || ':' || quoted_json || ':' || coalesce(home_message_id, '-') FROM studio_messages`, "5:owner:2026-12-19 10:00:00+08:00:[]:-")
	assertRows(ctx, t, db, `SELECT id || ':' || kind || ':' || coalesce(detail_json, '-') || ':' || notify FROM studio_events`, "8:report:-:1")
	assertRows(ctx, t, db, `SELECT coalesce(source_message_id, '-') || ':' || handover FROM studio_pm_queue`, "-:0")
	assertRows(ctx, t, db, `SELECT seq FROM sqlite_sequence WHERE name = 'studio_messages'`, "5")
	assertRows(ctx, t, db, `SELECT group_concat(name) FROM (SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name IN ('studio_messages','studio_events','home_messages') AND sql IS NOT NULL ORDER BY name)`,
		"idx_home_messages_sent_at,idx_studio_events_created_at,idx_studio_events_reports,idx_studio_events_session,idx_studio_events_task,idx_studio_events_undelivered,idx_studio_events_unread_decisions,"+
			"idx_studio_messages_created_at,idx_studio_messages_studio")
	assertRows(ctx, t, db, `SELECT count(*) FROM pragma_foreign_key_check`, "0")

	execAll(ctx, t, db,
		`INSERT INTO home_messages (chat_id, thread_id, platform_message_id, body, sent_at, created_at) VALUES ('-100', '5', '501', '交給整理工作室', `+at+`, `+at+`)`,
		`INSERT INTO home_messages (chat_id, platform_message_id, body, attachments_json, sent_at, created_at) VALUES ('-100', '502', '', '[{"name":"a.png","photo":true}]', `+at+`, `+at+`)`,
		`INSERT INTO studio_messages (studio_id, role, body, home_message_id, said_at, created_at) VALUES (1, 'owner', '`+strings.Repeat("字", 4096)+`', 1, `+at+`, `+at+`)`,
		`INSERT INTO studio_messages (studio_id, role, body, quoted_json, said_at, created_at) VALUES (1, 'coordinator', '（沒有補充）', '[7]', `+at+`, `+at+`)`,
		`INSERT INTO studio_tasks (studio_id, title, task_text, status, source_message_id, created_at) VALUES (1, '整理', '整理', 'queued', 8, `+at+`)`,
		`INSERT INTO studio_events (studio_id, session_id, kind, summary, detail_json, notify, created_at) VALUES (1, 1, 'handover', 'PM 開了 1 件任務', '{"message_id":8}', 1, `+at+`)`,
		`INSERT INTO studio_events (studio_id, task_id, kind, summary, detail_json, notify, created_at) VALUES (1, 1, 'asked', '要合併嗎', '{"question":"要合併嗎"}', 1, `+at+`)`,
		`INSERT INTO studio_pm_queue (studio_id, body, source_message_id, handover, created_at) VALUES (1, '[協調者轉交 #8]', 8, 1, `+at+`)`,
	)
	rejected := map[string]string{
		"same platform message twice": `INSERT INTO home_messages (chat_id, platform_message_id, body, sent_at, created_at) VALUES ('-100', '501', 'x', ` + at + `, ` + at + `)`,
		"empty home message":          `INSERT INTO home_messages (chat_id, platform_message_id, body, sent_at, created_at) VALUES ('-100', '503', '', ` + at + `, ` + at + `)`,
		"home message of 4097":        `INSERT INTO home_messages (chat_id, platform_message_id, body, sent_at, created_at) VALUES ('-100', '504', '` + strings.Repeat("字", 4097) + `', ` + at + `, ` + at + `)`,
		"home message without a time": `INSERT INTO home_messages (chat_id, platform_message_id, body, sent_at, created_at) VALUES ('-100', '505', 'x', 'now', ` + at + `)`,
		"the same copy twice":         `INSERT INTO studio_messages (studio_id, role, body, home_message_id, said_at, created_at) VALUES (1, 'owner', 'x', 1, ` + at + `, ` + at + `)`,
		"a PM line with a copy":       `INSERT INTO studio_messages (studio_id, role, body, home_message_id, said_at, created_at) VALUES (1, 'pm', 'x', 2, ` + at + `, ` + at + `)`,
		"quotes outside a handover":   `INSERT INTO studio_messages (studio_id, role, body, quoted_json, said_at, created_at) VALUES (1, 'owner', 'x', '[1]', ` + at + `, ` + at + `)`,
		"four quotes":                 `INSERT INTO studio_messages (studio_id, role, body, quoted_json, said_at, created_at) VALUES (1, 'coordinator', 'x', '[1,2,3,4]', ` + at + `, ` + at + `)`,
		"message without said_at":     `INSERT INTO studio_messages (studio_id, role, body, created_at) VALUES (1, 'pm', 'x', ` + at + `)`,
		"handover without detail":     `INSERT INTO studio_events (studio_id, session_id, kind, summary, notify, created_at) VALUES (1, 1, 'handover', 'x', 1, ` + at + `)`,
		"detail on a progress":        `INSERT INTO studio_events (studio_id, session_id, kind, summary, detail_json, created_at) VALUES (1, 1, 'progress', 'x', '{}', ` + at + `)`,
		"notice of a progress":        `INSERT INTO studio_events (studio_id, session_id, kind, summary, notify, created_at) VALUES (1, 1, 'progress', 'x', 1, ` + at + `)`,
		"task of source 0":            `INSERT INTO studio_tasks (studio_id, title, task_text, status, source_message_id, created_at) VALUES (1, 'x', 'x', 'queued', 0, ` + at + `)`,
		"handover flag 2":             `INSERT INTO studio_pm_queue (studio_id, body, handover, created_at) VALUES (1, 'x', 2, ` + at + `)`,
	}
	for name, statement := range rejected {
		if db.WithContext(ctx).Exec(statement).Error == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
