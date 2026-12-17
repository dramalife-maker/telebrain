package migrate

import (
	"io"
	"strings"
	"testing"
)

// aiRunsVersion is the migration that creates ai_runs.
const aiRunsVersion = 1797800000

// Feature: AI 用量資料表
//
//	Scenario: 建立 ai_runs 與 ended_at 索引，重跑沒有變化；時間要 +08:00、ok 只收 0/1、用途不可空，token 可為空
//	  Given 前一版資料庫
//	  When 遷移兩次，再寫入各種列
//	  Then 第二次沒有改結構；索引只有 ended_at 那一個；不合格的列被拒；token 為空的列可寫入
//
// spectra-scenario: ai-usage / Successful turn is stored
func Test_Migrate_AIRuns_CreatedOnce(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(aiRunsVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}

	err := runVersions(ctx, db, io.Discard, versionsThrough(aiRunsVersion))
	schema := func() string {
		return strings.Join(scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name = 'ai_runs' AND sql IS NOT NULL ORDER BY name`), "\n")
	}
	first := schema()
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(aiRunsVersion))

	if err != nil || againErr != nil || first != schema() {
		t.Fatalf("run %v, again %v, schema changed %v", err, againErr, first != schema())
	}
	assertRows(ctx, t, db, `SELECT group_concat(name) FROM sqlite_master WHERE type = 'index' AND tbl_name = 'ai_runs' AND sql IS NOT NULL`, "idx_ai_runs_ended_at")
	for name, statement := range map[string]string{
		"time without zone": `INSERT INTO ai_runs (ended_at, kind, ok) VALUES ('2026-12-17 10:00:00', 'chat', 1)`,
		"ok out of range":   `INSERT INTO ai_runs (ended_at, kind, ok) VALUES ('2026-12-17 10:00:00+08:00', 'chat', 2)`,
		"empty kind":        `INSERT INTO ai_runs (ended_at, kind, ok) VALUES ('2026-12-17 10:00:00+08:00', '', 1)`,
		"negative tokens":   `INSERT INTO ai_runs (ended_at, kind, ok, input_tokens) VALUES ('2026-12-17 10:00:00+08:00', 'chat', 1, -1)`,
	} {
		if db.WithContext(ctx).Exec(statement).Error == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	execAll(ctx, t, db, `INSERT INTO ai_runs (ended_at, kind, ok) VALUES ('2026-12-17 10:00:00+08:00', 'chat', 1)`)
	assertRows(ctx, t, db, `SELECT count(*) FROM ai_runs WHERE input_tokens IS NULL AND tool_calls = 0`, "1")
}
