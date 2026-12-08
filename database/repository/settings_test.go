package repository

import (
	"context"
	"io"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	settingsdomain "telebrain/domain/settings"

	"pkg/rdbms"
)

func newTemporaryRepository(t *testing.T) (context.Context, *SettingsRepository) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return ctx, NewSettingsRepository(db)
}

func buildStoredConfig() settingsdomain.Config {
	config := settingsdomain.NewFirstRunConfig()
	label := "家人"
	threadID := int64(77)
	model := "opus"
	briefing := "  custom briefing  "
	activeHours := "08:00-22:00"
	apiID := int32(12345)
	config.Chat.Token = "123456:TOKEN"
	config.Chat.Allowed = map[int64]settingsdomain.ChatAccess{
		1001: {UserIDs: []int64{1001, 1002}, RequireMention: true, ThreadIDs: []*int64{nil, &threadID}, Label: &label},
		-200: {UserIDs: []int64{1001}},
	}
	config.Chat.GroupID = 1001
	config.Chat.AdminID = 1001
	config.Chat.HomeThreadID = &threadID
	config.MCP.Port = 9100
	config.MCP.Token = "mcp-secret"
	config.Brain.Model = &model
	config.Brain.Briefing = &briefing
	config.Inbox.DigestTimes = []string{"09:00"}
	config.Inbox.DMWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: 5, Label: &label}}
	config.Inbox.GroupWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: -9, AllowAutoAsk: true}}
	config.Inbox.UserClientConfigured = true
	config.Inbox.UserClientAPIID = &apiID
	config.Inbox.UserClientAPIHash = "hash"
	config.Inbox.AdviceEnabled = true
	config.Features.TodoSync, config.Features.AdviceAutoAsk = true, true
	config.Heartbeat = settingsdomain.HeartbeatConfig{Enabled: true, IntervalMinutes: 15, ActiveHours: &activeHours}
	config.Providers[0].Args = []string{"--x"}
	config.Providers[0].Env = settingsdomain.EnvVars{"CLAUDE_CONFIG_DIR": `D:\claude-work`, "EMPTY": ""}
	config.Providers = append(config.Providers,
		settingsdomain.ProviderConfig{ID: 6, Kind: settingsdomain.ProfileCodex, Name: "Codex (2)", Command: "codex-work", Args: []string{}, Env: settingsdomain.EnvVars{}})
	config.Agents = map[string]settingsdomain.AgentConfig{
		"claude-code": {ProviderID: 1, Enabled: true},
		"codex":       {ProviderID: 6, Enabled: false, GoodAt: "review"},
	}
	return config
}

// Feature: 設定儲存
//
//	Scenario: 空資料庫沒有設定（go-runtime-skeleton: Setup mode and settings API）
//	  Given 剛建立 schema 的資料庫
//	  When 載入設定
//	  Then 結果為 Empty
func Test_SettingsRepository_Load_ReturnsEmpty_NoRow(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)

	result, err := repository.Load(ctx)

	if err != nil || result.State != settingsdomain.LoadStateEmpty {
		t.Fatalf("Load = %+v, %v", result, err)
	}
}

// Feature: 設定儲存
//
//	Scenario: 儲存後載入得到相同設定
//	  Given 含多聊天、多 agent、白名單與心跳的設定
//	  When 儲存再載入
//	  Then 載入的設定與儲存的相同（空白 briefing 去空白、digest 時間正規化；已設定旗標不由存檔寫入，讀回 false；agent 依名稱順序取得編號，家空白、沒有可存取專案）
func Test_SettingsRepository_SaveThenLoad_RoundtripsConfig(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	want := buildStoredConfig()
	want.Chat.Allowed[-300] = settingsdomain.ChatAccess{UserIDs: []int64{5}, RequireMention: true, Kind: settingsdomain.ChatCoworker, MemoryTags: []string{"B 專案", "規格"}}

	if err := repository.Save(ctx, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	result, err := repository.Load(ctx)
	// a chat saved without a kind is trusted
	for chatID, access := range want.Chat.Allowed {
		want.Chat.Allowed[chatID] = access.Normalized()
	}

	if err != nil || result.State != settingsdomain.LoadStateLoaded {
		t.Fatalf("Load = %+v, %v", result, err)
	}
	trimmed := "custom briefing"
	want.Brain.Briefing = &trimmed
	want.Inbox.UserClientConfigured = false // a settings save never writes the state flag
	for id, name := range []string{"claude-code", "codex"} {
		agent := want.Agents[name]
		agent.ID, agent.HomeDir, agent.Projects = int64Pointer(int64(id+1)), textPointer(""), &[]int64{}
		want.Agents[name] = agent
	}
	if !reflect.DeepEqual(result.Config, want) {
		t.Fatalf("roundtrip differs\n got: %+v\nwant: %+v", result.Config, want)
	}
}

// Feature: 設定儲存
//
//	Scenario: 再次儲存覆寫舊資料
//	  Given 已儲存兩個 agent 與兩個允許聊天
//	  When 儲存只含一個 agent 與一個聊天的設定
//	  Then 載入結果只含新的內容
func Test_SettingsRepository_Save_ReplacesCollections(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	if err := repository.Save(ctx, buildStoredConfig()); err != nil {
		t.Fatal(err)
	}
	next := buildStoredConfig()
	next.Chat.Allowed = map[int64]settingsdomain.ChatAccess{1001: {UserIDs: []int64{1001}}}
	next.Agents = map[string]settingsdomain.AgentConfig{"claude-code": next.Agents["claude-code"]}
	next.Inbox.DMWhitelist = []settingsdomain.InboxWhitelistEntry{}

	if err := repository.Save(ctx, next); err != nil {
		t.Fatalf("Save: %v", err)
	}
	result, err := repository.Load(ctx)

	if err != nil || len(result.Config.Chat.Allowed) != 1 || len(result.Config.Agents) != 1 || len(result.Config.Inbox.DMWhitelist) != 0 {
		t.Fatalf("Load = %+v, %v", result, err)
	}
}

// Feature: 設定儲存
//
//	Scenario: 儲存的設定結構不完整
//	  Given app_settings 有資料列，但 brain.agent 不在 agents 裡
//	  When 載入設定
//	  Then 結果為 Invalid 並說明原因
func Test_SettingsRepository_Load_ReturnsInvalid_IncompleteStructure(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	config.Brain.Agent = "ghost"
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}

	result, err := repository.Load(ctx)

	if err != nil || result.State != settingsdomain.LoadStateInvalid || result.Reason == "" {
		t.Fatalf("Load = %+v, %v", result, err)
	}
}
