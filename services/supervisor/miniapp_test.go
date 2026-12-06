package supervisor_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	settingsdomain "telebrain/domain/settings"
	"telebrain/routers"
	"telebrain/services/supervisor"
)

const miniPublicHost = "tb.example.com"

var miniFiles = fstest.MapFS{
	"index.html":      {Data: []byte("<html>console</html>")},
	"mini/index.html": {Data: []byte("<html>mini</html>")},
}

// miniStatusBody is the miniapp part of GET /api/status.
type miniStatusBody struct {
	MiniApp struct {
		Enabled bool   `json:"enabled"`
		Running bool   `json:"running"`
		Address string `json:"address"`
		Error   string `json:"error"`
	} `json:"miniapp"`
}

func withMiniApp(dependencies *supervisor.Dependencies) {
	dependencies.MiniApp = routers.NewMiniApp(dependencies.Console, miniFiles)
}

// miniConfig is a running configuration with the Mini App on miniPort.
func miniConfig(port, miniPort int, enabled bool) settingsdomain.Config {
	config := buildSettingsConfig(port)
	config.MiniApp = settingsdomain.MiniAppConfig{Enabled: enabled, Port: uint16(miniPort), PublicURL: "https://" + miniPublicHost}
	return config
}

func startMini(t *testing.T, config settingsdomain.Config) (*harness, string, *fakeTelegram) {
	t.Helper()
	telegram := newFakeTelegram(t, true)
	instance := startSupervisorBuilt(t, telegram.server.URL, &config, nil, nil, nil, nil, nil, withMiniApp)
	base := "http://127.0.0.1:" + strconv.Itoa(int(config.MCP.Port))
	instance.waitMode(t, base, "running")
	waitStartupComplete(t, instance, base)
	return instance, base, telegram
}

// waitMiniStatus polls the status, which is unreachable while a restart is under way, until done accepts it.
func waitMiniStatus(t *testing.T, instance *harness, base string, done func(miniStatusBody) bool) miniStatusBody {
	t.Helper()
	var status miniStatusBody
	for deadline := time.Now().Add(waitTimeout); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		response, err := instance.httpClient.Get(base + "/api/status")
		if err != nil {
			continue
		}
		status = miniStatusBody{}
		_ = json.NewDecoder(response.Body).Decode(&status)
		response.Body.Close()
		if done(status) {
			return status
		}
	}
	t.Fatalf("the status never reached the expected state; last %+v", status.MiniApp)
	return status
}

func miniStatus(t *testing.T, instance *harness, base string) miniStatusBody {
	t.Helper()
	return requestJSON[miniStatusBody](t, instance, http.MethodGet, base+"/api/status", nil)
}

// miniGet requests path of the Mini App listener on miniPort as the tunnel would: with the public host.
func miniGet(t *testing.T, miniPort int, path string, headers map[string]string) (int, string, error) {
	t.Helper()
	request, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+strconv.Itoa(miniPort)+path, nil)
	request.Host = miniPublicHost
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	if err != nil {
		return 0, "", err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(body), nil
}

func miniInitData(botToken string, ownerID int64) string {
	fields := map[string]string{"auth_date": strconv.FormatInt(time.Now().Add(-time.Minute).Unix(), 10), "signature": "s", "user": `{"id":` + strconv.FormatInt(ownerID, 10) + `}`}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	lines := make([]string, 0, len(keys))
	for _, key := range keys {
		lines = append(lines, key+"="+fields[key])
	}
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	secret.Write([]byte(botToken))
	signer := hmac.New(sha256.New, secret.Sum(nil))
	signer.Write([]byte(strings.Join(lines, "\n")))
	values := url.Values{}
	for key, value := range fields {
		values.Set(key, value)
	}
	values.Set("hash", hex.EncodeToString(signer.Sum(nil)))
	return values.Encode()
}

// miniLogin posts init data to the session route and returns the status and the token.
func miniLogin(t *testing.T, miniPort int, initData string) (int, string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"init_data": initData})
	request, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1:"+strconv.Itoa(miniPort)+"/mini/api/session", strings.NewReader(string(body)))
	request.Host = miniPublicHost
	request.Header.Set("Content-Type", "application/json")
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var decoded struct{ Token string }
	content, _ := io.ReadAll(response.Body)
	_ = json.Unmarshal([]byte(strings.ReplaceAll(string(content), `"token"`, `"Token"`)), &decoded)
	return response.StatusCode, decoded.Token
}

func isListening(port int) bool {
	connection, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 500*time.Millisecond)
	if err != nil {
		return false
	}
	_ = connection.Close()
	return true
}

func waitForListening(t *testing.T, port int, want bool) {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		if isListening(port) == want {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("port %d listening = %v never became %v", port, !want, want)
}

// Feature: Mini App 監聽
//
//	Scenario: 開關預設關閉，沒有任何東西聽在 Mini App 的 port
//	  Given 設定沒有啟用 Mini App 的 running 模式
//	  When 查狀態與連線 Mini App 的 port
//	  Then 狀態是未啟用、沒有位址；連不上
//
// spectra-scenario: telegram-mini-app / Disabled by default
func Test_Supervisor_MiniApp_IsOffByDefault(t *testing.T) {
	miniPort := reservePort(t)
	instance, base, _ := startMini(t, miniConfig(reservePort(t), miniPort, false))

	status := miniStatus(t, instance, base)

	if status.MiniApp.Enabled || status.MiniApp.Running || status.MiniApp.Address != "" || isListening(miniPort) {
		t.Fatalf("status %+v, listening %v", status.MiniApp, isListening(miniPort))
	}
}

// Feature: Mini App 監聽
//
//	Scenario: 啟用後只在 127.0.0.1 提供 Mini App 的頁面與 API，其餘 404，網域不對 421
//	  Given 啟用 Mini App 的 running 模式，對外網址 https://tb.example.com
//	  When 查狀態；以對外網域 GET /、/api/settings、/mini/api/inbox（沒有通行證）；以 127.0.0.1 當網域 GET /
//	  Then 狀態是執行中與 127.0.0.1:port；頁面 200；/api/settings 404；/mini/api/inbox 401；錯網域 421
//
// spectra-scenario: telegram-mini-app / Enabled listener serves only the Mini App
// spectra-scenario: telegram-mini-app / Wrong host is refused
func Test_Supervisor_MiniApp_ServesOnlyTheMiniApp(t *testing.T) {
	miniPort := reservePort(t)
	instance, base, _ := startMini(t, miniConfig(reservePort(t), miniPort, true))

	status := miniStatus(t, instance, base)
	pageStatus, page, pageErr := miniGet(t, miniPort, "/", nil)
	settingsStatus, _, _ := miniGet(t, miniPort, "/api/settings", nil)
	inboxStatus, _, _ := miniGet(t, miniPort, "/mini/api/inbox", nil)
	request, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+strconv.Itoa(miniPort)+"/", nil)
	wrongHost, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)

	if !status.MiniApp.Enabled || !status.MiniApp.Running || status.MiniApp.Address != "127.0.0.1:"+strconv.Itoa(miniPort) || status.MiniApp.Error != "" {
		t.Fatalf("status %+v", status.MiniApp)
	}
	if pageErr != nil || pageStatus != 200 || page != "<html>mini</html>" || settingsStatus != 404 || inboxStatus != 401 {
		t.Fatalf("page %d %q (%v), settings %d, inbox %d", pageStatus, page, pageErr, settingsStatus, inboxStatus)
	}
	if err != nil {
		t.Fatal(err)
	}
	wrongHost.Body.Close()
	if wrongHost.StatusCode != http.StatusMisdirectedRequest {
		t.Fatalf("wrong host answered %d", wrongHost.StatusCode)
	}
}

// Feature: Mini App 監聽
//
//	Scenario: Mini App 的 port 被占用時系統照常執行，狀態回報失敗原因
//	  Given Mini App 的 port 已被別的程式占用
//	  When 啟用並啟動
//	  Then 模式是 running 且啟動完成；Mini App 狀態不是執行中，帶失敗原因
//
// spectra-scenario: telegram-mini-app / Mini App listener is opt-in and local
func Test_Supervisor_MiniApp_StartFailureDoesNotStopTheSystem(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = taken.Close() })
	instance, base, _ := startMini(t, miniConfig(reservePort(t), taken.Addr().(*net.TCPAddr).Port, true))

	status := miniStatus(t, instance, base)

	if !status.MiniApp.Enabled || status.MiniApp.Running || status.MiniApp.Error == "" {
		t.Fatalf("status %+v", status.MiniApp)
	}
}

// Feature: Mini App 監聽
//
//	Scenario: 套用關閉設定時關掉監聽；換 bot token 並套用後舊通行證失效
//	  Given 啟用中的 Mini App 與一張擁有者的通行證
//	  When 換 chat.token 並套用；再把開關關掉並套用
//	  Then 舊通行證在新的監聽上是 401，用新 token 簽的 initData 才登得進去；關掉後 Mini App 的 port 不再有人聽，狀態是未啟用
//
// spectra-scenario: telegram-mini-app / Token stops working after the bot token changes
// spectra-scenario: telegram-mini-app / Mini App listener is opt-in and local
func Test_Supervisor_MiniApp_ApplyRestartsAndStopsTheListener(t *testing.T) {
	port, miniPort := reservePort(t), reservePort(t)
	config := miniConfig(port, miniPort, true)
	instance, base, _ := startMini(t, config)
	granted, oldToken := miniLogin(t, miniPort, miniInitData(config.Chat.Token, config.Chat.AdminID))
	// authorized is the status of a request with token: 404 for a token that is accepted (the route does not exist), 401 for one that is not
	authorized := func(token string) int {
		status, _, err := miniGet(t, miniPort, "/mini/api/ping", map[string]string{"Authorization": "Bearer " + token})
		if err != nil {
			return 0
		}
		return status
	}
	waitForRestart := func() {
		deadline := time.Now().Add(waitTimeout)
		for time.Now().Before(deadline) {
			if authorized(oldToken) == 401 {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("the listener was not restarted by the apply")
	}

	config.Chat.Token = "654321:ROTATED"
	requestJSON[okBody](t, instance, http.MethodPut, base+"/settings/api/config", config)
	if live := authorized(oldToken); live != 404 {
		t.Fatalf("the token before the apply answered %d", live)
	}
	applied := requestJSON[okBody](t, instance, http.MethodPost, base+"/settings/api/apply", nil)
	waitForRestart()
	waitStartupComplete(t, instance, base)
	staleStatus := authorized(oldToken)
	oldInitData, _ := miniLogin(t, miniPort, miniInitData("123456:SUPERVISOR", config.Chat.AdminID))
	freshStatus, _ := miniLogin(t, miniPort, miniInitData(config.Chat.Token, config.Chat.AdminID))

	config.MiniApp.Enabled = false
	requestJSON[okBody](t, instance, http.MethodPut, base+"/settings/api/config", config)
	requestJSON[okBody](t, instance, http.MethodPost, base+"/settings/api/apply", nil)
	waitForListening(t, miniPort, false)
	status := waitMiniStatus(t, instance, base, func(status miniStatusBody) bool { return !status.MiniApp.Enabled })

	if granted != 200 || oldToken == "" || !applied.OK {
		t.Fatalf("login %d token %q, apply %+v", granted, oldToken, applied)
	}
	if staleStatus != 401 || oldInitData != 401 || freshStatus != 200 {
		t.Fatalf("old token %d, init data of the old bot token %d, init data of the new one %d", staleStatus, oldInitData, freshStatus)
	}
	if status.MiniApp.Enabled || status.MiniApp.Running {
		t.Fatalf("status after disabling %+v", status.MiniApp)
	}
}

// Feature: Mini App 監聽
//
//	Scenario: 啟動時啟用的設 web_app 選單按鈕，本來就停用的不送；執行中改成停用並套用時設回預設
//	  Given 啟用與未啟用的 running 模式與假 Bot API
//	  When 啟動完成；再把啟用的那個停用並套用
//	  Then 啟用的收到一次、停用的收到零次 setChatMenuButton；停用套用後啟用的那個再收到一次（共兩次）
//
// spectra-scenario: telegram-mini-app / Enabling sets the menu button
// spectra-scenario: telegram-mini-app / Disabling restores the default menu button
func Test_Supervisor_MiniApp_SetsTheMenuButtonAtStart(t *testing.T) {
	_, _, untouched := startMini(t, miniConfig(reservePort(t), reservePort(t), false))
	config := miniConfig(reservePort(t), reservePort(t), true)
	instance, base, telegram := startMini(t, config)

	if calls := untouched.countMethod("setChatMenuButton"); calls != 0 {
		t.Errorf("disabled at start: setChatMenuButton called %d times", calls)
	}
	if calls := telegram.countMethod("setChatMenuButton"); calls != 1 {
		t.Fatalf("enabled at start: setChatMenuButton called %d times", calls)
	}

	config.MiniApp.Enabled = false
	requestJSON[okBody](t, instance, http.MethodPut, base+"/settings/api/config", config)
	requestJSON[okBody](t, instance, http.MethodPost, base+"/settings/api/apply", nil)
	deadline := time.Now().Add(waitTimeout)
	for telegram.countMethod("setChatMenuButton") < 2 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if calls := telegram.countMethod("setChatMenuButton"); calls != 2 {
		t.Errorf("after disabling: setChatMenuButton called %d times", calls)
	}
}
