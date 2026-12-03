package command_test

import (
	"context"
	"path/filepath"
	"testing"

	"telebrain/application/settings/command"
	"telebrain/application/settings/dto"
	settingsdomain "telebrain/domain/settings"
)

func storedAgents(config settingsdomain.Config) *memoryRepository {
	return &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
}

// Feature: 儲存設定
//
//	Scenario: 不存在的家回欄位錯誤、什麼都不寫（agent-home: Agents have a stable id and a home）
//	  Given 已儲存的設定
//	  When 把 claude-code 的家設成不存在的資料夾
//	  Then 回 agents.claude-code.home_dir 的欄位錯誤，沒有寫入
//
// spectra-scenario: agent-home / Missing folder refused
func Test_SaveConfig_Handle_RefusesMissingHome(t *testing.T) {
	repository := storedAgents(buildValidConfig())
	config := buildValidConfig()
	missing := filepath.Join(t.TempDir(), "gone")
	config.Agents = map[string]settingsdomain.AgentConfig{"claude-code": {ProviderID: 1, Enabled: true, HomeDir: &missing}}

	err := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true}).Handle(context.Background(), dto.SaveConfigInput{Config: config})

	if field := firstFieldOf(t, err); field != "agents.claude-code.home_dir" || repository.saved != nil {
		t.Fatalf("field %q, saved %+v", field, repository.saved)
	}
}

// Feature: 儲存設定
//
//	Scenario: 改名大腦 agent 而大腦設定仍寫舊名時，儲存的大腦 agent 是新名稱（go-session-storage: Saving settings preserves unchanged agents）
//	  Given 已儲存編號 7 的 claude-code，大腦用它
//	  When 以編號 7 改名 助手、brain.agent 仍是 claude-code 儲存
//	  Then 通過驗證，寫入的 brain.agent 是 助手
func Test_SaveConfig_Handle_BrainFollowsRenamedAgent(t *testing.T) {
	id := int64(7)
	original := buildValidConfig()
	original.Agents = map[string]settingsdomain.AgentConfig{"claude-code": {ID: &id, ProviderID: 1, Enabled: true}}
	repository := storedAgents(original)
	config := buildValidConfig()
	config.Agents = map[string]settingsdomain.AgentConfig{"助手": {ID: &id, ProviderID: 1, Enabled: true}}

	err := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true}).Handle(context.Background(), dto.SaveConfigInput{Config: config})

	if err != nil || repository.saved == nil || repository.saved.Brain.Agent != "助手" {
		t.Fatalf("err %v, saved %+v", err, repository.saved)
	}
}
