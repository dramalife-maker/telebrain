package supervisor_test

import (
	"bytes"
	"context"
	"encoding/json"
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
	rdbmscmd "telebrain/cmd/rdbms"
	settingsctrl "telebrain/controllers/settings"
	statusctrl "telebrain/controllers/status"
	"telebrain/database/repository"
	"telebrain/routers"
	"telebrain/services/supervisor"

	"pkg/rdbms"
)

const waitTimeout = 30 * time.Second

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

// fakeTelegram records Bot API calls; getUpdates waits briefly and returns nothing.
type fakeTelegram struct {
	server *httptest.Server

	mutex   sync.Mutex
	methods []string
	sent    []map[string]any
	getMeOK bool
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
			var body map[string]any
			_ = json.Unmarshal(content, &body)
			fake.sent = append(fake.sent, body)
		}
		fake.mutex.Unlock()
		writer.Header().Set("Content-Type", "application/json")
		switch method {
		case "getMe":
			if !fake.getMeOK {
				_, _ = writer.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
				return
			}
			_, _ = writer.Write([]byte(`{"ok":true,"result":{"id":900001,"is_bot":true,"first_name":"B","username":"contract_bot"}}`))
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

func (fake *fakeTelegram) listSent() []map[string]any {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return append([]map[string]any(nil), fake.sent...)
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
	ctx, cancel := context.WithTimeout(context.Background(), 2*waitTimeout)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "supervisor.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := rdbmscmd.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	settingsRepository := repository.NewSettingsRepository(db)
	state := supervisor.NewState()
	gate := supervisor.NewApplyGate()
	console := routers.NewConsole(
		settingsctrl.NewController(query.NewGetConfig(settingsRepository), command.NewSaveConfig(settingsRepository, state), command.NewApplyConfig(gate)),
		statusctrl.NewController(state),
	)
	output := &lockedBuffer{}
	instance := supervisor.New(supervisor.Dependencies{
		Repository:      settingsRepository,
		State:           state,
		Gate:            gate,
		Console:         console,
		TelegramBaseURL: telegramURL,
		Output:          output,
	})
	runResult := make(chan error, 1)
	go func() { runResult <- instance.Run(ctx) }()
	return &harness{output: output, state: state, cancel: cancel, runResult: runResult, httpClient: &http.Client{Timeout: 10 * time.Second}}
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

func (harness *harness) request(t *testing.T, method, url string, body any) map[string]any {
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
	var decoded map[string]any
	_ = json.NewDecoder(response.Body).Decode(&decoded)
	return decoded
}

func (harness *harness) waitMode(t *testing.T, base, mode string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		request, _ := http.NewRequest(http.MethodGet, base+"/api/status", nil)
		if response, err := harness.httpClient.Do(request); err == nil {
			var status map[string]any
			_ = json.NewDecoder(response.Body).Decode(&status)
			response.Body.Close()
			if status["mode"] == mode {
				return status
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("mode %q not reached at %s; output:\n%s", mode, base, harness.output.String())
	return nil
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

func buildSettingsBody(port int) map[string]any {
	return map[string]any{
		"chat": map[string]any{
			"token": "123456:SUPERVISOR", "group_id": 1001, "admin_id": 1001,
			"allowed": map[string]any{"1001": map[string]any{"user_ids": []int64{1001}}},
		},
		"mcp":    map[string]any{"port": port, "token": "mcp-token"},
		"agents": map[string]any{"claude-code": map[string]any{"command": "agent"}},
	}
}

// Feature: 啟動模式切換
//
//	Scenario: 空資料庫進入 setup，套用設定後進入 running 並問候主場（go-runtime-skeleton: Setup mode and settings API；Running mode status and Telegram connection）
//	  Given 空資料庫與假 Bot API
//	  When 在 setup 位址 PUT 設定並 POST apply
//	  Then 輸出印出 setup 位址；設定的 port 上 /api/status 回 running；Bot API 收到 getMe、問候訊息與 getUpdates；取消後 Run 乾淨結束
func Test_Supervisor_Run_SwitchesFromSetupToRunning_AfterApply(t *testing.T) {
	telegram := newFakeTelegram(t, true)
	harness := startSupervisor(t, telegram.server.URL)
	setupBase := harness.waitSetupBase(t)

	setupStatus := harness.waitMode(t, setupBase, "setup")
	port := reservePort(t)
	saved := harness.request(t, http.MethodPut, setupBase+"/settings/api/config", buildSettingsBody(port))
	applied := harness.request(t, http.MethodPost, setupBase+"/settings/api/apply", nil)
	runningStatus := harness.waitMode(t, "http://127.0.0.1:"+strconv.Itoa(port), "running")

	if setupStatus["settings_pending_apply"] != false || saved["ok"] != true || applied["ok"] != true {
		t.Fatalf("setup=%v saved=%v applied=%v", setupStatus, saved, applied)
	}
	if runningStatus["ok"] != true || runningStatus["reason"] != nil {
		t.Fatalf("running status = %v", runningStatus)
	}
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) && (len(telegram.listSent()) == 0 || telegram.countMethod("getUpdates") == 0) {
		time.Sleep(20 * time.Millisecond)
	}
	sent := telegram.listSent()
	if telegram.countMethod("getMe") == 0 || len(sent) != 1 || sent[0]["chat_id"] != float64(1001) || !strings.Contains(sent[0]["text"].(string), "claude-code") {
		t.Fatalf("telegram calls: getMe=%d sent=%v updates=%d", telegram.countMethod("getMe"), sent, telegram.countMethod("getUpdates"))
	}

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

	applied := harness.request(t, http.MethodPost, setupBase+"/settings/api/apply", nil)

	if applied["ok"] != false || applied["error"] == nil {
		t.Fatalf("applied = %v", applied)
	}
	harness.waitMode(t, setupBase, "setup")
}

// Feature: 啟動模式切換
//
//	Scenario: Telegram token 無效時 Run 回傳錯誤
//	  Given getMe 回報 Unauthorized 的 Bot API
//	  When 設定並 apply
//	  Then Run 結束並回傳含 getMe 的錯誤
func Test_Supervisor_Run_ReturnsError_GetMeFails(t *testing.T) {
	harness := startSupervisor(t, newFakeTelegram(t, false).server.URL)
	setupBase := harness.waitSetupBase(t)
	harness.request(t, http.MethodPut, setupBase+"/settings/api/config", buildSettingsBody(reservePort(t)))

	harness.request(t, http.MethodPost, setupBase+"/settings/api/apply", nil)

	select {
	case err := <-harness.runResult:
		if err == nil || !strings.Contains(err.Error(), "getMe") {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(waitTimeout):
		t.Fatal("Run did not stop after getMe failed")
	}
}
