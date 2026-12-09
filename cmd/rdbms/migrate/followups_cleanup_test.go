package migrate

import (
	"io"
	"testing"
)

// finishedFollowupsVersion is the migration that deletes the finished followups.
const finishedFollowupsVersion = 1796800000

const followupInsert = `INSERT INTO followups (id, title, prompt, chat_id, agent_type, next_run, attempt_count, status, result_summary, brain_notified) VALUES `

// Feature: 交辦追蹤清理
//
//	Scenario: 一次性刪除已放棄、已交付與舊的取消，留下進行中與結果待交付的；重跑沒有變化（async-mcp-followup: Abandoned followups are deleted and old finished rows are cleaned once / Cleanup keeps undelivered results）
//	  Given 前一版、五筆追蹤：active #5；done #1 有結果未交付；done #2 無結果（舊的取消）；done #3 已交付；abandoned #4（未通知）
//	  When 遷移兩次
//	  Then #5 與 #1 留下且欄位不變，#2、#3、#4 被刪除；第二次沒有改變任何列
//
// spectra-scenario: async-mcp-followup / Cleanup keeps undelivered results
func Test_Migrate_FinishedFollowups_KeepsActiveAndUndelivered(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(finishedFollowupsVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	const next = `'2026-12-09 09:00:00+08:00'`
	execAll(ctx, t, db, followupInsert+`
		(1, 'delivered later', 'p', 1, 'fake', `+next+`, 3, 'done', 'result one', 0),
		(2, 'old cancel', 'p', 1, 'fake', `+next+`, 1, 'done', NULL, 0),
		(3, 'delivered', 'p', 1, 'fake', `+next+`, 2, 'done', 'result three', 1),
		(4, 'abandoned', 'p', 1, 'fake', `+next+`, 24, 'abandoned', NULL, 0),
		(5, 'running', 'p', 1, 'fake', `+next+`, 4, 'active', NULL, 0)`)
	const kept = `SELECT group_concat(id || ':' || title || ':' || status || ':' || attempt_count || ':' || ifnull(result_summary, '-') || ':' || brain_notified, '|') FROM (SELECT * FROM followups ORDER BY id)`

	err := runVersions(ctx, db, io.Discard, versionsThrough(finishedFollowupsVersion))
	first := scanTexts(ctx, t, db, kept)
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(finishedFollowupsVersion))

	if err != nil || againErr != nil {
		t.Fatalf("run %v, again %v", err, againErr)
	}
	want := "1:delivered later:done:3:result one:0|5:running:active:4:-:0"
	assertRows(ctx, t, db, kept, want)
	if len(first) != 1 || first[0] != want {
		t.Fatalf("after the first run: %q", first)
	}
}

// Feature: 交辦追蹤清理
//
//	Scenario: 空表遷移不報錯（async-mcp-followup: Abandoned followups are deleted and old finished rows are cleaned once）
//	  Given 前一版、空的 followups
//	  When 遷移
//	  Then 成功且仍沒有列
func Test_Migrate_FinishedFollowups_EmptyTable(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(finishedFollowupsVersion-1)); err != nil {
		t.Fatal(err)
	}

	if err := runVersions(ctx, db, io.Discard, versionsThrough(finishedFollowupsVersion)); err != nil {
		t.Fatalf("empty table: %v", err)
	}

	assertRows(ctx, t, db, `SELECT count(*) FROM followups`, "0")
}

// Feature: 交辦追蹤清理
//
//	Scenario: done 的每種組合都照條件處理，只有「done、有結果、未交付」留下（async-mcp-followup: Abandoned followups are deleted and old finished rows are cleaned once）
//	  Given done 有結果未交付、done 有結果已交付、done 無結果未交付、done 無結果已通知、abandoned 有結果未通知
//	  When 遷移
//	  Then 只有第一筆留下
func Test_Migrate_FinishedFollowups_EveryDoneCombination(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(finishedFollowupsVersion-1)); err != nil {
		t.Fatal(err)
	}
	const next = `'2026-12-09 09:00:00+08:00'`
	execAll(ctx, t, db, followupInsert+`
		(1, 'a', 'p', 1, 'fake', `+next+`, 0, 'done', 'r', 0),
		(2, 'b', 'p', 1, 'fake', `+next+`, 0, 'done', 'r', 1),
		(3, 'c', 'p', 1, 'fake', `+next+`, 0, 'done', NULL, 0),
		(4, 'd', 'p', 1, 'fake', `+next+`, 0, 'done', NULL, 1),
		(5, 'e', 'p', 1, 'fake', `+next+`, 0, 'abandoned', 'r', 0)`)

	if err := runVersions(ctx, db, io.Discard, versionsThrough(finishedFollowupsVersion)); err != nil {
		t.Fatal(err)
	}

	assertRows(ctx, t, db, `SELECT group_concat(id, ',') FROM (SELECT id FROM followups ORDER BY id)`, "1")
}
