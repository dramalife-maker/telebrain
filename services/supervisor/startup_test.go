package supervisor_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	settingsdomain "telebrain/domain/settings"
)

// waitStartupComplete waits until the status at base reports that startup has completed.
func waitStartupComplete(t *testing.T, instance *harness, base string) statusBody {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		if status := requestJSON[statusBody](t, instance, http.MethodGet, base+"/api/status", nil); status.StartupComplete {
			return status
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("startup never completed at %s; output:\n%s", base, instance.output.String())
	return statusBody{}
}

// Feature: 套用前先驗證 Telegram
//
//	Scenario: 設定模式套用前驗證 bot token 與主場聊天，失敗就留在設定模式並回報原因（setup-wizard: Setup wizard steps and resume）
//	  Given 設定模式，Bot API 分別拒絕 token、找不到聊天、回報 bot 不在群組、是 forum 而 bot 不是管理員
//	  When 存好設定後套用，修正 Bot API 後再套用一次
//	  Then 第一次回 ok false 與原因（不含 token）、仍是設定模式、Run 沒有結束、沒有送出訊息；第二次進入執行模式並啟動完成
func Test_Supervisor_SetupApply_VerifiesTelegramFirst(t *testing.T) {
	const forum = `{"ok":true,"result":{"id":1001,"type":"supergroup","is_forum":true}}`
	const group = `{"ok":true,"result":{"id":1001,"type":"supergroup"}}`
	const member = `{"ok":true,"result":{"status":"member"}}`
	tests := []struct {
		name   string
		getMe  bool
		chat   string
		member string
		want   []string
	}{
		{name: "the token is rejected", chat: group, member: member, want: []string{"bot token", "Unauthorized"}},
		{name: "the chat id is wrong", getMe: true, chat: `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`, member: member, want: []string{"主場聊天", "chat not found"}},
		{name: "the bot is not in the group", getMe: true, chat: group, member: `{"ok":false,"error_code":403,"description":"Forbidden: bot is not a member of the supergroup chat"}`, want: []string{"主場聊天", "not a member"}},
		{name: "the bot lacks forum rights", getMe: true, chat: forum, member: member, want: []string{"主場聊天", "不是管理員"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			telegram := newFakeTelegram(t, testCase.getMe)
			telegram.getChat, telegram.getChatMember = testCase.chat, testCase.member
			instance := startSupervisor(t, telegram.server.URL)
			setupBase := instance.waitSetupBase(t)
			port := reservePort(t)
			config := buildSettingsConfig(port)
			requestJSON[okBody](t, instance, http.MethodPut, setupBase+"/settings/api/config", config)

			refused := requestJSON[okBody](t, instance, http.MethodPost, setupBase+"/settings/api/apply", nil)
			status := requestJSON[statusBody](t, instance, http.MethodGet, setupBase+"/api/status", nil)
			var ended bool
			select {
			case <-instance.runResult:
				ended = true
			case <-time.After(300 * time.Millisecond):
			}

			if refused.OK || ended || status.Mode != "setup" || status.StartupComplete || telegram.countMethod("sendMessage") != 0 {
				t.Fatalf("apply %+v, run ended %v, status %+v, messages %d", refused, ended, status, telegram.countMethod("sendMessage"))
			}
			for _, want := range testCase.want {
				if !strings.Contains(refused.Error, want) {
					t.Errorf("error %q lacks %q", refused.Error, want)
				}
			}
			if strings.Contains(refused.Error, config.Chat.Token) {
				t.Errorf("error carries the token: %q", refused.Error)
			}

			telegram.getMeOK, telegram.getChat, telegram.getChatMember = true, group, member
			applied := requestJSON[okBody](t, instance, http.MethodPost, setupBase+"/settings/api/apply", nil)
			if !applied.OK {
				t.Fatalf("apply after the repair: %+v", applied)
			}
			base := "http://127.0.0.1:" + strconv.Itoa(port)
			instance.waitMode(t, base, "running")
			waitStartupComplete(t, instance, base)
		})
	}
}

// Feature: 套用前先驗證 Telegram
//
//	Scenario: Telegram 沒有回應時驗證有時限，仍停在設定模式（setup-wizard: Setup wizard steps and resume）
//	  Given getMe 卡住的 Bot API 與 200 毫秒的驗證時限
//	  When 套用設定
//	  Then 回 ok false，仍是設定模式
func Test_Supervisor_SetupApply_GivesUpOnASilentTelegram(t *testing.T) {
	telegram := newFakeTelegram(t, true)
	telegram.holdGetMe = make(chan struct{})
	t.Cleanup(func() { close(telegram.holdGetMe) })
	previous := testVerifyTimeout
	testVerifyTimeout = 200 * time.Millisecond
	t.Cleanup(func() { testVerifyTimeout = previous })
	instance := startSupervisor(t, telegram.server.URL)
	setupBase := instance.waitSetupBase(t)
	requestJSON[okBody](t, instance, http.MethodPut, setupBase+"/settings/api/config", buildSettingsConfig(reservePort(t)))

	refused := requestJSON[okBody](t, instance, http.MethodPost, setupBase+"/settings/api/apply", nil)

	status := requestJSON[statusBody](t, instance, http.MethodGet, setupBase+"/api/status", nil)
	if refused.OK || !strings.Contains(refused.Error, "bot token") || status.Mode != "setup" {
		t.Fatalf("apply %+v, status %+v", refused, status)
	}
}

// Feature: 啟動完成
//
//	Scenario: 狀態在問候送出之後才回報啟動完成，mode 照舊在啟動一開始就是 running（setup-wizard: Setup wizard steps and resume）
//	  Given 問候被扣住的 Bot API
//	  When 套用設定、讀狀態、放行問候、再套用一次
//	  Then 放行前 mode running 而啟動未完成；放行後啟動完成；再次套用後重新等到完成
func Test_Supervisor_Status_ReportsStartupCompleteAfterTheGreeting(t *testing.T) {
	telegram := newFakeTelegram(t, true)
	telegram.holdSend = make(chan struct{})
	instance := startSupervisor(t, telegram.server.URL)
	setupBase := instance.waitSetupBase(t)
	inSetup := requestJSON[statusBody](t, instance, http.MethodGet, setupBase+"/api/status", nil)
	port := reservePort(t)
	requestJSON[okBody](t, instance, http.MethodPut, setupBase+"/settings/api/config", buildSettingsConfig(port))
	requestJSON[okBody](t, instance, http.MethodPost, setupBase+"/settings/api/apply", nil)
	base := "http://127.0.0.1:" + strconv.Itoa(port)
	instance.waitMode(t, base, "running")
	for deadline := time.Now().Add(waitTimeout); telegram.countMethod("sendMessage") == 0 && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}

	// the greeting is on its way and nothing else is left to start
	starting := requestJSON[statusBody](t, instance, http.MethodGet, base+"/api/status", nil)
	close(telegram.holdSend)
	ready := waitStartupComplete(t, instance, base)

	// an apply starts running mode again; no message is on its way while the greeting is held anew
	telegram.holdSend = make(chan struct{})
	requestJSON[okBody](t, instance, http.MethodPost, base+"/settings/api/apply", nil)
	for deadline := time.Now().Add(waitTimeout); telegram.countMethod("sendMessage") < 2 && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}
	restarting := requestJSON[statusBody](t, instance, http.MethodGet, base+"/api/status", nil)
	close(telegram.holdSend)
	waitStartupComplete(t, instance, base)

	if inSetup.StartupComplete || starting.StartupComplete || starting.Mode != "running" || ready.Mode != "running" || restarting.StartupComplete || restarting.Mode != "running" {
		t.Fatalf("setup %+v, starting %+v, ready %+v, restarting %+v", inSetup, starting, ready, restarting)
	}
}

// startBody is the body of POST /settings/api/setup/start.
type startBody struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error"`
	MCPPort int    `json:"mcp_port"`
	Errors  []struct {
		Field string `json:"field"`
	} `json:"errors"`
}

// storedSource is where GET /settings/api/config at base says the settings come from: "template" while nothing is stored.
func storedSource(t *testing.T, instance *harness, base string) string {
	t.Helper()
	return requestJSON[struct {
		Source string `json:"source"`
	}](t, instance, http.MethodGet, base+"/settings/api/config", nil).Source
}

// Feature: 驗證通過才存檔
//
//	Scenario: 首次啟動先向 Telegram 確認待存的設定，被拒就什麼都不存（setup-wizard: Setup wizard steps and resume）
//	  Given 設定模式、資料庫沒有設定，Bot API 分別拒絕 token、找不到聊天、回報 bot 不在群組、是 forum 而 bot 不是管理員
//	  When 儲存並啟動，修正 Bot API 後再按一次
//	  Then 第一次回 ok false 與原因（不含 token），資料庫仍沒有設定、仍是設定模式、沒有送出訊息；第二次回實際 port、存下設定並啟動完成
func Test_Supervisor_SetupStart_StoresOnlyWhatTelegramAccepts(t *testing.T) {
	const forum = `{"ok":true,"result":{"id":1001,"type":"supergroup","is_forum":true}}`
	const group = `{"ok":true,"result":{"id":1001,"type":"supergroup"}}`
	const member = `{"ok":true,"result":{"status":"member"}}`
	tests := []struct {
		name   string
		getMe  bool
		chat   string
		member string
		want   []string
	}{
		{name: "the token is rejected", chat: group, member: member, want: []string{"bot token", "Unauthorized"}},
		{name: "the chat id is wrong", getMe: true, chat: `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`, member: member, want: []string{"主場聊天", "chat not found"}},
		{name: "the bot is not in the group", getMe: true, chat: group, member: `{"ok":false,"error_code":403,"description":"Forbidden: bot is not a member of the supergroup chat"}`, want: []string{"主場聊天", "not a member"}},
		{name: "the bot lacks forum rights", getMe: true, chat: forum, member: member, want: []string{"主場聊天", "不是管理員"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			telegram := newFakeTelegram(t, testCase.getMe)
			telegram.getChat, telegram.getChatMember = testCase.chat, testCase.member
			instance := startSupervisor(t, telegram.server.URL)
			setupBase := instance.waitSetupBase(t)
			port := reservePort(t)
			config := buildSettingsConfig(port)

			refused := requestJSON[startBody](t, instance, http.MethodPost, setupBase+"/settings/api/setup/start", config)

			source := storedSource(t, instance, setupBase)
			status := requestJSON[statusBody](t, instance, http.MethodGet, setupBase+"/api/status", nil)
			if refused.OK || source != "template" || status.Mode != "setup" || status.SettingsPendingApply || telegram.countMethod("sendMessage") != 0 {
				t.Fatalf("start %+v, source %q, status %+v, messages %d", refused, source, status, telegram.countMethod("sendMessage"))
			}
			for _, want := range testCase.want {
				if !strings.Contains(refused.Error, want) {
					t.Errorf("error %q lacks %q", refused.Error, want)
				}
			}
			if strings.Contains(refused.Error, config.Chat.Token) {
				t.Errorf("error carries the token: %q", refused.Error)
			}

			telegram.getMeOK, telegram.getChat, telegram.getChatMember = true, group, member
			started := requestJSON[startBody](t, instance, http.MethodPost, setupBase+"/settings/api/setup/start", config)
			if !started.OK || started.MCPPort != port {
				t.Fatalf("start after the repair: %+v, want port %d", started, port)
			}
			base := "http://127.0.0.1:" + strconv.Itoa(port)
			instance.waitMode(t, base, "running")
			waitStartupComplete(t, instance, base)
			if after := storedSource(t, instance, base); after != "store" {
				t.Fatalf("source after the start = %q", after)
			}
		})
	}
}

// Feature: 驗證通過才存檔
//
//	Scenario: Telegram 沒有回應或欄位不合法時什麼都不存（setup-wizard: Setup wizard steps and resume）
//	  Given getMe 卡住的 Bot API 與 200 毫秒的驗證時限
//	  When 用合法設定與不合法的 port 各按一次儲存並啟動
//	  Then 前者回 ok false 與原因；後者回 mcp.port 的欄位錯誤且沒有再問 Telegram；資料庫都沒有設定
func Test_Supervisor_SetupStart_StoresNothingWithoutAVerdict(t *testing.T) {
	telegram := newFakeTelegram(t, true)
	telegram.holdGetMe = make(chan struct{})
	t.Cleanup(func() { close(telegram.holdGetMe) })
	previous := testVerifyTimeout
	testVerifyTimeout = 200 * time.Millisecond
	t.Cleanup(func() { testVerifyTimeout = previous })
	instance := startSupervisor(t, telegram.server.URL)
	setupBase := instance.waitSetupBase(t)

	silent := requestJSON[startBody](t, instance, http.MethodPost, setupBase+"/settings/api/setup/start", buildSettingsConfig(reservePort(t)))
	asked := telegram.countMethod("getMe")
	invalid := requestJSON[startBody](t, instance, http.MethodPost, setupBase+"/settings/api/setup/start", buildSettingsConfig(0))

	if silent.OK || !strings.Contains(silent.Error, "bot token") {
		t.Fatalf("silent %+v", silent)
	}
	if invalid.OK || len(invalid.Errors) != 1 || invalid.Errors[0].Field != "mcp.port" || telegram.countMethod("getMe") != asked {
		t.Fatalf("invalid %+v, getMe %d -> %d", invalid, asked, telegram.countMethod("getMe"))
	}
	if source := storedSource(t, instance, setupBase); source != "template" {
		t.Fatalf("source = %q", source)
	}
}

// Feature: 驗證通過才存檔
//
//	Scenario: 已在執行模式時不能用首次啟動改設定
//	  Given 啟動完成的執行模式
//	  When 用另一份設定按儲存並啟動
//	  Then 回 ok false，仍在原 port 執行，沒有待套用的設定
func Test_Supervisor_SetupStart_RefusedWhileRunning(t *testing.T) {
	telegram := newFakeTelegram(t, true)
	instance := startSupervisor(t, telegram.server.URL)
	setupBase := instance.waitSetupBase(t)
	port := reservePort(t)
	requestJSON[okBody](t, instance, http.MethodPut, setupBase+"/settings/api/config", buildSettingsConfig(port))
	requestJSON[okBody](t, instance, http.MethodPost, setupBase+"/settings/api/apply", nil)
	base := "http://127.0.0.1:" + strconv.Itoa(port)
	instance.waitMode(t, base, "running")
	waitStartupComplete(t, instance, base)
	other := buildSettingsConfig(port)
	other.Chat.AdminID = 4242
	other.Chat.Allowed = map[int64]settingsdomain.ChatAccess{other.Chat.GroupID: {UserIDs: []int64{4242}}}

	refused := requestJSON[startBody](t, instance, http.MethodPost, base+"/settings/api/setup/start", other)

	status := requestJSON[statusBody](t, instance, http.MethodGet, base+"/api/status", nil)
	stored := requestJSON[struct {
		Config struct {
			Chat struct {
				AdminID int64 `json:"admin_id"`
			} `json:"chat"`
		} `json:"config"`
	}](t, instance, http.MethodGet, base+"/settings/api/config", nil)
	if refused.OK || refused.Error == "" || status.Mode != "running" || status.SettingsPendingApply || stored.Config.Chat.AdminID == other.Chat.AdminID {
		t.Fatalf("start %+v, status %+v, stored admin %d", refused, status, stored.Config.Chat.AdminID)
	}
}
