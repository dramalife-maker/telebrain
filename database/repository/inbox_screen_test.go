package repository

import (
	"maps"
	"testing"
	"time"

	"telebrain/domain/inbox"
)

// Feature: 群組訊息初篩結果
//
//	Scenario: 判斷結果寫入後可依時間列出；同一則訊息第二次寫入保留第一次的判斷；清理只刪較舊的
//	  Given 三則訊息的判斷，其中一則是 50 小時前的
//	  When 再寫一次第一則為不相關、列出 48 小時內的判斷、清理 48 小時前的
//	  Then 列出兩則，第一則仍是相關；清理刪掉一列，剩兩列
//
// spectra-scenario: inbox-proactive-advice / Unrelated chatter is not analyzed
func Test_InboxAdvice_ScreenVerdicts(t *testing.T) {
	ctx, db, repository := adviceDatabase(t)
	relevant, chatter, old := inbox.ScreenKey{ChatID: -100, MessageID: 800}, inbox.ScreenKey{ChatID: -100, MessageID: 801}, inbox.ScreenKey{ChatID: -200, MessageID: 5}
	if err := repository.RecordScreenVerdicts(ctx, []inbox.ScreenVerdict{{Key: relevant, Relevant: true}, {Key: chatter}}, adviceNow); err != nil {
		t.Fatal(err)
	}
	if err := repository.RecordScreenVerdicts(ctx, []inbox.ScreenVerdict{{Key: old, Relevant: true}}, adviceNow.Add(-50*time.Hour)); err != nil {
		t.Fatal(err)
	}

	again := repository.RecordScreenVerdicts(ctx, []inbox.ScreenVerdict{{Key: relevant}}, adviceNow)
	listed, listErr := repository.ListScreenVerdicts(ctx, adviceNow.Add(-inbox.ScreenVerdictRetention))
	pruned, pruneErr := repository.PruneScreenVerdicts(ctx, adviceNow.Add(-inbox.ScreenVerdictRetention))

	var left int64
	db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM inbox_screen_verdicts`).Scan(&left)
	want := map[inbox.ScreenKey]bool{relevant: true, chatter: false}
	if again != nil || listErr != nil || pruneErr != nil || !maps.Equal(listed, want) || pruned != 1 || left != 2 {
		t.Fatalf("again %v, list %v %v, prune %v %d, left %d", again, listed, listErr, pruneErr, pruned, left)
	}
}
