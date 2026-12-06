package miniapp_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/controllers/middleware"
	miniappctrl "telebrain/controllers/miniapp"
	"telebrain/domain/miniapp"

	"github.com/gofiber/fiber/v3"
)

const (
	botToken    = "123456:TEST-TOKEN"
	ownerID     = int64(279058397)
	publicHost  = "tb.example.com"
	maskedError = `{"ok":false,"error":"伺服器錯誤"}`
)

func sign(fields map[string]string) string {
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

func initData(authDate time.Time, userID int64) string {
	return sign(map[string]string{
		"auth_date": strconv.FormatInt(authDate.Unix(), 10),
		"signature": "sig-1",
		"user":      `{"id":` + strconv.FormatInt(userID, 10) + `}`,
	})
}

// stubAPI is the allowlisted routes of the tests: what the router of the Mini App registers, reduced to answers.
func stubAPI(router fiber.Router) {
	router.Get("/todos", func(ctx fiber.Ctx) error { return ctx.JSON(fiber.Map{"ok": true, "todos": []string{}}) })
	router.Post("/todos", func(ctx fiber.Ctx) error { return ctx.JSON(fiber.Map{"ok": true, "length": len(ctx.Body())}) })
	router.Post("/inbox/advice/:id/messages", func(ctx fiber.Ctx) error { return ctx.JSON(fiber.Map{"ok": true}) })
	router.Post("/inbox/advice/:id/session/reset", func(ctx fiber.Ctx) error { return ctx.JSON(fiber.Map{"ok": true}) })
	router.Post("/inbox/advice/:id/send", func(ctx fiber.Ctx) error { return ctx.JSON(fiber.Map{"ok": true}) })
	router.Get("/boom", func(fiber.Ctx) error { return errors.New("database password is hunter2") })
	router.Get("/five", func(ctx fiber.Ctx) error { return ctx.Status(500).SendString("stack trace with hunter2") })
	router.Get("/panic", func(fiber.Ctx) error { panic("nil map in secret handler hunter2") })
	router.Get("/bad-request", func(fiber.Ctx) error { return fiber.NewError(http.StatusBadRequest, "id 須為整數") })
}

type fixture struct {
	app     *fiber.App
	gateway *miniapp.Gateway
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	gateway := miniapp.NewGateway(botToken, ownerID, miniapp.DefaultPolicy())
	controller := miniappctrl.NewController(gateway, miniappctrl.Options{AllowedHost: publicHost})
	app := fiber.New(fiber.Config{ErrorHandler: controller.ErrorHandler, BodyLimit: miniappctrl.BodyLimit})
	controller.Install(app)
	controller.API(app, stubAPI)
	controller.NotFound(app)
	return fixture{app: app, gateway: gateway}
}

type reply struct {
	status int
	header http.Header
	body   string
}

func (instance fixture) do(t *testing.T, method, target string, body string, headers map[string]string) reply {
	t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Host = publicHost
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		if name == "Host" {
			request.Host = value
			continue
		}
		request.Header.Set(name, value)
	}
	response, err := instance.app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return reply{status: response.StatusCode, header: response.Header, body: string(content)}
}

func (instance fixture) login(t *testing.T) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"init_data": initData(time.Now().Add(-time.Minute), ownerID)})
	answer := instance.do(t, http.MethodPost, "/mini/api/session", string(body), map[string]string{"CF-Connecting-IP": "203.0.113." + strconv.Itoa(int(time.Now().UnixNano()%200))})
	var decoded struct {
		OK        bool   `json:"ok"`
		Token     string `json:"token"`
		ExpiresAt string `json:"expires_at"`
	}
	if err := json.Unmarshal([]byte(answer.body), &decoded); err != nil || answer.status != 200 || !decoded.OK || decoded.Token == "" {
		t.Fatalf("login: %d %s", answer.status, answer.body)
	}
	return decoded.Token
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

// Feature: Mini App 閘道
//
//	Scenario: 擁有者的 initData 換到通行證；被竄改、過期或屬於別人的一律 401「驗證失敗」
//	  Given 簽名正確的 initData，與竄改 user、六分鐘前、別人的三種 initData
//	  When POST /mini/api/session
//	  Then 前者 200 帶 token 與一小時後的 expires_at；後三者都是 401 與固定訊息，不說明原因
//
// spectra-scenario: telegram-mini-app / Owner opens the Mini App
// spectra-scenario: telegram-mini-app / Tampered init data is refused
// spectra-scenario: telegram-mini-app / Stale init data is refused
// spectra-scenario: telegram-mini-app / Another Telegram user is refused
func Test_Session_ExchangesInitDataForAToken(t *testing.T) {
	instance := newFixture(t)
	post := func(data string, ip string) reply {
		body, _ := json.Marshal(map[string]string{"init_data": data})
		return instance.do(t, http.MethodPost, "/mini/api/session", string(body), map[string]string{"CF-Connecting-IP": ip})
	}
	good := initData(time.Now().Add(-time.Minute), ownerID)
	tampered := strings.Replace(good, url.QueryEscape(`{"id":`+strconv.FormatInt(ownerID, 10)+`}`), url.QueryEscape(`{"id":1}`), 1)

	granted := post(good, "198.51.100.1")
	refused := []reply{
		post(tampered, "198.51.100.2"),
		post(initData(time.Now().Add(-6*time.Minute), ownerID), "198.51.100.3"),
		post(initData(time.Now().Add(-time.Minute), ownerID+1), "198.51.100.4"),
		instance.do(t, http.MethodPost, "/mini/api/session", `{"init_data":""}`, map[string]string{"CF-Connecting-IP": "198.51.100.5"}),
		instance.do(t, http.MethodPost, "/mini/api/session", `not json`, map[string]string{"CF-Connecting-IP": "198.51.100.6"}),
	}

	var decoded struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal([]byte(granted.body), &decoded); err != nil || granted.status != 200 || decoded.Token == "" {
		t.Fatalf("granted: %d %s", granted.status, granted.body)
	}
	if remaining := time.Until(decoded.ExpiresAt); remaining < 59*time.Minute || remaining > time.Hour {
		t.Fatalf("expires in %v", remaining)
	}
	for index, answer := range refused {
		if answer.status != http.StatusUnauthorized || answer.body != `{"ok":false,"error":"驗證失敗"}` {
			t.Errorf("refused %d: %d %s", index, answer.status, answer.body)
		}
	}
}

// Feature: Mini App 閘道
//
//	Scenario: 沒帶、帶錯或過期的通行證一律 401；有效的通行證放行
//	  Given 一張有效通行證與一張被續期作廢的通行證
//	  When 請求白名單內的路由
//	  Then 沒帶、格式不對、不認得、已作廢的是 401；有效的是 200
//
// spectra-scenario: telegram-mini-app / Missing token is refused
func Test_API_RequiresAValidToken(t *testing.T) {
	instance := newFixture(t)
	token := instance.login(t)
	renewed := instance.do(t, http.MethodPost, "/mini/api/session/refresh", "", bearer(token))
	var decoded struct{ Token string }
	_ = json.Unmarshal([]byte(strings.ReplaceAll(renewed.body, `"token"`, `"Token"`)), &decoded)

	tests := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{name: "no header", want: 401},
		{name: "wrong scheme", headers: map[string]string{"Authorization": "Basic " + token}, want: 401},
		{name: "empty bearer", headers: map[string]string{"Authorization": "Bearer "}, want: 401},
		{name: "unknown token", headers: bearer("nope"), want: 401},
		{name: "revoked by the refresh", headers: bearer(token), want: 401},
		{name: "valid", headers: bearer(decoded.Token), want: 200},
		{name: "valid with a lowercase scheme", headers: map[string]string{"Authorization": "bearer " + decoded.Token}, want: 200},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			answer := instance.do(t, http.MethodGet, "/mini/api/todos", "", testCase.headers)

			if answer.status != testCase.want {
				t.Fatalf("%d %s", answer.status, answer.body)
			}
			if testCase.want == 401 && answer.body != `{"ok":false,"error":"驗證失敗"}` {
				t.Fatalf("body %s", answer.body)
			}
		})
	}
	if renewed.status != 200 || decoded.Token == "" {
		t.Fatalf("refresh: %d %s", renewed.status, renewed.body)
	}
}

// Feature: Mini App 閘道
//
//	Scenario: 白名單以外的路由不存在，有通行證也一樣
//	  Given 一張有效通行證
//	  When POST /mini/api/memories、GET /mini/api/settings、GET /mini/api/session/refresh、任意其他路徑
//	  Then 都是 404
//
// spectra-scenario: telegram-mini-app / Route outside the allowlist does not exist
func Test_API_UnlistedRoutesAnswer404(t *testing.T) {
	instance := newFixture(t)
	token := instance.login(t)

	for _, target := range []struct{ method, path string }{
		{http.MethodPost, "/mini/api/memories"}, {http.MethodGet, "/mini/api/settings"}, {http.MethodGet, "/mini/api/session/refresh"},
		{http.MethodDelete, "/mini/api/todos"}, {http.MethodGet, "/api/todos"}, {http.MethodGet, "/settings"}, {http.MethodPost, "/mcp"}, {http.MethodGet, "/mini/api"},
	} {
		answer := instance.do(t, target.method, target.path, "", bearer(token))

		if answer.status != http.StatusNotFound {
			t.Errorf("%s %s: %d %s", target.method, target.path, answer.status, answer.body)
		}
	}
}

// Feature: Mini App 閘道
//
//	Scenario: Host 不是對外網址的主機就回 421
//	  Given 對外網址 https://tb.example.com
//	  When 請求帶 Host 127.0.0.1:8767、其他網域，或對外網址的主機（大小寫不拘）
//	  Then 前兩者 421，後者放行
//
// spectra-scenario: telegram-mini-app / Wrong host is refused
func Test_Host_MustBeThePublicHost(t *testing.T) {
	instance := newFixture(t)
	token := instance.login(t)

	for host, want := range map[string]int{"127.0.0.1:8767": 421, "evil.example.org": 421, "localhost": 421, "TB.Example.COM": 200, publicHost: 200} {
		headers := bearer(token)
		headers["Host"] = host

		answer := instance.do(t, http.MethodGet, "/mini/api/todos", "", headers)

		if answer.status != want {
			t.Errorf("host %q: %d %s", host, answer.status, answer.body)
		}
	}
	if answer := instance.do(t, http.MethodGet, "/anything", "", map[string]string{"Host": "127.0.0.1:8767"}); answer.status != 421 {
		t.Errorf("unknown path on a wrong host: %d", answer.status)
	}
}

// Feature: Mini App 閘道
//
//	Scenario: 5xx 的內容一律換成固定訊息；4xx 照舊
//	  Given 一個回傳內部錯誤的處理函式、一個自己寫 500 內文的處理函式、一個回 400 的處理函式
//	  When 請求它們
//	  Then 前兩者是 500 與「伺服器錯誤」且不含原內容；後者 400 帶原訊息
//
// spectra-scenario: telegram-mini-app / Internal errors are not exposed
func Test_ServerErrors_AreMasked(t *testing.T) {
	instance := newFixture(t)
	token := instance.login(t)

	boom := instance.do(t, http.MethodGet, "/mini/api/boom", "", bearer(token))
	panicked := instance.do(t, http.MethodGet, "/mini/api/panic", "", bearer(token))
	afterPanic := instance.do(t, http.MethodGet, "/mini/api/todos", "", bearer(token))
	five := instance.do(t, http.MethodGet, "/mini/api/five", "", bearer(token))
	bad := instance.do(t, http.MethodGet, "/mini/api/bad-request", "", bearer(token))

	for name, answer := range map[string]reply{"returned error": boom, "written 500": five, "panic": panicked} {
		if answer.status != 500 || answer.body != maskedError || strings.Contains(answer.body, "hunter2") || !strings.HasPrefix(answer.header.Get("Content-Type"), "application/json") {
			t.Errorf("%s: %d %q %q", name, answer.status, answer.body, answer.header.Get("Content-Type"))
		}
	}
	if afterPanic.status != 200 {
		t.Errorf("a request after the panic: %d %s", afterPanic.status, afterPanic.body)
	}
	if bad.status != 400 || bad.body != `{"ok":false,"error":"id 須為整數"}` {
		t.Errorf("400: %d %s", bad.status, bad.body)
	}
}

// Feature: Mini App 閘道
//
//	Scenario: 同一來源每分鐘最多 10 次登入，全部來源合計最多 30 次
//	  Given 同一個來源位址連續送出登入
//	  When 送第 11 次；再換不同來源直到合計超過 30
//	  Then 第 11 次是 429；不同來源各自計算；合計第 31 次也是 429
//
// spectra-scenario: telegram-mini-app / Session route is rate limited
func Test_Session_IsRateLimited(t *testing.T) {
	instance := newFixture(t)
	attempt := func(ip string) int {
		return instance.do(t, http.MethodPost, "/mini/api/session", `{"init_data":"x"}`, map[string]string{"CF-Connecting-IP": ip}).status
	}

	var first []int
	for range 11 {
		first = append(first, attempt("203.0.113.9"))
	}
	otherIP := attempt("203.0.113.10")
	for range 10 {
		attempt("203.0.113.20")
	}
	for index := range 9 {
		attempt("198.51.100." + strconv.Itoa(30+index))
	}
	total := attempt("192.0.2.77")

	if !slices.Equal(first[:10], slices.Repeat([]int{401}, 10)) || first[10] != http.StatusTooManyRequests {
		t.Fatalf("first run %v", first)
	}
	if otherIP != http.StatusUnauthorized {
		t.Fatalf("another address got %d", otherIP)
	}
	if total != http.StatusTooManyRequests {
		t.Fatalf("the 31st login in total got %d", total)
	}
}

// Feature: Mini App 閘道
//
//	Scenario: 會啟動 AI 的路由每張通行證每分鐘 10 次，其他路由 120 次
//	  Given 一張有效通行證
//	  When 連續送 11 次 /messages（中間續期一次）、再送 /session/reset、再送一般路由直到額度用完（續期也算一次）
//	  Then /messages 第 11 次 429（續期不會重置計數）；/session/reset 與 /messages 共用 AI 額度；一般路由第 121 次 429，且不受 AI 額度影響
//
// spectra-scenario: telegram-mini-app / Session route is rate limited
func Test_API_RateLimitsPerToken(t *testing.T) {
	instance := newFixture(t)
	token := instance.login(t)
	post := func(token, path string) int {
		return instance.do(t, http.MethodPost, path, `{}`, bearer(token)).status
	}

	var messages []int
	for range 9 {
		messages = append(messages, post(token, "/mini/api/inbox/advice/1/messages"))
	}
	renewed := instance.do(t, http.MethodPost, "/mini/api/session/refresh", "", bearer(token))
	var decoded struct{ Token string }
	_ = json.Unmarshal([]byte(strings.ReplaceAll(renewed.body, `"token"`, `"Token"`)), &decoded)
	messages = append(messages, post(decoded.Token, "/mini/api/inbox/advice/1/messages"))
	eleventh := post(decoded.Token, "/mini/api/inbox/advice/2/messages")
	reset := post(decoded.Token, "/mini/api/inbox/advice/1/session/reset")
	var plain []int
	for range 118 {
		plain = append(plain, instance.do(t, http.MethodGet, "/mini/api/todos", "", bearer(decoded.Token)).status)
	}
	lastAllowed := instance.do(t, http.MethodGet, "/mini/api/todos", "", bearer(decoded.Token)).status
	overLimit := instance.do(t, http.MethodGet, "/mini/api/todos", "", bearer(decoded.Token)).status

	if slices.Contains(messages, 429) || eleventh != 429 || reset != 429 {
		t.Fatalf("messages %v, eleventh %d, reset %d", messages, eleventh, reset)
	}
	if slices.Contains(plain, 429) || lastAllowed != 200 || overLimit != 429 {
		t.Fatalf("plain statuses %v, last allowed %d, over limit %d", slices.Compact(plain), lastAllowed, overLimit)
	}
}

// Feature: Mini App 閘道
//
//	Scenario: 代發路由與 AI 路由共用每張通行證每分鐘 10 次
//	  Given 一張有效通行證
//	  When 連續送 10 次 /send，再送第 11 次，再送 /messages
//	  Then 前 10 次到達處理函式，第 11 次 429，/messages 也因共用額度而 429；沒有通行證是 401
//
// spectra-scenario: telegram-mini-app / Send route is allowlisted and rate limited
func Test_API_SendRouteSharesTheAIRateLimit(t *testing.T) {
	instance := newFixture(t)
	token := instance.login(t)
	send := func(token string) int {
		return instance.do(t, http.MethodPost, "/mini/api/inbox/advice/215/send", `{}`, bearer(token)).status
	}

	var allowed []int
	for range 10 {
		allowed = append(allowed, send(token))
	}
	eleventh := send(token)
	shared := instance.do(t, http.MethodPost, "/mini/api/inbox/advice/215/messages", `{}`, bearer(token)).status
	anonymous := instance.do(t, http.MethodPost, "/mini/api/inbox/advice/215/send", `{}`, nil).status

	if slices.Contains(allowed, 429) || slices.Contains(allowed, 401) || eleventh != 429 || shared != 429 || anonymous != 401 {
		t.Fatalf("allowed %v, eleventh %d, shared %d, anonymous %d", allowed, eleventh, shared, anonymous)
	}
}

// Feature: Mini App 閘道
//
//	Scenario: 每個回應帶安全標頭，API 回應不快取，網頁帶 CSP
//	  Given 一個 API 回應與一個 404 回應
//	  When 檢查標頭
//	  Then 都有 nosniff 與 no-referrer 與 CSP；API 是 no-store；CSP 允許 telegram.org 的 script 與 web.telegram.org 的外框，沒有 X-Frame-Options
func Test_Responses_CarrySecurityHeaders(t *testing.T) {
	instance := newFixture(t)
	token := instance.login(t)

	api := instance.do(t, http.MethodGet, "/mini/api/todos", "", bearer(token))
	missing := instance.do(t, http.MethodGet, "/nothing-here", "", nil)

	for name, answer := range map[string]reply{"api": api, "404": missing} {
		if answer.header.Get("X-Content-Type-Options") != "nosniff" || answer.header.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s headers %v", name, answer.header)
		}
		csp := answer.header.Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'self'", "script-src 'self' https://telegram.org", "connect-src 'self'", "frame-ancestors https://web.telegram.org", "base-uri 'none'", "object-src 'none'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("%s CSP %q lacks %q", name, csp, want)
			}
		}
		if answer.header.Get("X-Frame-Options") != "" {
			t.Errorf("%s sets X-Frame-Options", name)
		}
	}
	if api.header.Get("Cache-Control") != "no-store" {
		t.Errorf("api cache control %q", api.header.Get("Cache-Control"))
	}
}

// Feature: Mini App 閘道
//
//	Scenario: 請求本文最多 64KB，有本文時只收 JSON
//	  Given 一張有效通行證
//	  When 送 70KB 的本文、送 text/plain 的本文、送 JSON 本文與沒有本文的請求
//	  Then 前者 413、次者 415；JSON 本文與沒有本文的請求照常
func Test_Requests_AreLimitedInSizeAndType(t *testing.T) {
	instance := newFixture(t)
	token := instance.login(t)
	plain := bearer(token)
	plain["Content-Type"] = "text/plain"

	bigRequest := httptest.NewRequest(http.MethodPost, "/mini/api/todos", strings.NewReader(`{"title":"`+strings.Repeat("x", 70*1024)+`"}`))
	bigRequest.Host = publicHost
	bigRequest.Header.Set("Content-Type", "application/json")
	bigRequest.Header.Set("Authorization", "Bearer "+token)
	bigResponse, bigErr := instance.app.Test(bigRequest, fiber.TestConfig{Timeout: 5 * time.Second})
	wrongType := instance.do(t, http.MethodPost, "/mini/api/todos", `{"title":"x"}`, plain)
	json := instance.do(t, http.MethodPost, "/mini/api/todos", `{"title":"x"}`, bearer(token))
	empty := instance.do(t, http.MethodPost, "/mini/api/inbox/advice/1/session/reset", "", bearer(token))

	// the test transport reports the refusal of fasthttp as an error; a listener answers 413
	isRefused := bigErr != nil && strings.Contains(bigErr.Error(), "body size exceeds the given limit")
	if bigErr == nil {
		defer bigResponse.Body.Close()
		isRefused = bigResponse.StatusCode == http.StatusRequestEntityTooLarge
	}
	if !isRefused || wrongType.status != 415 || json.status != 200 || empty.status != 200 {
		t.Fatalf("big refused %v (%v), wrong type %d, json %d, empty %d", isRefused, bigErr, wrongType.status, json.status, empty.status)
	}
}

// Feature: Mini App 閘道
//
//	Scenario: 每個請求寫一行日誌：方法、路徑、狀態、來源位址；不含本文、通行證與 initData
//	  Given 登入後帶通行證請求一個路由
//	  When 讀日誌
//	  Then 有那一行（來源取 CF-Connecting-IP）；整份日誌沒有通行證與 initData 的 hash
//
// spectra-scenario: telegram-mini-app / Allowed route works with a token
func Test_Requests_AreLoggedWithoutSecrets(t *testing.T) {
	var buffer lockedBuffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buffer, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	instance := newFixture(t)
	data := initData(time.Now().Add(-time.Minute), ownerID)
	body, _ := json.Marshal(map[string]string{"init_data": data})
	granted := instance.do(t, http.MethodPost, "/mini/api/session", string(body), map[string]string{"CF-Connecting-IP": "198.51.100.200"})
	var decoded struct{ Token string }
	_ = json.Unmarshal([]byte(strings.ReplaceAll(granted.body, `"token"`, `"Token"`)), &decoded)

	instance.do(t, http.MethodGet, "/mini/api/todos?secret=query", "", map[string]string{"Authorization": "Bearer " + decoded.Token, "CF-Connecting-IP": "198.51.100.201"})

	logged := buffer.String()
	hash := strings.Split(strings.Split(data, "hash=")[1], "&")[0]
	if !strings.Contains(logged, "path=/mini/api/todos") || !strings.Contains(logged, "status=200") || !strings.Contains(logged, "ip=198.51.100.201") || !strings.Contains(logged, "method=GET") {
		t.Fatalf("log lacks the request line:\n%s", logged)
	}
	for _, secret := range []string{decoded.Token, hash, "secret=query", "init_data"} {
		if strings.Contains(logged, secret) {
			t.Fatalf("log carries %q:\n%s", secret, logged)
		}
	}
}

// Feature: Mini App 閘道
//
//	Scenario: 登入被拒時日誌記原因，不記 initData 原文與 hash
//	  Given 被竄改的 initData
//	  When 登入
//	  Then 日誌有「拒絕」與原因，沒有 hash
func Test_Session_RefusalIsLoggedWithTheReasonOnly(t *testing.T) {
	var buffer lockedBuffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buffer, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	instance := newFixture(t)
	data := initData(time.Now().Add(-10*time.Minute), ownerID)
	body, _ := json.Marshal(map[string]string{"init_data": data})

	instance.do(t, http.MethodPost, "/mini/api/session", string(body), map[string]string{"CF-Connecting-IP": "198.51.100.150"})

	hash := strings.Split(strings.Split(data, "hash=")[1], "&")[0]
	if logged := buffer.String(); !strings.Contains(logged, "auth_date") || strings.Contains(logged, hash) || strings.Contains(logged, "sig-1") {
		t.Fatalf("log:\n%s", logged)
	}
}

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

var _ = middleware.ErrorHandler
