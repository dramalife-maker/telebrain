package migrate

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"
)

// memoryColumnsVersion is the migration that gives memories a title, tag, expiry and source advice.
const memoryColumnsVersion = 1796480000

func memorySchema(ctx context.Context, t *testing.T, db *gorm.DB) []string {
	t.Helper()
	return scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name = 'memories' AND sql IS NOT NULL ORDER BY name`)
}

// Feature: 記憶的標題、標籤、有效期與來源
//
//	Scenario: 加四個可為空欄位，舊列不回填，CHECK 擋住超長與非日期，重跑沒有變化
//	  Given 前一版資料庫有一筆記憶
//	  When 遷移兩次，再寫入超長標題、超長標籤、不存在的日期與非日期格式
//	  Then 舊列四欄皆 NULL；第二次沒有改結構；不合法的值全部被拒；60 字標題、30 字標籤與合法日期可寫入
func Test_Migrate_MemoryColumns_AddsNullableColumnsOnce(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(memoryColumnsVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db, `INSERT INTO memories (id, content) VALUES (1, '舊記憶')`)

	err := runVersions(ctx, db, io.Discard, versionsThrough(memoryColumnsVersion))
	first := memorySchema(ctx, t, db)
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(memoryColumnsVersion))
	second := memorySchema(ctx, t, db)

	if err != nil || againErr != nil || !slices.Equal(first, second) {
		t.Fatalf("run %v, again %v, schema %v then %v", err, againErr, first, second)
	}
	assertRows(ctx, t, db, `SELECT content FROM memories WHERE title IS NULL AND tag IS NULL AND expires_at IS NULL AND source_advice_id IS NULL`, "舊記憶")
	for name, statement := range map[string]string{
		"title of 61 characters":  `UPDATE memories SET title = '` + strings.Repeat("字", 61) + `'`,
		"empty title":             `UPDATE memories SET title = ''`,
		"tag of 31 characters":    `UPDATE memories SET tag = '` + strings.Repeat("字", 31) + `'`,
		"empty tag":               `UPDATE memories SET tag = ''`,
		"day that does not exist": `UPDATE memories SET expires_at = '2026-02-30'`,
		"slashes":                 `UPDATE memories SET expires_at = '2026/12/12'`,
		"ten letters":             `UPDATE memories SET expires_at = 'abcdefghij'`,
		"date with a time":        `UPDATE memories SET expires_at = '2026-12-12 00:00'`,
	} {
		if db.WithContext(ctx).Exec(statement).Error == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	execAll(ctx, t, db, `UPDATE memories SET title = '`+strings.Repeat("字", 60)+`', tag = '`+strings.Repeat("字", 30)+`', expires_at = '2026-12-12', source_advice_id = 212`)
}
