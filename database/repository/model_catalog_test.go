package repository

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"

	"pkg/rdbms"
)

// Feature: 模型清單
//
//	Scenario: 讀出 profile 的模型（內建 seed 與 CLI 取得的），依加入順序；開關只作用在存在的那一列（go-console-apis: Console API parity）
//	  Given 遷移後的資料庫（claude-code 帶內建模型）與一筆 kiro 的 cli 模型
//	  When 讀 claude-code 與 kiro、關掉 haiku、關掉不存在的模型
//	  Then claude-code 有 haiku 且為 seed、啟用；kiro 有 model-a 且為 cli；關 haiku 回 true 並讀回停用；關不存在的回 false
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
	if err := db.WithContext(ctx).Exec("INSERT INTO agent_models (profile, model_id, label, source, enabled) VALUES ('kiro', 'model-a', 'A', 'cli', 1)").Error; err != nil {
		t.Fatal(err)
	}
	repository := NewModelCatalogRepository(db)

	claude, claudeErr := repository.List(ctx, "claude-code")
	kiro, kiroErr := repository.List(ctx, "kiro")
	switched, switchedErr := repository.SetEnabled(ctx, "claude-code", "haiku", false)
	missing, missingErr := repository.SetEnabled(ctx, "claude-code", "no-such-model", false)
	after, _ := repository.List(ctx, "claude-code")

	if claudeErr != nil || kiroErr != nil || switchedErr != nil || missingErr != nil {
		t.Fatalf("errors %v %v %v %v", claudeErr, kiroErr, switchedErr, missingErr)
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
	if len(kiro) != 1 || kiro[0].ID != "model-a" || kiro[0].Label != "A" || kiro[0].Source != "cli" || !kiro[0].Enabled {
		t.Fatalf("kiro = %+v", kiro)
	}
}
