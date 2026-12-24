package command_test

import (
	"context"
	"strings"
	"testing"

	"telebrain/application/settings/command"
	"telebrain/application/settings/dto"
	settingsdomain "telebrain/domain/settings"
)

func providerNames(config *settingsdomain.Config) []string {
	names := make([]string, 0, len(config.Providers))
	for _, provider := range config.Providers {
		names = append(names, provider.Name)
	}
	return names
}

// storedWithWorkProvider is a stored configuration with a second claude-code provider (id 6) that agent `worker` uses
// when used is set.
func storedWithWorkProvider(used bool) (*memoryRepository, settingsdomain.Config) {
	stored := buildValidConfig()
	stored.Providers = append(stored.Providers, settingsdomain.ProviderConfig{ID: 6, Kind: settingsdomain.ProfileClaudeCode, Name: "Claude（工作）"})
	if used {
		stored.Agents["worker"] = settingsdomain.AgentConfig{ProviderID: 6, Enabled: true}
	}
	return &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}, stored
}

// Feature: 新增與刪除 Claude Provider
//
//	Scenario: 新增一筆 claude-code Provider（claude-account-dir: Owner adds and removes Claude Providers）
//	  Given 已儲存的四個預設 Provider
//	  When 儲存多一筆 id 6 的 claude-code Provider，帶自己的帳號資料夾
//	  Then 存下五筆，新的一筆保留名稱與資料夾；名稱與既有的只差大小寫或超過 40 字都被拒
//
// spectra-scenario: setup-wizard / Owner adds and removes Claude Providers
func Test_SaveConfig_Handle_AddsAClaudeProvider(t *testing.T) {
	stored := buildValidConfig()
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})
	next := buildValidConfig()
	folder := t.TempDir()
	next.Providers = append(next.Providers, settingsdomain.ProviderConfig{ID: 6, Kind: settingsdomain.ProfileClaudeCode, Name: " Claude（工作） ", ConfigDir: folder})

	if err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: next}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	added := repository.saved.Providers[len(repository.saved.Providers)-1]
	if len(repository.saved.Providers) != 5 || added.ID != 6 || added.ConfigDir != folder {
		t.Fatalf("providers = %+v", repository.saved.Providers)
	}

	for name, providerName := range map[string]string{"same name in another case": "claude code", "name over 40 characters": strings.Repeat("長", 41)} {
		t.Run(name, func(t *testing.T) {
			bad := buildValidConfig()
			bad.Providers = append(bad.Providers, settingsdomain.ProviderConfig{ID: 7, Kind: settingsdomain.ProfileClaudeCode, Name: providerName})
			repository.saved = nil

			err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: bad})

			if field := firstFieldOf(t, err); field != "providers" || repository.saved != nil {
				t.Fatalf("field %q, saved %v", field, repository.saved)
			}
		})
	}
}

// Feature: 新增與刪除 Claude Provider
//
//	Scenario: 刪掉沒被 Agent 用的 Provider（claude-account-dir: Owner adds and removes Claude Providers）
//	  Given 已儲存第二個 claude-code Provider，沒有 Agent 用它
//	  When 儲存時少了它
//	  Then 存下的設定只剩四個預設 Provider
//
// spectra-scenario: setup-wizard / Owner adds and removes Claude Providers
func Test_SaveConfig_Handle_RemovesAnUnusedProvider(t *testing.T) {
	repository, _ := storedWithWorkProvider(false)
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})

	if err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig()}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if names := providerNames(repository.saved); len(names) != 4 || slicesContain(names, "Claude（工作）") {
		t.Fatalf("providers = %v", names)
	}
}

// Feature: 新增與刪除 Claude Provider
//
//	Scenario: 被 Agent 用到的 Provider 刪不掉（claude-account-dir: Owner adds and removes Claude Providers）
//	  Given 第二個 claude-code Provider 被 Agent worker 用
//	  When 儲存時少了它，Agent 仍指向它
//	  Then 存檔被拒，訊息點名 Agent worker，沒有任何寫入
//
// spectra-scenario: setup-wizard / Owner adds and removes Claude Providers
func Test_SaveConfig_Handle_RefusesToRemoveAProviderAnAgentUses(t *testing.T) {
	repository, stored := storedWithWorkProvider(true)
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})
	next := buildValidConfig()
	next.Agents["worker"] = stored.Agents["worker"]
	repository.saved = nil

	err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: next})

	if field := firstFieldOf(t, err); field != "agents" || !strings.Contains(err.Error()+errorText(err), "worker") || repository.saved != nil {
		t.Fatalf("err %v, saved %v", err, repository.saved)
	}
}

func slicesContain(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func errorText(err error) string {
	validation, ok := err.(*dto.ValidationError)
	if !ok {
		return ""
	}
	var text strings.Builder
	for _, field := range validation.Fields {
		_, _ = text.WriteString(field.Message)
	}
	return text.String()
}

// Feature: 新增與刪除 Claude Provider
//
//	Scenario: 被工作室用到的 Provider 刪不掉（claude-account-dir: Owner adds and removes Claude Providers）
//	  Given 第二個 claude-code Provider（id 6）被工作室 W-2 與 W-5 使用，沒有 Agent 用它
//	  When 儲存時少了它；另一次儲存少了沒有工作室用的 Provider
//	  Then 前者被拒、訊息點名 W-2、W-5 且沒有寫入；後者照常存下
//
// spectra-scenario: setup-wizard / Owner adds and removes Claude Providers
func Test_SaveConfig_Handle_RefusesToRemoveAProviderAStudioUses(t *testing.T) {
	repository, _ := storedWithWorkProvider(false)
	studiosOf := func(context.Context) (map[int64][]int64, error) { return map[int64][]int64{6: {5, 2}, 1: {9}}, nil }
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true}).RefuseRemovingProvidersOfStudios(studiosOf)
	repository.saved = nil

	err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig()})

	message := errorText(err)
	if field := firstFieldOf(t, err); field != "providers" || !strings.Contains(message, "W-2、W-5") || !strings.Contains(message, "Claude（工作）") || repository.saved != nil {
		t.Fatalf("err %v, saved %v", message, repository.saved)
	}

	// 工作室用的是還留著的 Provider（1）時照常儲存，沒有工作室用的第二個 Provider 可以刪
	kept := func(context.Context) (map[int64][]int64, error) { return map[int64][]int64{1: {9}}, nil }
	handler = command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true}).RefuseRemovingProvidersOfStudios(kept)
	if err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig()}); err != nil || repository.saved == nil {
		t.Fatalf("err %v, saved %v", err, repository.saved)
	}
}
