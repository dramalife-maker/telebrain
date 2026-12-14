package migrate

import (
	"io"
	"strings"
	"testing"
)

// inboxCandidateTitleVersion is the migration of the title of the inbox candidates.
const inboxCandidateTitleVersion = 1797500000

// Feature: 收件匣候選標題欄位
//
//	Scenario: 前一版資料庫升級後候選多一欄標題，舊列是 NULL，重跑不出錯；過長、空白、前後有空白的標題被拒（inbox-candidate-title: Classifier gives a title for tasks）
//	  Given 前一版、已有一個候選
//	  When 遷移兩次
//	  Then 舊候選標題是 NULL；40 字可寫；41 字、空字串、前後空白被拒
func Test_Migrate_InboxCandidateTitle(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(inboxCandidateTitleVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db, `INSERT INTO inbox_candidates (id, chat_id, message_id, label) VALUES (1, -1, 2, 'l')`)

	err := runVersions(ctx, db, io.Discard, versionsThrough(inboxCandidateTitleVersion))
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(inboxCandidateTitleVersion))

	if err != nil || againErr != nil {
		t.Fatalf("run %v, again %v", err, againErr)
	}
	assertRows(ctx, t, db, `SELECT title IS NULL FROM inbox_candidates`, "1")
	if err := db.WithContext(ctx).Exec(`UPDATE inbox_candidates SET title = ?`, strings.Repeat("字", 40)).Error; err != nil {
		t.Fatalf("40 characters: %v", err)
	}
	for name, title := range map[string]string{"41 characters": strings.Repeat("字", 41), "blank": "", "surrounding spaces": " a "} {
		if db.WithContext(ctx).Exec(`UPDATE inbox_candidates SET title = ?`, title).Error == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
