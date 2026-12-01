package modelcatalog_test

import (
	"context"
	"errors"
	"testing"

	"telebrain/application/modelcatalog"
	domain "telebrain/domain/modelcatalog"
)

// store is an in-memory catalog.
type store struct {
	models map[string][]domain.Model
	fail   error
}

func (catalog *store) List(_ context.Context, profile string) ([]domain.Model, error) {
	return catalog.models[profile], catalog.fail
}

func (catalog *store) SetEnabled(_ context.Context, profile, modelID string, enabled bool) (bool, error) {
	if catalog.fail != nil {
		return false, catalog.fail
	}
	for index, model := range catalog.models[profile] {
		if model.ID == modelID {
			catalog.models[profile][index].Enabled = enabled
			return true, nil
		}
	}
	return false, nil
}

func newStore() *store {
	return &store{models: map[string][]domain.Model{
		"claude-code": {{ID: "haiku", Label: "Haiku", Source: "seed", Enabled: true}},
		"agy":         {{ID: "model-a", Label: "A", Source: "cli", Enabled: true}},
	}}
}

// Feature: 模型清單
//
//	Scenario: 列出 profile 的模型；缺少或未知的 profile 被拒；CLI profile 在沒有模型或要求刷新時帶「CLI 刷新失敗」的提示，claude-code 與已有模型的不帶（go-console-apis: Console API parity）
//	  Given claude-code 有內建模型、agy 有一個 CLI 模型、cursor 沒有任何模型
//	  When 列 claude-code、agy、agy 並要求刷新、cursor、空 profile、未知 profile、kiro
//	  Then claude-code 與 agy 不帶提示；agy 刷新與 cursor 帶提示（cursor 的清單為空）；空 profile 回「缺少 profile 參數」；未知回「未知的 profile：nope」，kiro 也是未知的 profile
func Test_ListModels(t *testing.T) {
	list := modelcatalog.NewListModels(newStore())

	claude, _ := list.Handle(t.Context(), "claude-code", true)
	agy, _ := list.Handle(t.Context(), "agy", false)
	refreshed, _ := list.Handle(t.Context(), "agy", true)
	cursor, _ := list.Handle(t.Context(), "cursor", false)
	_, missing := list.Handle(t.Context(), "", false)
	_, unknown := list.Handle(t.Context(), "nope", false)
	_, removed := list.Handle(t.Context(), "kiro", false)

	if claude.Notice != nil || len(claude.Models) != 1 || agy.Notice != nil || len(agy.Models) != 1 {
		t.Fatalf("claude %+v, agy %+v", claude, agy)
	}
	var refused *domain.Rejection
	if !errors.As(removed, &refused) || refused.Message != "未知的 profile：kiro" {
		t.Fatalf("kiro = %v", removed)
	}
	if refreshed.Notice == nil || *refreshed.Notice != modelcatalog.CLIRefreshUnavailable || len(refreshed.Models) != 1 || cursor.Notice == nil || len(cursor.Models) != 0 {
		t.Fatalf("refreshed %+v, cursor %+v", refreshed, cursor)
	}
	var rejected *domain.Rejection
	if !errors.As(missing, &rejected) || rejected.Message != "缺少 profile 參數" || !errors.As(unknown, &rejected) || rejected.Message != "未知的 profile：nope" {
		t.Fatalf("missing %v, unknown %v", missing, unknown)
	}
}

// Feature: 模型清單
//
//	Scenario: 切換模型啟用狀態：未知 profile 與空的 model_id 被拒，不存在的模型回找不到，成功後清單反映新狀態（go-console-apis: Console API parity）
//	  Given claude-code 的 haiku 為啟用
//	  When 關掉 haiku、關未知 profile 的模型、傳空 model_id、關不存在的模型
//	  Then haiku 變停用；其餘分別是「未知的 profile：nope」「model_id 不可為空」與 NotFound 的「找不到該模型」
func Test_ToggleModel(t *testing.T) {
	catalog := newStore()
	toggle := modelcatalog.NewToggleModel(catalog)

	switched := toggle.Handle(t.Context(), "claude-code", "haiku", false)
	unknown := toggle.Handle(t.Context(), "nope", "haiku", false)
	empty := toggle.Handle(t.Context(), "claude-code", "", false)
	missing := toggle.Handle(t.Context(), "claude-code", "missing-model", true)

	var rejection *domain.Rejection
	if switched != nil || catalog.models["claude-code"][0].Enabled {
		t.Fatalf("switched %v, models %+v", switched, catalog.models["claude-code"])
	}
	if !errors.As(unknown, &rejection) || rejection.Message != "未知的 profile：nope" || rejection.NotFound {
		t.Fatalf("unknown = %v", unknown)
	}
	if !errors.As(empty, &rejection) || rejection.Message != "model_id 不可為空" || rejection.NotFound {
		t.Fatalf("empty = %v", empty)
	}
	if !errors.As(missing, &rejection) || rejection.Message != "找不到該模型" || !rejection.NotFound {
		t.Fatalf("missing = %v", missing)
	}
}
