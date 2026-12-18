package repository

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/domain/usage"

	"pkg/rdbms"
	"pkg/taipei"
)

func aiRunDatabase(t *testing.T) (context.Context, *AIRunRepository) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "usage.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	return ctx, NewAIRunRepository(db)
}

func tokenCount(value int64) *int64 { return &value }

// Feature: AI 用量資料表
//
//	Scenario: 寫入的回合原樣讀回，依結束時間排；沒回報的 token 讀回仍是空；最早一筆的時間；清掉 90 天前的
//	  Given 空資料表，沒有最早一筆
//	  When 寫入 100 天前、昨天的排程與今天沒回報的兩筆
//	  Then 讀昨天以後的兩筆照時間排、欄位相同；最早一筆是 100 天前；清理 90 天前刪 1 筆，最早一筆變昨天
//
// spectra-scenario: ai-usage / Timed-out turn is stored
// spectra-scenario: ai-usage / Old rows are pruned
func Test_AIRunRepository_RecordsReadsAndPrunes(t *testing.T) {
	ctx, repository := aiRunDatabase(t)
	now := time.Date(2026, 12, 17, 17, 40, 0, 0, taipei.Location)
	if first, err := repository.FirstEndedAt(ctx); err != nil || first != nil {
		t.Fatalf("first of an empty table = %v, %v", first, err)
	}
	id, title := int64(12), "每日早報"
	old := usage.Run{EndedAt: now.AddDate(0, 0, -100), Kind: "chat", Agent: "claude-code", OK: true}
	scheduled := usage.Run{EndedAt: now.AddDate(0, 0, -1), Kind: "schedule", ScheduleID: &id, ScheduleTitle: &title, Agent: "codex", Model: "gpt-5",
		Effort: "high", DurationMS: 12345, OK: true, InputTokens: tokenCount(8000), OutputTokens: tokenCount(900), CacheReadTokens: tokenCount(42000), ToolCalls: 3}
	unreported := usage.Run{EndedAt: now.In(time.UTC), Kind: "coworker", Agent: "agy", Model: "default", DurationMS: 300000, OK: false}
	for _, run := range []usage.Run{unreported, old, scheduled} {
		if err := repository.Record(ctx, run); err != nil {
			t.Fatal(err)
		}
	}

	runs, err := repository.Since(ctx, now.AddDate(0, 0, -2))
	if err != nil || len(runs) != 2 {
		t.Fatalf("since = %+v, %v", runs, err)
	}
	got := runs[0]
	if !got.EndedAt.Equal(scheduled.EndedAt) || got.Kind != "schedule" || *got.ScheduleID != 12 || *got.ScheduleTitle != title || got.Model != "gpt-5" ||
		got.Effort != "high" || got.DurationMS != 12345 || !got.OK || *got.InputTokens != 8000 || *got.CacheReadTokens != 42000 || got.CacheWriteTokens != nil || got.ToolCalls != 3 {
		t.Errorf("scheduled run read back as %+v", got)
	}
	if last := runs[1]; !last.EndedAt.Equal(now) || last.OK || last.InputTokens != nil || last.OutputTokens != nil || last.ScheduleID != nil {
		t.Errorf("unreported run read back as %+v", last)
	}
	if first, err := repository.FirstEndedAt(ctx); err != nil || first == nil || !first.Equal(old.EndedAt) {
		t.Fatalf("first = %v, %v", first, err)
	}

	deleted, err := repository.Prune(ctx, now.AddDate(0, 0, -usage.RetentionDays))

	if err != nil || deleted != 1 {
		t.Fatalf("prune deleted %d, %v", deleted, err)
	}
	if first, _ := repository.FirstEndedAt(ctx); first == nil || !first.Equal(scheduled.EndedAt) {
		t.Errorf("first after prune = %v", first)
	}
}

// Feature: AI 用量資料表
//
//	Scenario: 工作室的回合帶工作室編號與名稱，其他回合讀回仍是空
//	  Given 一筆工作室 PM 的回合與一筆主對話的回合
//	  When 寫入並讀回
//	  Then 工作室那筆帶 studio_id 7 與名稱「整理」，另一筆兩欄都是空
//
// spectra-scenario: studios / Studio turns are recorded as usage
func Test_AIRunRepository_RecordsTheStudioOfATurn(t *testing.T) {
	ctx, repository := aiRunDatabase(t)
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, taipei.Location)
	studioID, studioName := int64(7), "整理"
	for _, run := range []usage.Run{
		{EndedAt: now, Kind: "studio_window", StudioID: &studioID, StudioName: &studioName, Agent: "claude-code", OK: true},
		{EndedAt: now.Add(time.Minute), Kind: "chat", Agent: "claude-code", OK: true},
	} {
		if err := repository.Record(ctx, run); err != nil {
			t.Fatal(err)
		}
	}

	runs, err := repository.Since(ctx, now.Add(-time.Hour))

	if err != nil || len(runs) != 2 || runs[0].StudioID == nil || *runs[0].StudioID != 7 || runs[0].StudioName == nil || *runs[0].StudioName != "整理" || runs[1].StudioID != nil || runs[1].StudioName != nil {
		t.Fatalf("runs %+v, %v", runs, err)
	}
}
