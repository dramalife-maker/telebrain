package command_test

import (
	"context"
	"errors"
	"testing"

	"telebrain/application/settings/command"
	"telebrain/application/settings/dto"
	settingsdomain "telebrain/domain/settings"
)

func buildValidConfig() settingsdomain.Config {
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.Token = "123456:ABCDEFGH"
	config.Chat.Allowed = map[int64]settingsdomain.ChatAccess{1001: {UserIDs: []int64{1001}}}
	config.Chat.GroupID = 1001
	config.Chat.AdminID = 1001
	config.MCP.Port = 9100
	config.MCP.Token = "mcp-token"
	return config
}

func firstFieldOf(t *testing.T, err error) string {
	t.Helper()
	var validationError *dto.ValidationError
	if !errors.As(err, &validationError) || len(validationError.Fields) == 0 {
		t.Fatalf("err = %v, want a ValidationError", err)
	}
	return validationError.Fields[0].Field
}

// Feature: 儲存設定
//
//	Scenario: 首次儲存合法設定（go-runtime-skeleton: Setup mode and settings API）
//	  Given 資料庫沒有設定、port 可用
//	  When 儲存合法設定
//	  Then 設定被寫入，並標記有待套用的變更
func Test_SaveConfig_Handle_SavesAndMarksPending_FirstSave(t *testing.T) {
	repository := &memoryRepository{}
	runtime := &fakeRuntime{isPortFree: true}
	handler := command.NewSaveConfig(repository, runtime)

	err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig()})

	if err != nil || repository.saved == nil || runtime.pendingCount != 1 {
		t.Fatalf("err=%v saved=%v pending=%d", err, repository.saved, runtime.pendingCount)
	}
	if repository.saved.Chat.Token != "123456:ABCDEFGH" || repository.saved.MCP.Token != "mcp-token" {
		t.Fatalf("saved = %+v", repository.saved)
	}
}

// Feature: 儲存設定
//
//	Scenario: 驗證失敗回報欄位且不寫入
//	  Given 缺少 chat token 的設定
//	  When 儲存
//	  Then 回傳 ValidationError 含 chat.token，且沒有寫入
func Test_SaveConfig_Handle_ReturnsValidationError_MissingToken(t *testing.T) {
	repository := &memoryRepository{}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})
	config := buildValidConfig()
	config.Chat.Token = ""

	err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: config})

	if field := firstFieldOf(t, err); field != "chat.token" {
		t.Fatalf("first field = %q", field)
	}
	if repository.saved != nil {
		t.Fatal("invalid settings were saved")
	}
}

// Feature: 儲存設定
//
//	Scenario: 遮罩值保留原設定的秘密
//	  Given 已儲存的設定
//	  When 儲存的設定把 token 填成遮罩值，帶不同的 mcp.token，且沒有帶 heartbeat 欄位
//	  Then chat.token 與 mcp.token 沿用原值，heartbeat 沿用原值
func Test_SaveConfig_Handle_KeepsStoredSecrets_MaskedValues(t *testing.T) {
	stored := buildValidConfig()
	stored.Heartbeat = settingsdomain.HeartbeatConfig{Enabled: true, IntervalMinutes: 15}
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})
	next := buildValidConfig()
	next.Chat.Token = settingsdomain.SecretMask
	next.MCP.Token = "attempted-change"
	next.Heartbeat = settingsdomain.HeartbeatConfig{IntervalMinutes: 30}

	err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: next, HasHeartbeat: false, HasAdviceEnabled: false})

	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	saved := repository.saved
	if saved.Chat.Token != "123456:ABCDEFGH" || saved.MCP.Token != "mcp-token" || !saved.Heartbeat.Enabled || saved.Heartbeat.IntervalMinutes != 15 {
		t.Fatalf("saved = %+v", saved)
	}
}

// Feature: 儲存設定
//
//	Scenario: 首次儲存時 mcp.token 為遮罩值就產生新的
//	  Given 資料庫沒有設定
//	  When 儲存的 mcp.token 是遮罩值
//	  Then 存入非空且非遮罩的隨機 token
func Test_SaveConfig_Handle_GeneratesMCPToken_MaskedOnFirstSave(t *testing.T) {
	repository := &memoryRepository{}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})
	config := buildValidConfig()
	config.MCP.Token = settingsdomain.SecretMask

	err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: config})

	if err != nil || repository.saved.MCP.Token == "" || repository.saved.MCP.Token == settingsdomain.SecretMask {
		t.Fatalf("err=%v saved=%+v", err, repository.saved)
	}
}

// Feature: 儲存設定
//
//	Scenario: 無原設定時遮罩的 chat token 無從保留
//	  Given 資料庫沒有設定
//	  When 儲存的 chat.token 是遮罩值
//	  Then 回傳 chat.token 的 ValidationError
func Test_SaveConfig_Handle_RejectsMaskedChatToken_NoStoredConfig(t *testing.T) {
	handler := command.NewSaveConfig(&memoryRepository{}, &fakeRuntime{isPortFree: true})
	config := buildValidConfig()
	config.Chat.Token = settingsdomain.SecretMask

	err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: config})

	if field := firstFieldOf(t, err); field != "chat.token" {
		t.Fatalf("first field = %q", field)
	}
}

// Feature: 儲存設定
//
//	Scenario: port 被佔用
//	  Given 目標 port 無法綁定且不是本行程已綁的 port
//	  When 儲存
//	  Then 回傳 mcp.port 的 ValidationError
func Test_SaveConfig_Handle_RejectsBusyPort(t *testing.T) {
	handler := command.NewSaveConfig(&memoryRepository{}, &fakeRuntime{isPortFree: false})

	err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig()})

	if field := firstFieldOf(t, err); field != "mcp.port" {
		t.Fatalf("first field = %q", field)
	}
}

// Feature: 儲存設定
//
//	Scenario: 待辦目的地從 mcp_agent 切回 mytodo 時清掉 MCP 名稱、網址與 token；維持 mcp_agent 時保留，遮罩的 token 照常保留原值（go-inbox-todo-destination: Sinks are idempotent and do not leak the token）
//	  Given 已存的設定為 mcp_agent（名稱 notion、網址、token secret-abc、指示）
//	  When 儲存仍為 mcp_agent、token 為遮罩；再儲存目的地 mytodo（token 欄位為遮罩）
//	  Then 前者三個 MCP 欄位保留原值；後者 todo_mcp_name、todo_mcp_url、todo_mcp_token 皆為空，指示保留
func Test_SaveConfig_Handle_ClearsTheMCPDestination_WhenSwitchingToMytodo(t *testing.T) {
	stored := buildValidConfig()
	stored.Inbox.TodoDestination = settingsdomain.TodoDestinationMCPAgent
	stored.Inbox.TodoMCPName, stored.Inbox.TodoMCPURL, stored.Inbox.TodoMCPToken = "notion", "http://127.0.0.1:9/mcp", "secret-abc"
	stored.Inbox.TodoInstruction = "寫進收件匣資料庫"
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})
	keep := stored
	keep.Chat.Token = settingsdomain.SecretMask
	keep.Inbox.TodoMCPToken = settingsdomain.SecretMask

	keepErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: keep})
	kept := *repository.saved
	toMytodo := keep
	toMytodo.Inbox.TodoDestination = settingsdomain.TodoDestinationMyTodo
	switchErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: toMytodo})
	switched := *repository.saved

	if keepErr != nil || kept.Inbox.TodoMCPName != "notion" || kept.Inbox.TodoMCPURL != "http://127.0.0.1:9/mcp" || kept.Inbox.TodoMCPToken != "secret-abc" {
		t.Fatalf("kept: %v %+v", keepErr, kept.Inbox)
	}
	if switchErr != nil || switched.Inbox.TodoDestination != settingsdomain.TodoDestinationMyTodo || switched.Inbox.TodoMCPName != "" || switched.Inbox.TodoMCPURL != "" ||
		switched.Inbox.TodoMCPToken != "" || switched.Inbox.TodoInstruction != "寫進收件匣資料庫" {
		t.Fatalf("switched: %v %+v", switchErr, switched.Inbox)
	}
}
