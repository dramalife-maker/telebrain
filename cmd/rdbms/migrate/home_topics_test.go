package migrate

import (
	"io"
	"strings"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"
)

// homeTopicsVersion is the migration of the topics telebrain makes in the owner's private chat.
const homeTopicsVersion = 1798800000

// Feature: 主場私聊五個主題的資料表
//
//	Scenario: 前一版升級後有 home_topics；重跑沒有變化；一種主題只能有一個使用中與一筆建不起來的紀錄，舊主題不限
//	  Given 前一版的資料庫
//	  When 遷移兩次，再寫入各種列
//	  Then 結構沒有再變；第二個使用中、第二筆被拒、重複的主題編號、沒有編號的使用中主題、有編號的被拒、不認得的種類都被擋
//
// spectra-scenario: telegram-home-topics / Restart creates nothing
func Test_Migrate_HomeTopics(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(homeTopicsVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}

	err := runVersions(ctx, db, io.Discard, versionsThrough(homeTopicsVersion))
	schema := func() string {
		return strings.Join(scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name = 'home_topics' AND sql IS NOT NULL ORDER BY name`), "\n")
	}
	first := schema()
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(homeTopicsVersion))
	itselfErr := (&files.Migrate1798800000{}).Up(db.WithContext(ctx))

	if err != nil || againErr != nil || itselfErr != nil || first == "" || first != schema() {
		t.Fatalf("run %v, again %v, itself %v, schema %q then %q", err, againErr, itselfErr, first, schema())
	}
	at := "'2026-12-26 10:00:00+08:00'"
	row := func(chat, kind, thread, status string) string {
		return `INSERT INTO home_topics (chat_id, kind, thread_id, status, created_at) VALUES (` + chat + `, '` + kind + `', ` + thread + `, '` + status + `', ` + at + `)`
	}
	execAll(ctx, t, db,
		row("1001", "studio", "310", "retired"), row("1001", "studio", "311", "retired"), row("1001", "studio", "312", "active"),
		row("1001", "studio", "NULL", "refused"), row("1001", "inbox", "314", "active"), row("1002", "studio", "312", "active"),
	)
	for name, refused := range map[string]string{
		"second active topic":     row("1001", "studio", "399", "active"),
		"second refusal":          row("1001", "studio", "NULL", "refused"),
		"topic of two kinds":      row("1001", "todos", "312", "active"),
		"active without a topic":  row("1001", "todos", "NULL", "active"),
		"refusal with a topic":    row("1001", "todos", "398", "refused"),
		"unknown kind":            row("1001", "news", "397", "active"),
		"creation time in UTC":    `INSERT INTO home_topics (chat_id, kind, thread_id, status, created_at) VALUES (1001, 'todos', 396, 'active', '2026-12-26T02:00:00Z')`,
		"topic id that is not >0": row("1001", "todos", "0", "active"),
	} {
		if err := db.WithContext(ctx).Exec(refused).Error; err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
