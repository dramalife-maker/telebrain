package contracttests

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

const miniPublicHost = "tb.example.com"

func isLoopbackPortOpen(port int) bool {
	connection, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = connection.Close()
	return true
}

// miniInitData is init data that Telegram would sign for userID with the bot token of the instance.
func miniInitData(userID int64) string {
	fields := map[string]string{
		"auth_date": strconv.FormatInt(time.Now().Add(-time.Minute).Unix(), 10),
		"query_id":  "AAHdF6IQAAAAAN0XohDhrOrc",
		"signature": "contract-signature",
		"user":      `{"id":` + strconv.FormatInt(userID, 10) + `,"first_name":"Owner"}`,
	}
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
	secret.Write([]byte(harness.FakeBotToken))
	signer := hmac.New(sha256.New, secret.Sum(nil))
	signer.Write([]byte(strings.Join(lines, "\n")))
	values := url.Values{}
	for key, value := range fields {
		values.Set(key, value)
	}
	values.Set("hash", hex.EncodeToString(signer.Sum(nil)))
	return values.Encode()
}

// applyMiniApp saves the miniapp block and applies it, and waits until the listener is up (running) or gone.
func applyMiniApp(ctx context.Context, t *testing.T, inst *harness.Instance, block map[string]any, wantRunning bool) {
	t.Helper()
	config := loadConfigObject(ctx, t, inst)
	config["miniapp"] = block
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPut, "/settings/api/config", config)
	applied := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/settings/api/apply", nil).DecodeObject(t)
	if applied["ok"] != true {
		t.Fatalf("apply: %v", applied)
	}
	port := int(block["port"].(int))
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if isLoopbackPortOpen(port) == wantRunning {
			if status, err := inst.Console.GetStatus(ctx); err == nil && status["startup_complete"] == true {
				if mini, isObject := status["miniapp"].(map[string]any); isObject && (mini["running"] == true) == wantRunning {
					return
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("the Mini App listener on %d did not become running=%v; output:\n%s", port, wantRunning, inst.ReadOutput())
}

// Feature: telegram-mini-app — 預設關閉，開啟後只提供 Mini App
//
//	Scenario: 預設不聽任何 port；開啟後 127.0.0.1 上只有 Mini App 的頁面與白名單 API，擁有者換到通行證後才讀得到待辦；關閉後 port 不再有人聽
//
// spectra-scenario: telegram-mini-app / Disabled by default
// spectra-scenario: telegram-mini-app / Enabled listener serves only the Mini App
// spectra-scenario: telegram-mini-app / Allowed route works with a token
// spectra-scenario: telegram-mini-app / Missing token is refused
// spectra-scenario: telegram-mini-app / Route outside the allowlist does not exist
// spectra-scenario: telegram-mini-app / Wrong host is refused
// spectra-scenario: telegram-mini-app / Owner opens the Mini App
func Test_MiniApp_ServesOnlyTheMiniAppBehindTheOwnerToken(t *testing.T) {
	verifies(t, "telegram-mini-app", "Mini App listener is opt-in and local")

	ctx, inst := startInstance(t)
	miniPort := freeLoopbackPort(t)
	mini := &harness.Console{Base: "http://127.0.0.1:" + strconv.Itoa(miniPort)}
	viaTunnel := harness.RequestOpts{Host: miniPublicHost}

	defaults := loadConfigObject(ctx, t, inst)["miniapp"].(map[string]any)
	if defaults["enabled"] != false || defaults["port"] != float64(8767) || defaults["public_url"] != "" {
		t.Fatalf("default miniapp settings: %v", defaults)
	}
	if inst.Bot.CountPolls() == 0 {
		inst.Bot.WaitRequestNamed(t, "getMe", 0, 5*time.Second)
	}

	applyMiniApp(ctx, t, inst, map[string]any{"enabled": true, "port": miniPort, "public_url": "https://" + miniPublicHost}, true)

	for _, path := range []string{"/api/status", "/api/settings", "/settings/api/config", "/static/js/app.js", "/mcp"} {
		if response := mini.Call(ctx, t, http.MethodGet, path, nil, viaTunnel); response.Status != http.StatusNotFound {
			t.Errorf("GET %s on the Mini App listener: HTTP %d %s", path, response.Status, response.Body)
		}
	}
	page := mini.Expect(ctx, t, http.StatusOK, http.MethodGet, "/", nil, viaTunnel)
	if !strings.Contains(string(page.Body), `id="mini-body"`) || !strings.HasPrefix(page.Header.Get("Content-Type"), "text/html") {
		t.Errorf("page: %s %q", page.Header.Get("Content-Type"), page.Body)
	}
	if !strings.Contains(string(page.Body), `src="/mini/app.js?v=`) || !strings.Contains(string(page.Body), `href="/mini/mini.css?v=`) || !strings.Contains(string(page.Body), `src="/shared/timezone.js?v=`) || !strings.Contains(string(page.Body), `src="https://telegram.org/js/telegram-web-app.js"`) {
		t.Errorf("the page does not version its local resources: %s", page.Body)
	}
	for path, want := range map[string]string{"/mini/app.js": "javascript", "/mini/app.js?v=1.0%2Babc": "javascript", "/mini/mini.css": "css", "/shared/timezone.js?v=1.0%2Babc": "javascript"} {
		file := mini.Expect(ctx, t, http.StatusOK, http.MethodGet, path, nil, viaTunnel)
		if !strings.Contains(file.Header.Get("Content-Type"), want) || len(file.Body) == 0 {
			t.Errorf("%s: %s, %d bytes", path, file.Header.Get("Content-Type"), len(file.Body))
		}
	}
	if response := mini.Call(ctx, t, http.MethodGet, "/", nil, harness.RequestOpts{Host: "127.0.0.1:" + strconv.Itoa(miniPort)}); response.Status != http.StatusMisdirectedRequest {
		t.Errorf("a request for the wrong host answered HTTP %d", response.Status)
	}
	if response := mini.Call(ctx, t, http.MethodGet, "/mini/api/todos", nil, viaTunnel); response.Status != http.StatusUnauthorized {
		t.Errorf("without a token: HTTP %d %s", response.Status, response.Body)
	}
	if response := mini.Call(ctx, t, http.MethodPost, "/mini/api/session", map[string]string{"init_data": miniInitData(inst.UserID + 1)}, viaTunnel); response.Status != http.StatusUnauthorized {
		t.Errorf("init data of another user: HTTP %d %s", response.Status, response.Body)
	}

	session := mini.Expect(ctx, t, http.StatusOK, http.MethodPost, "/mini/api/session", map[string]string{"init_data": miniInitData(inst.UserID)}, viaTunnel).DecodeObject(t)
	token, _ := session["token"].(string)
	if token == "" || session["expires_at"] == "" {
		t.Fatalf("session: %v", session)
	}
	withToken := harness.RequestOpts{Host: miniPublicHost, Authorization: "Bearer " + token}
	inst.Console.Expect(ctx, t, http.StatusCreated, http.MethodPost, "/api/todos", map[string]any{"title": "從手機看到"})
	console := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todos", nil)
	phone := mini.Expect(ctx, t, http.StatusOK, http.MethodGet, "/mini/api/todos", nil, withToken)
	if string(console.Body) != string(phone.Body) || !strings.Contains(string(phone.Body), "從手機看到") {
		t.Errorf("console %s\nphone   %s", console.Body, phone.Body)
	}
	for _, target := range []struct{ method, path string }{{http.MethodPost, "/mini/api/memories"}, {http.MethodGet, "/mini/api/settings"}, {http.MethodGet, "/mini/api/status"}} {
		if response := mini.Call(ctx, t, target.method, target.path, nil, withToken); response.Status != http.StatusNotFound {
			t.Errorf("%s %s with a token: HTTP %d", target.method, target.path, response.Status)
		}
	}
	if menu := inst.Bot.ListRequestsNamed("setChatMenuButton"); len(menu) == 0 || !strings.Contains(menu[len(menu)-1].Params["menu_button"].(map[string]any)["type"].(string), "web_app") {
		t.Errorf("menu button requests: %+v", menu)
	}

	applyMiniApp(ctx, t, inst, map[string]any{"enabled": false, "port": miniPort, "public_url": "https://" + miniPublicHost}, false)
	if isLoopbackPortOpen(miniPort) {
		t.Errorf("the Mini App port %d still listens after disabling", miniPort)
	}
}
