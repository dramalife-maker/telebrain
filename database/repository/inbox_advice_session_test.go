package repository

import (
	"testing"

	"telebrain/domain/inbox"
)

// Feature: 建議的大腦 session 紀錄
//
//	Scenario: 紀錄依建議存放，寫兩次只留一列且為新值，已解決的建議讀不到，刪除批次連帶刪除
//	  Given 兩則已送出的建議，其中一則有紀錄
//	  When 讀取、覆寫、把其中一則標為已解決、刪除另一則
//	  Then 沒紀錄的讀不到；覆寫後只剩一列新值；已解決的讀不到但資料列仍在；刪除批次後資料列消失
func Test_InboxAdviceRepository_AdviceSessionRecord(t *testing.T) {
	ctx, db, repository := adviceDatabase(t)
	first := sentBatch(ctx, t, repository, 1, 900)
	second := sentBatch(ctx, t, repository, 2, 901)

	_, noneFound, noneErr := repository.LoadSession(ctx, first)
	saveErr := repository.SaveSession(ctx, first, inbox.AdviceSession{Agent: "claude-code", SessionID: "s-1"})
	overwriteErr := repository.SaveSession(ctx, first, inbox.AdviceSession{Agent: "codex", SessionID: "s-2"})
	loaded, loadedFound, loadErr := repository.LoadSession(ctx, first)
	var rows int64
	db.Raw(`SELECT count(*) FROM inbox_advice_sessions WHERE advice_id = ?`, first).Scan(&rows)

	if noneFound || noneErr != nil || saveErr != nil || overwriteErr != nil || loadErr != nil || !loadedFound || rows != 1 ||
		loaded.Agent != "codex" || loaded.SessionID != "s-2" {
		t.Fatalf("none %v %v, save %v %v, loaded %+v %v %v, rows %d", noneFound, noneErr, saveErr, overwriteErr, loaded, loadedFound, loadErr, rows)
	}

	_ = repository.SaveSession(ctx, second, inbox.AdviceSession{Agent: "claude-code", SessionID: "s-3"})
	if err := db.Exec(`UPDATE inbox_advice_batches SET resolved_at = '2026-12-03 09:00:00+08:00' WHERE id = ?`, first).Error; err != nil {
		t.Fatal(err)
	}
	_, resolvedFound, resolvedErr := repository.LoadSession(ctx, first)
	var kept int64
	db.Raw(`SELECT count(*) FROM inbox_advice_sessions WHERE advice_id = ?`, first).Scan(&kept)
	if resolvedFound || resolvedErr != nil || kept != 1 {
		t.Fatalf("resolved advice found %v err %v, row kept %d", resolvedFound, resolvedErr, kept)
	}

	if err := db.Exec(`DELETE FROM inbox_advice_batches WHERE id = ?`, second).Error; err != nil {
		t.Fatal(err)
	}
	var afterDelete int64
	db.Raw(`SELECT count(*) FROM inbox_advice_sessions WHERE advice_id = ?`, second).Scan(&afterDelete)
	if afterDelete != 0 {
		t.Fatalf("%d rows remain after the batch was deleted", afterDelete)
	}
}

// Feature: 建議的大腦 session 紀錄
//
//	Scenario: 空白的 agent 或 session id 不寫入
//	  Given 一則已送出的建議
//	  When 以空白 agent、空白 session id 儲存
//	  Then 兩次都失敗，沒有資料列
func Test_InboxAdviceRepository_AdviceSessionRefusesBlankValues(t *testing.T) {
	ctx, db, repository := adviceDatabase(t)
	id := sentBatch(ctx, t, repository, 1, 900)

	blankAgent := repository.SaveSession(ctx, id, inbox.AdviceSession{Agent: "  ", SessionID: "s"})
	blankSession := repository.SaveSession(ctx, id, inbox.AdviceSession{Agent: "claude-code", SessionID: ""})

	var rows int64
	db.Raw(`SELECT count(*) FROM inbox_advice_sessions`).Scan(&rows)
	if blankAgent == nil || blankSession == nil || rows != 0 {
		t.Fatalf("blank agent %v, blank session %v, rows %d", blankAgent, blankSession, rows)
	}
}
