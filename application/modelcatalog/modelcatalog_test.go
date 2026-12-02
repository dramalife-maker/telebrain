package modelcatalog_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"telebrain/application/modelcatalog"
	domain "telebrain/domain/modelcatalog"
)

// store is an in-memory catalog.
type store struct {
	mutex  sync.Mutex
	models map[string][]domain.Model
	fail   error
}

func (catalog *store) List(_ context.Context, profile string) ([]domain.Model, error) {
	catalog.mutex.Lock()
	defer catalog.mutex.Unlock()
	return append([]domain.Model(nil), catalog.models[profile]...), catalog.fail
}

func (catalog *store) SetEnabled(_ context.Context, profile, modelID string, enabled bool) (bool, error) {
	catalog.mutex.Lock()
	defer catalog.mutex.Unlock()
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

// ReplaceCLIModels keeps the enabled value of a stored model and enables a new one.
func (catalog *store) ReplaceCLIModels(_ context.Context, profile string, models []domain.CLIModel) error {
	catalog.mutex.Lock()
	defer catalog.mutex.Unlock()
	enabled := map[string]bool{}
	for _, model := range catalog.models[profile] {
		enabled[model.ID] = model.Enabled
	}
	var replaced []domain.Model
	for _, model := range models {
		isEnabled, isStored := enabled[model.ID]
		replaced = append(replaced, domain.Model{ID: model.ID, Label: model.Label, Source: domain.SourceCLI, Enabled: isEnabled || !isStored})
	}
	catalog.models[profile] = replaced
	return nil
}

func newStore() *store {
	return &store{models: map[string][]domain.Model{
		"claude-code": {{ID: "haiku", Label: "Haiku", Source: "seed", Enabled: true}},
		"agy":         {{ID: "model-a", Label: "A", Source: "cli", Enabled: true}},
	}}
}

// reader is a CLI that answers from a function and counts the reads.
type reader struct {
	reads atomic.Int32
	read  func(ctx context.Context, profile string) ([]domain.CLIModel, error)
}

func (cli *reader) ReadModels(ctx context.Context, profile string) ([]domain.CLIModel, error) {
	cli.reads.Add(1)
	return cli.read(ctx, profile)
}

func answering(models ...domain.CLIModel) *reader {
	return &reader{read: func(context.Context, string) ([]domain.CLIModel, error) { return models, nil }}
}

func failing(err error) *reader {
	return &reader{read: func(context.Context, string) ([]domain.CLIModel, error) { return nil, err }}
}

// Feature: 模型清單
//
//	Scenario: 列出 profile 的模型；缺少或未知的 profile 被拒；claude-code 與已有模型又沒要求刷新的 profile 不讀 CLI（go-console-apis: Console API parity）
//	  Given claude-code 有內建模型、agy 有一個 CLI 模型
//	  When 列 claude-code（要求刷新）、agy、空 profile、未知 profile、kiro
//	  Then 清單照存的內容、沒有提示、CLI 一次都沒讀；空 profile 回「缺少 profile 參數」；未知回「未知的 profile：nope」，kiro 也是未知的 profile
func Test_ListModels(t *testing.T) {
	cli := answering()
	list := modelcatalog.NewListModels(newStore(), cli)

	claude, _ := list.Handle(t.Context(), "claude-code", true)
	agy, _ := list.Handle(t.Context(), "agy", false)
	_, missing := list.Handle(t.Context(), "", false)
	_, unknown := list.Handle(t.Context(), "nope", false)
	_, removed := list.Handle(t.Context(), "kiro", false)

	if claude.Notice != nil || len(claude.Models) != 1 || agy.Notice != nil || len(agy.Models) != 1 || cli.reads.Load() != 0 {
		t.Fatalf("claude %+v, agy %+v, reads %d", claude, agy, cli.reads.Load())
	}
	var refused *domain.Rejection
	if !errors.As(removed, &refused) || refused.Message != "未知的 profile：kiro" {
		t.Fatalf("kiro = %v", removed)
	}
	var rejected *domain.Rejection
	if !errors.As(missing, &rejected) || rejected.Message != "缺少 profile 參數" || !errors.As(unknown, &rejected) || rejected.Message != "未知的 profile：nope" {
		t.Fatalf("missing %v, unknown %v", missing, unknown)
	}
}

// Feature: 模型清單
//
//	Scenario: 刷新成功時以 CLI 的清單取代 cli 模型，保留既有的啟用狀態、新模型啟用、消失的模型刪除（profile-model-catalog: CLI-backed profiles refresh their model lists from the CLI）
//	  Given agy 有 model-a（停用）與 model-b，CLI 現在列出 model-a 與 model-c
//	  When 列 agy 並要求刷新
//	  Then 清單是 model-a（仍停用）與 model-c（啟用），沒有提示，CLI 讀一次
func Test_ListModels_RefreshReplacesTheCLIModels(t *testing.T) {
	catalog := newStore()
	catalog.models["agy"] = []domain.Model{{ID: "model-a", Label: "A", Source: "cli", Enabled: false}, {ID: "model-b", Label: "B", Source: "cli", Enabled: true}}
	cli := answering(domain.CLIModel{ID: "model-a", Label: "A"}, domain.CLIModel{ID: "model-c", Label: "C"})

	listing, err := modelcatalog.NewListModels(catalog, cli).Handle(t.Context(), "agy", true)

	if err != nil || listing.Notice != nil || len(listing.Models) != 2 || cli.reads.Load() != 1 {
		t.Fatalf("listing %+v, err %v, reads %d", listing, err, cli.reads.Load())
	}
	if first, second := listing.Models[0], listing.Models[1]; first.ID != "model-a" || first.Enabled || second.ID != "model-c" || !second.Enabled || second.Source != domain.SourceCLI {
		t.Fatalf("models = %+v", listing.Models)
	}
}

// Feature: 模型清單
//
//	Scenario: 刷新失敗時清單與啟用狀態不變，提示說明原因；CLI 沒列出任何模型也算失敗（profile-model-catalog: CLI-backed profiles refresh their model lists from the CLI）
//	  Given codex 有一個停用的 cli 模型；CLI 先回失敗、再回空清單
//	  When 列 codex 並要求刷新兩次
//	  Then 兩次的清單都還是那一個停用的模型；提示分別是「CLI 刷新失敗：」加上失敗原因與「CLI 刷新失敗：CLI 沒有列出任何模型」
//
// spectra-scenario: profile-model-catalog / Refresh failure keeps the cache
func Test_ListModels_RefreshFailureKeepsTheCache(t *testing.T) {
	catalog := newStore()
	catalog.models["codex"] = []domain.Model{{ID: "gpt-a", Label: "GPT A", Source: "cli", Enabled: false}}
	failed, err := modelcatalog.NewListModels(catalog, failing(&domain.RefreshFailure{Reason: "codex 在 30 秒內沒有回應"})).Handle(t.Context(), "codex", true)
	empty, emptyErr := modelcatalog.NewListModels(catalog, answering()).Handle(t.Context(), "codex", true)

	if err != nil || emptyErr != nil {
		t.Fatalf("errors %v %v", err, emptyErr)
	}
	if failed.Notice == nil || *failed.Notice != "CLI 刷新失敗：codex 在 30 秒內沒有回應" || empty.Notice == nil || *empty.Notice != "CLI 刷新失敗：CLI 沒有列出任何模型" {
		t.Fatalf("notices %v, %v", failed.Notice, empty.Notice)
	}
	for _, listing := range []modelcatalog.Listing{failed, empty} {
		if len(listing.Models) != 1 || listing.Models[0].ID != "gpt-a" || listing.Models[0].Enabled {
			t.Fatalf("models = %+v", listing.Models)
		}
	}
}

// Feature: 模型清單
//
//	Scenario: 讀 CLI 時發生非預期的錯誤就回傳錯誤，不當成提示
//	  Given 讀 CLI 回一般的 error
//	  When 列 cursor 並要求刷新
//	  Then 回傳該錯誤
func Test_ListModels_UnexpectedErrorIsReturned(t *testing.T) {
	_, err := modelcatalog.NewListModels(newStore(), failing(errors.New("disk full"))).Handle(t.Context(), "cursor", true)

	if err == nil {
		t.Fatal("the error was swallowed")
	}
}

// Feature: 模型清單
//
//	Scenario: 快取是空的就讀一次 CLI 並回傳解析出的模型（profile-model-catalog: CLI-backed profiles refresh their model lists from the CLI）
//	  Given agy 沒有任何模型，CLI 列出 gpt-a 與 gpt-b
//	  When 列 agy（不要求刷新）兩次
//	  Then 第一次回 gpt-a、gpt-b（cli、啟用）且 CLI 讀一次；第二次已有快取，CLI 不再讀
//
// spectra-scenario: profile-model-catalog / Empty cache triggers one refresh
func Test_ListModels_EmptyCacheTriggersOneRefresh(t *testing.T) {
	catalog := newStore()
	delete(catalog.models, "agy")
	cli := answering(domain.CLIModel{ID: "gpt-a", Label: "A"}, domain.CLIModel{ID: "gpt-b", Label: "B"})
	list := modelcatalog.NewListModels(catalog, cli)

	first, _ := list.Handle(t.Context(), "agy", false)
	second, _ := list.Handle(t.Context(), "agy", false)

	if len(first.Models) != 2 || first.Models[0].ID != "gpt-a" || first.Models[1].ID != "gpt-b" || first.Models[0].Source != domain.SourceCLI || !first.Models[0].Enabled || first.Notice != nil {
		t.Fatalf("first %+v", first)
	}
	if len(second.Models) != 2 || cli.reads.Load() != 1 {
		t.Fatalf("second %+v, reads %d", second, cli.reads.Load())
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
