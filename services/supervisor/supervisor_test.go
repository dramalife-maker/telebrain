package supervisor_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/application/settings/command"
	"telebrain/application/settings/query"
	"telebrain/cmd/rdbms/migrate"
	settingsctrl "telebrain/controllers/settings"
	setupctrl "telebrain/controllers/setup"
	statusctrl "telebrain/controllers/status"
	"telebrain/database/repository"
	"telebrain/domain/agenthome"
	"telebrain/domain/relay"
	settingsdomain "telebrain/domain/settings"
	"telebrain/routers"
	"telebrain/services/conversation"
	"telebrain/services/supervisor"

	"pkg/rdbms"
)

const waitTimeout = 30 * time.Second

// testVerifyTimeout bounds the Telegram check of a setup apply in the supervisors the tests start; zero is the default.
var testVerifyTimeout time.Duration

var setupURLPattern = regexp.MustCompile(`http://127\.0\.0\.1:(\d+)/\?view=settings`)

type lockedBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (locked *lockedBuffer) Write(content []byte) (int, error) {
	locked.mutex.Lock()
	defer locked.mutex.Unlock()
	return locked.buffer.Write(content)
}

func (locked *lockedBuffer) String() string {
	locked.mutex.Lock()
	defer locked.mutex.Unlock()
	return locked.buffer.String()
}

// sentMessage is the part of a sendMessage request the tests assert on.
type sentMessage struct {
	ChatID int64  `json:"chat_id"`
	Text   string `json:"text"`
	// ThreadID is 0 for the chat without a topic.
	ThreadID int64 `json:"message_thread_id"`
	Silent   bool  `json:"disable_notification"`
}

// okBody is the common part of the settings API responses.
type okBody struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

// statusBody is the body of GET /api/status.
type statusBody struct {
	OK                   bool    `json:"ok"`
	Mode                 string  `json:"mode"`
	Reason               *string `json:"reason"`
	SettingsPendingApply bool    `json:"settings_pending_apply"`
	StartupComplete      bool    `json:"startup_complete"`
	OccupiedPort         *int    `json:"occupied_port"`
}

// fakeTelegram records Bot API calls; getUpdates waits briefly and returns nothing.
type fakeTelegram struct {
	server *httptest.Server

	mutex   sync.Mutex
	methods []string
	sent    []sentMessage
	getMeOK bool
	// holdGetMe, when set, makes getMe wait until it is closed.
	holdGetMe chan struct{}
	// sendDelay is how long a sendMessage takes to be answered.
	sendDelay time.Duration
	// holdSend, when set, makes sendMessage wait until it is closed.
	holdSend chan struct{}
	// getChat and getChatMember, when set, are the results of those methods.
	getChat, getChatMember string
	// topicsMode is has_topics_enabled of the bot; createForumTopic makes topics from 310 on.
	topicsMode bool
}

func newFakeTelegram(t *testing.T, getMeOK bool) *fakeTelegram {
	t.Helper()
	fake := &fakeTelegram{getMeOK: getMeOK}
	fake.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		method := request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]
		content, _ := io.ReadAll(request.Body)
		fake.mutex.Lock()
		fake.methods = append(fake.methods, method)
		if method == "sendMessage" {
			var body sentMessage
			_ = json.Unmarshal(content, &body)
			fake.sent = append(fake.sent, body)
		}
		fake.mutex.Unlock()
		writer.Header().Set("Content-Type", "application/json")
		if method == "sendMessage" && fake.sendDelay > 0 {
			select {
			case <-time.After(fake.sendDelay):
			case <-request.Context().Done():
				return
			}
		}
		if method == "sendMessage" && fake.holdSend != nil {
			select {
			case <-fake.holdSend:
			case <-request.Context().Done():
				return
			}
		}
		switch method {
		case "getMe":
			if fake.holdGetMe != nil {
				select {
				case <-fake.holdGetMe:
				case <-request.Context().Done():
					return
				}
			}
			if !fake.getMeOK {
				_, _ = writer.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
				return
			}
			_, _ = fmt.Fprintf(writer, `{"ok":true,"result":{"id":900001,"is_bot":true,"first_name":"B","username":"contract_bot","has_topics_enabled":%t}}`, fake.topicsMode)
		case "createForumTopic":
			_, _ = fmt.Fprintf(writer, `{"ok":true,"result":{"message_thread_id":%d}}`, 309+fake.countMethod(method))
		case "getChat", "getChatMember":
			answer := fake.getChat
			if method == "getChatMember" {
				answer = fake.getChatMember
			}
			if answer == "" {
				answer = `{"ok":true,"result":{"message_id":1}}`
			}
			_, _ = writer.Write([]byte(answer))
		case "getUpdates":
			time.Sleep(200 * time.Millisecond)
			_, _ = writer.Write([]byte(`{"ok":true,"result":[]}`))
		default:
			_, _ = writer.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (fake *fakeTelegram) listSent() []sentMessage {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return append([]sentMessage(nil), fake.sent...)
}

func (fake *fakeTelegram) countMethod(method string) int {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	count := 0
	for _, name := range fake.methods {
		if name == method {
			count++
		}
	}
	return count
}

type harness struct {
	output     *lockedBuffer
	state      *supervisor.State
	cancel     context.CancelFunc
	runResult  chan error
	httpClient *http.Client
}

func startSupervisor(t *testing.T, telegramURL string) *harness {
	t.Helper()
	return startSupervisorWith(t, telegramURL, nil)
}

// startSupervisorWith starts the supervisor after prepare has been given the state, before the first mode is chosen.
func startSupervisorWith(t *testing.T, telegramURL string, prepare func(*supervisor.State)) *harness {
	t.Helper()
	return startSupervisorSync(t, telegramURL, prepare, nil)
}

// startSupervisorSync is startSupervisorWith with a todo sync starter, which the supervisor starts in running mode.
func startSupervisorSync(t *testing.T, telegramURL string, prepare func(*supervisor.State), sync supervisor.SyncStarter) *harness {
	t.Helper()
	return startSupervisorFull(t, telegramURL, prepare, sync, nil)
}

// startSupervisorFull is startSupervisorSync with a user-client starter, which the supervisor starts once the bot is connected.
func startSupervisorFull(t *testing.T, telegramURL string, prepare func(*supervisor.State), sync supervisor.SyncStarter, userClient supervisor.UserClientStarter, inbox ...supervisor.InboxStarter) *harness {
	t.Helper()
	return startSupervisorConversation(t, telegramURL, prepare, sync, userClient, nil, inbox...)
}

// startSupervisorConversation is startSupervisorFull with the conversation the supervisor starts; nil is the
// real conversation service without any feature.
func startSupervisorConversation(t *testing.T, telegramURL string, prepare func(*supervisor.State), sync supervisor.SyncStarter, userClient supervisor.UserClientStarter, conversationStarter supervisor.Conversation, inbox ...supervisor.InboxStarter) *harness {
	t.Helper()
	return startSupervisorStored(t, telegramURL, nil, prepare, sync, userClient, conversationStarter, inbox...)
}

// startSupervisorStored is startSupervisorConversation on a database that already holds stored; nil leaves it empty.
func startSupervisorStored(t *testing.T, telegramURL string, stored *settingsdomain.Config, prepare func(*supervisor.State), sync supervisor.SyncStarter, userClient supervisor.UserClientStarter, conversationStarter supervisor.Conversation, inbox ...supervisor.InboxStarter) *harness {
	t.Helper()
	return startSupervisorBuilt(t, telegramURL, stored, prepare, sync, userClient, conversationStarter, inbox, nil)
}

// startSupervisorBuilt is startSupervisorStored with customize, which may change the dependencies before the supervisor is created.
func startSupervisorBuilt(t *testing.T, telegramURL string, stored *settingsdomain.Config, prepare func(*supervisor.State), sync supervisor.SyncStarter, userClient supervisor.UserClientStarter, conversationStarter supervisor.Conversation, inbox []supervisor.InboxStarter, customize func(*supervisor.Dependencies)) *harness {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*waitTimeout)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "supervisor.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}

	settingsRepository := repository.NewSettingsRepository(db)
	if stored != nil {
		if err := settingsRepository.Save(ctx, *stored); err != nil {
			t.Fatal(err)
		}
	}
	state := supervisor.NewState()
	if prepare != nil {
		prepare(state)
	}
	gate := supervisor.NewApplyGate()
	console := routers.NewConsole(
		settingsctrl.NewController(query.NewGetConfig(settingsRepository), command.NewSaveConfig(settingsRepository, state), command.NewApplyConfig(gate), command.NewStartSetup(command.NewSaveConfig(settingsRepository, state), gate)),
		statusctrl.NewController(state),
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, routers.Extras{Setup: setupctrl.NewController(nil, nil, nil, command.NewUseFreePort(settingsRepository, state, state, gate), nil, nil, nil)}, state,
	)
	output := &lockedBuffer{}
	if conversationStarter == nil {
		conversationStarter = conversation.NewService(nil, nil, nil, relay.New(), nil, nil, conversation.MemoryCommands{}, conversation.ProjectCommands{}, nil, nil, nil, conversation.Downloads{}, conversation.NewMemoryNotifier(), conversation.Workdir(t.TempDir()), nil, nil, conversation.HeartbeatSetup{}, conversation.FollowupSetup{}, agenthome.Homes{})
	}
	dependencies := supervisor.Dependencies{
		Repository:      settingsRepository,
		State:           state,
		Gate:            gate,
		Console:         console,
		Sync:            sync,
		UserClient:      userClient,
		Inbox:           firstInbox(inbox),
		Conversation:    conversationStarter,
		TelegramBaseURL: telegramURL,
		Output:          output,
		VerifyTimeout:   testVerifyTimeout,
	}
	if customize != nil {
		customize(&dependencies)
	}
	instance := supervisor.New(dependencies)
	runResult := make(chan error, 1)
	go func() { runResult <- instance.Run(ctx) }()
	return &harness{output: output, state: state, cancel: cancel, runResult: runResult, httpClient: &http.Client{Timeout: 10 * time.Second}}
}

func firstInbox(starters []supervisor.InboxStarter) supervisor.InboxStarter {
	if len(starters) == 0 {
		return nil
	}
	return starters[0]
}

func (harness *harness) waitSetupBase(t *testing.T) string {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		if match := setupURLPattern.FindStringSubmatch(harness.output.String()); match != nil {
			return "http://127.0.0.1:" + match[1]
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("setup URL not printed; output:\n%s", harness.output.String())
	return ""
}

// requestJSON sends one request with an optional JSON body and decodes the JSON response into Response.
func requestJSON[Response any](t *testing.T, harness *harness, method, url string, body any) Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, _ := json.Marshal(body)
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := harness.httpClient.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer response.Body.Close()
	var decoded Response
	_ = json.NewDecoder(response.Body).Decode(&decoded)
	return decoded
}

func (harness *harness) waitMode(t *testing.T, base, mode string) statusBody {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		request, _ := http.NewRequest(http.MethodGet, base+"/api/status", nil)
		if response, err := harness.httpClient.Do(request); err == nil {
			var status statusBody
			_ = json.NewDecoder(response.Body).Decode(&status)
			response.Body.Close()
			if status.Mode == mode {
				return status
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("mode %q not reached at %s; output:\n%s", mode, base, harness.output.String())
	return statusBody{}
}

func reservePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

// buildSettingsConfig returns a complete configuration that listens on port.
func buildSettingsConfig(port int) settingsdomain.Config {
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.Token = "123456:SUPERVISOR"
	config.Chat.Allowed = map[int64]settingsdomain.ChatAccess{1001: {UserIDs: []int64{1001}}}
	config.Chat.GroupID = 1001
	config.Chat.AdminID = 1001
	config.MCP.Port = uint16(port)
	config.MCP.Token = "mcp-token"
	config.Providers[0].Command = "agent"
	config.Agents = map[string]settingsdomain.AgentConfig{"claude-code": {ProviderID: 1, Enabled: true}}
	return config
}

// Feature: 啟動模式切換
//
//	Scenario: 空資料庫進入 setup，套用設定後進入 running 並問候主場（go-runtime-skeleton: Setup mode and settings API；Running mode status and Telegram connection）
//	  Given 空資料庫與假 Bot API
//	  When 在 setup 位址 PUT 設定並 POST apply
//	  Then 輸出印出 setup 位址；設定的 port 上 /api/status 回 running；Bot API 收到 getMe、問候訊息與 getUpdates；取消後 Run 乾淨結束
func Test_Supervisor_Run_SwitchesFromSetupToRunning_AfterApply(t *testing.T) {
	telegram := newFakeTelegram(t, true)
	// a slow greeting: the greeting has reached the Bot API long before running mode is ready
	telegram.sendDelay = 300 * time.Millisecond
	harness := startSupervisor(t, telegram.server.URL)
	setupBase := harness.waitSetupBase(t)

	setupStatus := harness.waitMode(t, setupBase, "setup")
	port := reservePort(t)
	saved := requestJSON[okBody](t, harness, http.MethodPut, setupBase+"/settings/api/config", buildSettingsConfig(port))
	applied := requestJSON[okBody](t, harness, http.MethodPost, setupBase+"/settings/api/apply", nil)
	runningStatus := harness.waitMode(t, "http://127.0.0.1:"+strconv.Itoa(port), "running")

	if setupStatus.SettingsPendingApply || !saved.OK || !applied.OK {
		t.Fatalf("setup=%v saved=%v applied=%v", setupStatus, saved, applied)
	}
	if !runningStatus.OK || runningStatus.Reason != nil {
		t.Fatalf("running status = %v", runningStatus)
	}
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) && (len(telegram.listSent()) == 0 || telegram.countMethod("getUpdates") == 0) {
		time.Sleep(20 * time.Millisecond)
	}
	sent := telegram.listSent()
	if telegram.countMethod("getMe") == 0 || len(sent) != 1 || sent[0].ChatID != 1001 || !strings.Contains(sent[0].Text, "claude-code") {
		t.Fatalf("telegram calls: getMe=%d sent=%v updates=%d", telegram.countMethod("getMe"), sent, telegram.countMethod("getUpdates"))
	}

	waitForRunningLoop(t, harness, "http://127.0.0.1:"+strconv.Itoa(port))
	harness.cancel()
	select {
	case err := <-harness.runResult:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(waitTimeout):
		t.Fatal("Run did not stop after cancel")
	}
}

// Feature: 啟動模式切換
//
//	Scenario: apply 時設定不完整就留在 setup 並回報原因
//	  Given 空資料庫
//	  When 直接 POST apply
//	  Then 回 {ok:false,error:...} 且仍在 setup 模式
func Test_Supervisor_Run_RejectsApply_NoSettings(t *testing.T) {
	harness := startSupervisor(t, newFakeTelegram(t, true).server.URL)
	setupBase := harness.waitSetupBase(t)

	applied := requestJSON[okBody](t, harness, http.MethodPost, setupBase+"/settings/api/apply", nil)

	if applied.OK || applied.Error == "" {
		t.Fatalf("applied = %v", applied)
	}
	harness.waitMode(t, setupBase, "setup")
}

// Feature: 啟動模式切換
//
//	Scenario: Telegram token 無效時 Run 回傳錯誤
//	  Given getMe 回報 Unauthorized 的 Bot API，設定已存好
//	  When 啟動
//	  Then Run 結束並回傳含 getMe 的錯誤
func Test_Supervisor_Run_ReturnsError_GetMeFails(t *testing.T) {
	stored := buildSettingsConfig(reservePort(t))
	harness := startSupervisorStored(t, newFakeTelegram(t, false).server.URL, &stored, nil, nil, nil, nil)

	select {
	case err := <-harness.runResult:
		if err == nil || !strings.Contains(err.Error(), "getMe") {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(waitTimeout):
		t.Fatal("Run did not stop after getMe failed")
	}
}

// Feature: 啟動模式切換
//
//	Scenario: 進入 setup 模式時通知監聽者，狀態提供目前的網址（go-desktop-shell: Tray-mode logs and failures）
//	  Given 登記了 setup 監聽者的狀態與空資料庫
//	  When 啟動並進入 setup 模式，之後套用設定進入 running
//	  Then 監聽者收到該次 setup 位址（帶 ?view=settings）；setup 時狀態網址是同一個主機與 port 的根路徑；running 時網址是設定的 port
func Test_Supervisor_SetupMode_AnnouncesItsURL(t *testing.T) {
	telegram := newFakeTelegram(t, true)
	announced := make(chan string, 4)
	harness := startSupervisorWith(t, telegram.server.URL, func(state *supervisor.State) {
		state.OnSetup(func(url string) { announced <- url })
	})
	setupBase := harness.waitSetupBase(t)

	var url string
	select {
	case url = <-announced:
	case <-time.After(waitTimeout):
		t.Fatal("setup mode was not announced")
	}
	setupStateURL := harness.state.BaseURL()
	port := reservePort(t)
	_ = requestJSON[okBody](t, harness, http.MethodPut, setupBase+"/settings/api/config", buildSettingsConfig(port))
	_ = requestJSON[okBody](t, harness, http.MethodPost, setupBase+"/settings/api/apply", nil)
	_ = harness.waitMode(t, "http://127.0.0.1:"+strconv.Itoa(port), "running")

	if url != setupBase+"/?view=settings" || setupStateURL != setupBase {
		t.Fatalf("announced %q, state URL %q, want base %q", url, setupStateURL, setupBase)
	}
	if got := harness.state.BaseURL(); got != "http://127.0.0.1:"+strconv.Itoa(port) {
		t.Fatalf("running URL = %q", got)
	}
}
