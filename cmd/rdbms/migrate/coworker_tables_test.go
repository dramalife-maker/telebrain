package migrate

import (
	"context"
	"io"
	"slices"
	"testing"

	"gorm.io/gorm"
)

// coworkerVersion is the migration of the coworker group columns and coworker_questions.
const coworkerVersion = 1796600000

func coworkerSchema(ctx context.Context, t *testing.T, db *gorm.DB) []string {
	t.Helper()
	return scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name IN ('chat_allowed', 'coworker_questions') AND sql IS NOT NULL ORDER BY name`)
}

// Feature: 同事群組的資料表
//
//	Scenario: chat_allowed 加 kind 與 memory_tags_json、建立 coworker_questions 與三個索引；重跑沒有變化
//	  Given 前一版、已有一個允許聊天的資料庫
//	  When 遷移兩次
//	  Then 既有聊天是 trusted、標籤為 NULL；第二次沒有改結構
func Test_Migrate_Coworker_CreatesOnce(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(coworkerVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db, `INSERT INTO chat_allowed (chat_id, user_ids_json, require_mention) VALUES (-100, '[1]', 0)`)

	err := runVersions(ctx, db, io.Discard, versionsThrough(coworkerVersion))
	first := coworkerSchema(ctx, t, db)
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(coworkerVersion))
	second := coworkerSchema(ctx, t, db)

	indexes := scanTexts(ctx, t, db, `SELECT name FROM sqlite_master WHERE type = 'index' AND sql IS NOT NULL AND tbl_name = 'coworker_questions' ORDER BY name`)
	if err != nil || againErr != nil || !slices.Equal(first, second) || !slices.Equal(indexes, []string{"idx_cq_created", "idx_cq_notice", "idx_cq_pending"}) {
		t.Fatalf("run %v, again %v, indexes %v", err, againErr, indexes)
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM chat_allowed WHERE kind = 'trusted' AND memory_tags_json IS NULL`, "1")
}

// Feature: 同事群組的資料表
//
//	Scenario: CHECK 擋下不合格的類型、標籤與轉問列
//	  Given 已遷移的資料庫
//	  When 寫入各種不合格與合格的列
//	  Then 不合格的全部被拒；合格的寫入
func Test_Migrate_Coworker_Constraints(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(coworkerVersion)); err != nil {
		t.Fatal(err)
	}
	const at = `'2026-12-08 21:00:00+08:00'`
	const chat = `INSERT INTO chat_allowed (chat_id, user_ids_json, kind, memory_tags_json) VALUES `
	const question = `INSERT INTO coworker_questions (chat_id, asker_name, asker_message_id, question, status, notice_chat_id, notice_message_id, answer, created_at, answered_at) VALUES `
	bad := map[string]string{
		"unknown kind":            chat + `(1, '[1]', 'guest', NULL)`,
		"tags not an array":       chat + `(1, '[1]', 'coworker', '{"a":1}')`,
		"eleven tags":             chat + `(1, '[1]', 'coworker', '["1","2","3","4","5","6","7","8","9","10","11"]')`,
		"empty asker":             question + `(-100, '', 5, 'q', 'pending', NULL, NULL, NULL, ` + at + `, NULL)`,
		"long question":           question + `(-100, 'Paul', 5, printf('%.*c', 501, 'a'), 'pending', NULL, NULL, NULL, ` + at + `, NULL)`,
		"unknown status":          question + `(-100, 'Paul', 5, 'q', 'done', NULL, NULL, NULL, ` + at + `, ` + at + `)`,
		"pending with an end":     question + `(-100, 'Paul', 5, 'q', 'pending', NULL, NULL, NULL, ` + at + `, ` + at + `)`,
		"answered without an end": question + `(-100, 'Paul', 5, 'q', 'answered', NULL, NULL, 'a', ` + at + `, NULL)`,
		"dismissed with answer":   question + `(-100, 'Paul', 5, 'q', 'dismissed', NULL, NULL, 'a', ` + at + `, ` + at + `)`,
		"notice without chat":     question + `(-100, 'Paul', 5, 'q', 'pending', NULL, 9, NULL, ` + at + `, NULL)`,
		"utc time":                question + `(-100, 'Paul', 5, 'q', 'pending', NULL, NULL, NULL, '2026-12-08 13:00:00', NULL)`,
	}
	for name, statement := range bad {
		if db.WithContext(ctx).Exec(statement).Error == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	execAll(ctx, t, db,
		chat+`(1, '[1]', 'coworker', '["B 專案"]')`,
		question+`(-100, 'Paul', 5, 'q', 'pending', 1, 9, NULL, `+at+`, NULL)`,
		question+`(-100, 'Paul', 6, 'q', 'answered', NULL, NULL, 'a', `+at+`, `+at+`)`,
		question+`(-100, 'Paul', 7, 'q', 'dismissed', NULL, NULL, NULL, `+at+`, `+at+`)`,
	)
	if db.WithContext(ctx).Exec(question+`(-100, 'Paul', 8, 'q', 'pending', 1, 9, NULL, `+at+`, NULL)`).Error == nil {
		t.Error("two questions of one notice were accepted")
	}
}
