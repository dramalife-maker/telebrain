package repository

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/domain/modelcatalog"

	"pkg/rdbms"
)

// Feature: 模型清單
//
//	Scenario: 以 CLI 的清單取代 cli 模型：既有的保留啟用狀態並更新 label、新的啟用、消失的刪除，其他 profile 與 seed 列不動，重複套用同一份清單不再寫入（profile-model-catalog: SQLite caches profile model lists）
//	  Given cursor 有 model-a（停用）與 model-b（啟用）兩筆 cli 模型；agy 有一筆 cli 模型；claude-code 帶內建 seed
//	  When 以 model-a（label 改了）與 model-c 取代 cursor 的模型；再套用同一份；以 haiku 取代 claude-code 的 cli 模型
//	  Then cursor 依序是 model-a（停用、新 label）與 model-c（啟用）；model-b 被刪；agy 不變；第二次套用後 cursor 不變且沒有改到任何列；claude-code 的 haiku 仍是 seed
//
// spectra-scenario: profile-model-catalog / CLI refresh preserves enabled and prunes dropped models
func Test_ModelCatalogRepository_ReplaceCLIModels(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "models.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		"INSERT INTO agent_models (profile, model_id, label, source, enabled, fetched_at) VALUES ('cursor', 'model-a', 'Old A', 'cli', 0, '2000-01-01 00:00:00')",
		"INSERT INTO agent_models (profile, model_id, label, source, enabled) VALUES ('cursor', 'model-b', 'B', 'cli', 1)",
		"INSERT INTO agent_models (profile, model_id, label, source, enabled) VALUES ('agy', 'model-x', 'X', 'cli', 1)",
	} {
		if err := db.WithContext(ctx).Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	repository := NewModelCatalogRepository(db)
	next := []modelcatalog.CLIModel{{ID: "model-a", Label: "New A"}, {ID: "model-c", Label: "C"}}

	firstErr := repository.ReplaceCLIModels(ctx, "cursor", next)
	var stamp string
	if err := db.WithContext(ctx).Raw("SELECT fetched_at FROM agent_models WHERE profile = 'cursor' AND model_id = 'model-a'").Scan(&stamp).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.WithContext(ctx).Exec("UPDATE agent_models SET fetched_at = '2001-01-01 00:00:00' WHERE profile = 'cursor'").Error; err != nil {
		t.Fatal(err)
	}
	secondErr := repository.ReplaceCLIModels(ctx, "cursor", next)
	var untouched int
	if err := db.WithContext(ctx).Raw("SELECT COUNT(*) FROM agent_models WHERE profile = 'cursor' AND fetched_at = '2001-01-01 00:00:00'").Scan(&untouched).Error; err != nil {
		t.Fatal(err)
	}
	seedErr := repository.ReplaceCLIModels(ctx, "claude-code", []modelcatalog.CLIModel{{ID: "haiku", Label: "From CLI"}})

	cursor, _ := repository.List(ctx, "cursor")
	agy, _ := repository.List(ctx, "agy")
	claude, _ := repository.List(ctx, "claude-code")
	if firstErr != nil || secondErr != nil || seedErr != nil {
		t.Fatalf("errors %v %v %v", firstErr, secondErr, seedErr)
	}
	want := []modelcatalog.Model{{ID: "model-a", Label: "New A", Source: "cli", Enabled: false}, {ID: "model-c", Label: "C", Source: "cli", Enabled: true}}
	if !slices.Equal(cursor, want) {
		t.Fatalf("cursor = %+v", cursor)
	}
	if len(agy) != 1 || agy[0].ID != "model-x" || !agy[0].Enabled {
		t.Fatalf("agy = %+v", agy)
	}
	if stamp == "2000-01-01 00:00:00" || untouched != 2 {
		t.Fatalf("the changed label kept its old fetched_at %q, unchanged rows left alone: %d of 2", stamp, untouched)
	}
	for _, model := range claude {
		if model.ID == "haiku" && (model.Source != "seed" || model.Label == "From CLI") {
			t.Fatalf("the seed row was changed: %+v", model)
		}
	}
}

// Feature: 模型清單
//
//	Scenario: 讀出 profile 的模型（內建 seed 與 CLI 取得的），依加入順序；開關只作用在存在的那一列（go-console-apis: Console API parity）
//	  Given 遷移後的資料庫（claude-code 帶內建模型）與一筆 agy 的 cli 模型
//	  When 讀 claude-code 與 agy、關掉 haiku、關掉不存在的模型
//	  Then claude-code 有 haiku 且為 seed、啟用；agy 有 model-a 且為 cli；關 haiku 回 true 並讀回停用；關不存在的回 false
func Test_ModelCatalogRepository_ListAndSetEnabled(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "models.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := db.WithContext(ctx).Exec("INSERT INTO agent_models (profile, model_id, label, source, enabled) VALUES ('agy', 'model-a', 'A', 'cli', 1)").Error; err != nil {
		t.Fatal(err)
	}
	repository := NewModelCatalogRepository(db)

	claude, claudeErr := repository.List(ctx, "claude-code")
	agy, agyErr := repository.List(ctx, "agy")
	switched, switchedErr := repository.SetEnabled(ctx, "claude-code", "haiku", false)
	missing, missingErr := repository.SetEnabled(ctx, "claude-code", "no-such-model", false)
	after, _ := repository.List(ctx, "claude-code")

	if claudeErr != nil || agyErr != nil || switchedErr != nil || missingErr != nil {
		t.Fatalf("errors %v %v %v %v", claudeErr, agyErr, switchedErr, missingErr)
	}
	var haiku, haikuAfter *bool
	for index, model := range claude {
		if model.ID == "haiku" && model.Source == "seed" {
			haiku = &claude[index].Enabled
		}
	}
	for index, model := range after {
		if model.ID == "haiku" {
			haikuAfter = &after[index].Enabled
		}
	}
	if haiku == nil || !*haiku || haikuAfter == nil || *haikuAfter || !switched || missing {
		t.Fatalf("haiku %v then %v, switched %v, missing %v", haiku, haikuAfter, switched, missing)
	}
	if len(agy) != 1 || agy[0].ID != "model-a" || agy[0].Label != "A" || agy[0].Source != "cli" || !agy[0].Enabled {
		t.Fatalf("agy = %+v", agy)
	}
}
