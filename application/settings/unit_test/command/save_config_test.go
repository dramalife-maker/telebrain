package command_test

import (
	"context"
	"errors"
	"slices"
	"strings"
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
//	Scenario: 請求沒帶 features.todo_sync 時保留原值，帶了就用帶的值（todo-sync-feature-toggle: Omitted field keeps the value）
//	  Given 已儲存的設定開著外部同步
//	  When 儲存一份沒帶 features.todo_sync 的設定，再儲存一份帶 false 的
//	  Then 第一次存下的仍是開啟；第二次存下的是關閉
//
// spectra-scenario: todo-sync-feature-toggle / Omitted field keeps the value
func Test_SaveConfig_Handle_KeepsTheTodoSyncSwitch_WhenOmitted(t *testing.T) {
	stored := buildValidConfig()
	stored.Features.TodoSync = true
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})

	omittedErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig()})
	omitted := repository.saved.Features.TodoSync
	givenErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig(), HasTodoSync: true})
	given := repository.saved.Features.TodoSync

	if omittedErr != nil || givenErr != nil || !omitted || given {
		t.Fatalf("omitted kept %v, given false saved %v (errors %v %v)", omitted, given, omittedErr, givenErr)
	}
}

// Feature: 儲存設定
//
//	Scenario: 請求沒帶 features.advice_auto_ask 時保留原值，帶了就用帶的值
//	  Given 已儲存的設定開著自動詢問
//	  When 儲存一份沒帶 features.advice_auto_ask 的設定，再儲存一份帶 false 的
//	  Then 第一次存下的仍是開啟；第二次存下的是關閉
//
// spectra-scenario: advice-auto-ask / Automatic asking is opt-in per feature and per chat
func Test_SaveConfig_Handle_KeepsTheAdviceAutoAskSwitch_WhenOmitted(t *testing.T) {
	stored := buildValidConfig()
	stored.Features.AdviceAutoAsk = true
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})

	omittedErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig()})
	omitted := repository.saved.Features.AdviceAutoAsk
	givenErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig(), HasAdviceAutoAsk: true})
	given := repository.saved.Features.AdviceAutoAsk

	if omittedErr != nil || givenErr != nil || !omitted || given {
		t.Fatalf("omitted kept %v, given false saved %v (errors %v %v)", omitted, given, omittedErr, givenErr)
	}
}

// Feature: 儲存設定
//
//	Scenario: 請求沒帶 features.habit_learning 時保留原值，帶了就用帶的值
//	  Given 已儲存的設定開著習慣學習
//	  When 儲存一份沒帶 features.habit_learning 的設定，再儲存一份帶 false 的
//	  Then 第一次存下的仍是開啟；第二次存下的是關閉
//
// spectra-scenario: habit-learning / Feature off adds no habits
func Test_SaveConfig_Handle_KeepsTheHabitLearningSwitch_WhenOmitted(t *testing.T) {
	stored := buildValidConfig()
	stored.Features.HabitLearning = true
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})

	omittedErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig()})
	omitted := repository.saved.Features.HabitLearning
	givenErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig(), HasHabitLearning: true})
	given := repository.saved.Features.HabitLearning

	if omittedErr != nil || givenErr != nil || !omitted || given {
		t.Fatalf("omitted kept %v, given false saved %v (errors %v %v)", omitted, given, omittedErr, givenErr)
	}
}

// Feature: 儲存設定
//
//	Scenario: 請求沒帶 miniapp 區塊時保留原值，帶了就用帶的值
//	  Given 已存了啟用 Mini App 的設定
//	  When 儲存一份沒帶 miniapp 的設定，再儲存一份帶關閉的 miniapp 的設定
//	  Then 前者仍是啟用，後者關閉；啟用卻沒有對外網址的設定被拒
//
// spectra-scenario: telegram-mini-app / Enabling without a public URL is rejected
func Test_SaveConfig_Handle_KeepsTheMiniAppBlock_WhenOmitted(t *testing.T) {
	stored := buildValidConfig()
	stored.MiniApp = settingsdomain.MiniAppConfig{Enabled: true, Port: 8767, PublicURL: "https://tb.example.com"}
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})
	enabledWithoutURL := buildValidConfig()
	enabledWithoutURL.MiniApp.Enabled = true

	omittedErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig()})
	omitted := repository.saved.MiniApp
	givenErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig(), HasMiniApp: true})
	given := repository.saved.MiniApp
	rejectedErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: enabledWithoutURL, HasMiniApp: true})

	var validation *dto.ValidationError
	if omittedErr != nil || givenErr != nil || omitted != stored.MiniApp || given.Enabled {
		t.Fatalf("omitted kept %+v, given %+v (errors %v %v)", omitted, given, omittedErr, givenErr)
	}
	if !errors.As(rejectedErr, &validation) || len(validation.Fields) != 1 || validation.Fields[0].Field != "miniapp.enabled" {
		t.Fatalf("rejected err = %v", rejectedErr)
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
//	Scenario: Provider 環境變數的遮罩值保留原值；沒有原值可保留時拒絕（settings-sqlite-store: Provider environment variables are secrets）
//	  Given 已儲存帶一個環境變數的 Provider
//	  When 以遮罩值存回該變數；另一次新增一個值是遮罩的變數
//	  Then 前者寫入原值；後者回 providers 欄位的錯誤且沒有寫入
//
// spectra-scenario: settings-sqlite-store / Masked value kept on save
func Test_SaveConfig_Handle_ProviderEnvironmentMask(t *testing.T) {
	stored := buildValidConfig()
	stored.Providers[0].Env = settingsdomain.EnvVars{"ANTHROPIC_API_KEY": "sk-stored"}
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})
	kept := buildValidConfig()
	kept.Providers[0].Env = settingsdomain.EnvVars{"ANTHROPIC_API_KEY": settingsdomain.SecretMask}
	added := buildValidConfig()
	added.Providers[0].Env = settingsdomain.EnvVars{"NEW_KEY": settingsdomain.SecretMask}

	keptErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: kept})
	savedValue := ""
	if repository.saved != nil {
		savedValue = repository.saved.Providers[0].Env["ANTHROPIC_API_KEY"]
	}
	repository.saved = nil
	addedErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: added})

	if keptErr != nil || savedValue != "sk-stored" {
		t.Fatalf("kept: %v %q", keptErr, savedValue)
	}
	if field := firstFieldOf(t, addedErr); field != "providers" || repository.saved != nil {
		t.Fatalf("field %q saved %v", field, repository.saved)
	}
}

// Feature: 儲存設定
//
//	Scenario: 請求沒帶顯示名稱時沿用原值，帶空白時回到預設（assistant-display-name: Assistant display name setting）
//	  Given 已儲存顯示名稱「小美」的設定
//	  When 一次儲存沒帶 display_name，另一次帶空字串
//	  Then 前者仍是「小美」；後者存成空白（沒有列，讀回「助理」）
func Test_SaveConfig_Handle_DisplayName_OmittedKeeps_Table(t *testing.T) {
	for name, testCase := range map[string]struct {
		present bool
		want    string
	}{"omitted": {want: "小美"}, "blank": {present: true}} {
		t.Run(name, func(t *testing.T) {
			stored := buildValidConfig()
			stored.Brain.DisplayName = "小美"
			repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
			handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})
			next := buildValidConfig()
			next.Brain.DisplayName = ""

			err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: next, HasDisplayName: testCase.present})

			if err != nil || repository.saved == nil || repository.saved.Brain.DisplayName != testCase.want {
				t.Fatalf("err %v, saved %+v", err, repository.saved)
			}
		})
	}
}

// Feature: 儲存設定
//
//	Scenario: 請求沒帶 inbox.show_tab 時保留原值，帶了就用帶的值（settings-web-ui: Inbox tab visibility）
//	  Given 已儲存的設定藏著收件匣頁籤
//	  When 儲存一份沒帶 inbox.show_tab 的設定，再儲存一份帶 true 的
//	  Then 第一次存下的仍是藏著；第二次存下的是顯示
func Test_SaveConfig_Handle_KeepsTheShowTabSwitch_WhenOmitted(t *testing.T) {
	stored := buildValidConfig()
	stored.Inbox.ShowTab = false
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})

	omittedErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig()})
	omitted := repository.saved.Inbox.ShowTab
	givenErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig(), HasShowTab: true})
	given := repository.saved.Inbox.ShowTab

	if omittedErr != nil || givenErr != nil || omitted || !given {
		t.Fatalf("omitted saved %v, given true saved %v (errors %v %v)", omitted, given, omittedErr, givenErr)
	}
}

// Feature: 儲存設定
//
//	Scenario: 請求沒帶 inbox.analysis_agent 時保留原值；只改它不標待套用
//	  Given 已儲存的分析用 agent 是 claude-code
//	  When 儲存一份沒帶它的設定，再儲存一份帶空白的設定
//	  Then 第一次存下的仍是 claude-code；第二次存下空白，且沒有多標待套用
//
// spectra-scenario: inbox-analysis-agent / The setting applies without a restart
func Test_SaveConfig_Handle_AnalysisAgent(t *testing.T) {
	stored := buildValidConfig()
	stored.Inbox.AnalysisAgent = "claude-code"
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	runtime := &fakeRuntime{isPortFree: true}
	handler := command.NewSaveConfig(repository, runtime)
	allPresent := dto.SaveConfigInput{HasShowTab: true, HasHeartbeat: true, HasAdviceEnabled: true, HasTodoSync: true, HasDisplayName: true}

	omitted := allPresent
	omitted.Config = buildValidConfig()
	omittedErr := handler.Handle(context.Background(), omitted)
	kept, pendingAfterOmitted := repository.saved.Inbox.AnalysisAgent, runtime.pendingCount
	given := allPresent
	given.Config, given.HasAnalysisAgent = buildValidConfig(), true
	givenErr := handler.Handle(context.Background(), given)

	if omittedErr != nil || givenErr != nil || kept != "claude-code" || repository.saved.Inbox.AnalysisAgent != "" || runtime.pendingCount != pendingAfterOmitted {
		t.Fatalf("kept %q, given blank saved %q, pending %d then %d (errors %v %v)", kept, repository.saved.Inbox.AnalysisAgent, pendingAfterOmitted, runtime.pendingCount, omittedErr, givenErr)
	}
}

// Feature: 儲存設定
//
//	Scenario: 只改收件匣頁籤開關不標待套用；同時改別的設定、或什麼都沒改，照舊標待套用（settings-web-ui: Inbox tab visibility）
//	  Given 已儲存的設定顯示收件匣頁籤
//	  When 依序：只關掉頁籤、只打開頁籤、關掉頁籤並改心跳間隔、原樣再存一次
//	  Then 待套用次數依序為 0、0、1、2
//
// spectra-scenario: settings-web-ui / Hide the tab
func Test_SaveConfig_Handle_ShowTabAloneIsNotPending(t *testing.T) {
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: buildValidConfig()}}
	runtime := &fakeRuntime{isPortFree: true}
	handler := command.NewSaveConfig(repository, runtime)
	var counts []int
	save := func(showTab bool, heartbeatMinutes uint64) {
		next := buildValidConfig()
		next.Inbox.ShowTab, next.Heartbeat.IntervalMinutes = showTab, heartbeatMinutes
		if err := handler.Handle(context.Background(), dto.SaveConfigInput{Config: next, HasShowTab: true, HasHeartbeat: true, HasAdviceEnabled: true, HasTodoSync: true, HasDisplayName: true}); err != nil {
			t.Fatal(err)
		}
		counts = append(counts, runtime.pendingCount)
	}

	save(false, 30)
	save(true, 30)
	save(false, 45)
	save(false, 45)

	if !slices.Equal(counts, []int{0, 0, 1, 2}) {
		t.Fatalf("pending counts = %v", counts)
	}
}

// Feature: 儲存設定
//
//	Scenario: 稱呼超過 10 個時拒存；請求沒帶 inbox.owner_aliases 時保留原值
//	  Given 已儲存稱呼 ["Power"]
//	  When 儲存 11 個稱呼，再儲存一份沒帶稱呼的設定
//	  Then 第一次回欄位錯誤且沒有寫入；第二次保留原稱呼
//
// spectra-scenario: inbox-proactive-advice / Too many aliases are refused
func Test_SaveConfig_Handle_OwnerAliases(t *testing.T) {
	stored := buildValidConfig()
	stored.Inbox.OwnerAliases = []string{"Power"}
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})
	tooMany := buildValidConfig()
	tooMany.Inbox.OwnerAliases = []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9", "b1", "b2"}

	refused := handler.Handle(context.Background(), dto.SaveConfigInput{Config: tooMany, HasOwnerAliases: true})
	written := repository.saved
	omitted := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig()})

	var validation *dto.ValidationError
	if !errors.As(refused, &validation) || written != nil || omitted != nil || repository.saved == nil || !slices.Equal(repository.saved.Inbox.OwnerAliases, []string{"Power"}) {
		t.Fatalf("refused %v, written %v, omitted %v", refused, written != nil, omitted)
	}
}

// Feature: 儲存設定
//
//	Scenario: 同事群組的規則：標籤不得含「習慣」、主場群組不得為同事群組、一律要 mention；請求沒帶類型時保留原類型
//	  Given 已儲存群組 -300 是同事群組
//	  When 分別存含「習慣」的標籤、把主場設成同事群組、沒帶類型的設定、帶 trusted 的設定
//	  Then 前兩次拒存並指出原因；沒帶類型時保留同事群組與標籤；帶 trusted 時改回並清掉標籤
//
// spectra-scenario: coworker-bot / Habit tag cannot be allowed
func Test_SaveConfig_Handle_CoworkerGroups(t *testing.T) {
	withGroup := func(access settingsdomain.ChatAccess) settingsdomain.Config {
		config := buildValidConfig()
		config.Chat.Allowed[-300] = access
		return config
	}
	coworker := settingsdomain.ChatAccess{UserIDs: []int64{5}, Kind: settingsdomain.ChatCoworker, MemoryTags: []string{"B 專案"}}
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: withGroup(coworker)}}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})
	save := func(config settingsdomain.Config) error {
		return handler.Handle(context.Background(), dto.SaveConfigInput{Config: config})
	}
	habit := coworker
	habit.MemoryTags = []string{"B 專案", "習慣"}
	home := buildValidConfig()
	home.Chat.GroupID = -300
	home.Chat.Allowed[-300] = coworker

	habitErr, homeErr := save(withGroup(habit)), save(home)
	refusedWrite := repository.saved
	keptErr := save(withGroup(settingsdomain.ChatAccess{UserIDs: []int64{5}}))
	kept := repository.saved.Chat.Allowed[-300]
	trustedErr := save(withGroup(settingsdomain.ChatAccess{UserIDs: []int64{5}, Kind: settingsdomain.ChatTrusted, MemoryTags: []string{"B 專案"}}))
	trusted := repository.saved.Chat.Allowed[-300]

	message := func(err error) string {
		var validation *dto.ValidationError
		if !errors.As(err, &validation) || len(validation.Fields) == 0 {
			return ""
		}
		return validation.Fields[0].Message
	}
	if !strings.Contains(message(habitErr), "習慣") || !strings.Contains(message(homeErr), "主場") || refusedWrite != nil {
		t.Fatalf("habit %v, home %v, written %v", habitErr, homeErr, refusedWrite != nil)
	}
	if keptErr != nil || !kept.IsCoworker() || !kept.RequireMention || !slices.Equal(kept.MemoryTags, []string{"B 專案"}) ||
		trustedErr != nil || trusted.Kind != settingsdomain.ChatTrusted || trusted.MemoryTags != nil {
		t.Fatalf("kept %+v %v, trusted %+v %v", kept, keptErr, trusted, trustedErr)
	}
}

// Feature: 外部 MCP 入口的設定儲存
//
//	Scenario: 舊頁面儲存時沒帶 mcp_gateway，沿用儲存值（external-mcp-gateway: Gateway listener is separate and off by default）
//	  Given 已開啟外部入口的設定
//	  When 儲存一份沒帶與一份帶關閉的 mcp_gateway
//	  Then 前者保留，後者關閉
func Test_SaveConfig_Handle_KeepsTheMCPGatewayBlock_WhenOmitted(t *testing.T) {
	stored := buildValidConfig()
	stored.MCPGateway = settingsdomain.MCPGatewayConfig{Enabled: true, Port: 9000, AllowedHosts: []string{"a.ts.net"}}
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true})

	omittedErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig()})
	omitted := repository.saved.MCPGateway
	givenErr := handler.Handle(context.Background(), dto.SaveConfigInput{Config: buildValidConfig(), HasMCPGateway: true})
	given := repository.saved.MCPGateway

	if omittedErr != nil || givenErr != nil || !omitted.Enabled || omitted.Port != 9000 || len(omitted.AllowedHosts) != 1 || given.Enabled || given.Port != 8768 {
		t.Fatalf("omitted %+v, given %+v (errors %v %v)", omitted, given, omittedErr, givenErr)
	}
}

// Feature: 儲存設定
//
//	Scenario: 帳號資料夾改變時通知（claude-account-dir: Changing an account folder starts its conversations again）
//	  Given 已儲存的 claude-code Provider，資料夾空白
//	  When 儲存把 Provider 的帳號資料夾改成一個絕對路徑；再儲存同樣的設定一次
//	  Then 第一次通知該 Provider 的 id，第二次沒有通知
func Test_SaveConfig_Handle_ReportsChangedAccountFolders(t *testing.T) {
	stored := buildValidConfig()
	repository := &memoryRepository{result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: stored}}
	var reported []map[int64]bool
	handler := command.NewSaveConfig(repository, &fakeRuntime{isPortFree: true}).OnAccountFolderChanged(func(_ context.Context, ids map[int64]bool) { reported = append(reported, ids) })
	folder := t.TempDir()
	next := buildValidConfig()
	claude := next.Providers[0]
	for index, provider := range next.Providers {
		if provider.Kind == settingsdomain.ProfileClaudeCode {
			claude = provider
			next.Providers[index].ConfigDir = folder
			break
		}
	}

	first := handler.Handle(context.Background(), dto.SaveConfigInput{Config: next})
	repository.result = settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: *repository.saved}
	second := handler.Handle(context.Background(), dto.SaveConfigInput{Config: next})

	if first != nil || second != nil || len(reported) != 1 || !reported[0][claude.ID] || len(reported[0]) != 1 {
		t.Fatalf("errors %v %v, reported %v", first, second, reported)
	}
}
