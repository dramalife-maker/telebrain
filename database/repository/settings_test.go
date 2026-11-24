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
	config.Inbox.GroupWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: -9}}
	config.Inbox.UserClientConfigured = true
	config.Inbox.UserClientAPIID = &apiID
	config.Inbox.UserClientAPIHash = "hash"
	config.Inbox.TodoDestination = settingsdomain.TodoDestinationMCPAgent
	config.Inbox.TodoMCPName = "todo"
	config.Inbox.TodoMCPURL = "http://127.0.0.1:1/mcp"
	config.Inbox.TodoMCPToken = "todo-token"
	config.Inbox.AdviceEnabled = true
	config.Heartbeat = settingsdomain.HeartbeatConfig{Enabled: true, IntervalMinutes: 15, ActiveHours: &activeHours}
	config.Agents = map[string]settingsdomain.AgentConfig{
		"claude-code": {Command: "claude-agent-acp", Args: []string{"--x"}, Enabled: true, Profile: settingsdomain.ProfileClaudeCode},
		"codex":       {Command: "codex", Args: []string{}, Enabled: false, Profile: settingsdomain.ProfileCodex, GoodAt: "review"},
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
//	  Then 載入的設定與儲存的相同（空白 briefing 去空白、digest 時間正規化）
func Test_SettingsRepository_SaveThenLoad_RoundtripsConfig(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	want := buildStoredConfig()

	if err := repository.Save(ctx, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	result, err := repository.Load(ctx)

	if err != nil || result.State != settingsdomain.LoadStateLoaded {
		t.Fatalf("Load = %+v, %v", result, err)
	}
	trimmed := "custom briefing"
	want.Brain.Briefing = &trimmed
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

// Feature: 設定儲存
//
//	Scenario: 省略的 agent command 與 args 以 profile 預設值寫入
//	  Given agent 沒有 command 與 args
//	  When 儲存再載入
//	  Then command 與 args 是該 profile 的預設值
func Test_SettingsRepository_Save_MaterializesProfileDefaults(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	config.Agents = map[string]settingsdomain.AgentConfig{
		"claude-code": {Enabled: true, Profile: settingsdomain.ProfileClaudeCode},
		"kiro":        {Enabled: true, Profile: settingsdomain.ProfileKiro},
	}

	if err := repository.Save(ctx, config); err != nil {
		t.Fatalf("Save: %v", err)
	}
	result, err := repository.Load(ctx)

	if err != nil {
		t.Fatal(err)
	}
	wantAgents := map[string]settingsdomain.AgentConfig{
		"claude-code": {Command: "claude-agent-acp", Args: []string{"--allowedTools", "mcp__*"}, Enabled: true, Profile: settingsdomain.ProfileClaudeCode},
		"kiro":        {Command: "kiro-cli", Args: []string{"acp"}, Enabled: true, Profile: settingsdomain.ProfileKiro},
	}
	if !reflect.DeepEqual(result.Config.Agents, wantAgents) {
		t.Fatalf("agents = %+v, want %+v", result.Config.Agents, wantAgents)
	}
}
