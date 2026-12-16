package userclient_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"telebrain/application/userclient/command"
	"telebrain/application/userclient/query"
	"telebrain/application/userclient/unit_test/fake"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	controller "telebrain/controllers/userclient"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"

	"github.com/gofiber/fiber/v3"
)

const sessionPath = "data/telegram_user.session"

type fixture struct {
	app      *fiber.App
	settings *fake.Settings
	pending  *userclient.Pending
	hub      *userclient.Hub
	sessions *fake.Sessions
	login    *fake.Login
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		settings: &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: settingsdomain.NewFirstRunConfig()}},
		pending:  userclient.NewPending(),
		hub:      userclient.NewHub(),
		sessions: &fake.Sessions{},
		login:    &fake.Login{},
	}
	session := command.Session{Path: sessionPath, Settings: f.settings, UserClient: f.settings, Pending: f.pending}
	source := query.Source{SessionPath: sessionPath, Settings: f.settings, Sessions: f.sessions, Pending: f.pending, Hub: f.hub}
	ctrl := controller.NewController(
		query.NewGetStatus(source), query.NewListDialogs(source), query.NewSearchDialogs(source),
		command.NewStartLogin(session, func() userclient.Login { return f.login }), command.NewSubmitCode(session), command.NewSubmitPassword(session),
	)
	f.app = fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	f.app.Get("/settings/api/user-client/status", handler.ResponseHandler(ctrl.Status))
	f.app.Post("/settings/api/user-client/start", handler.BodyHandler(ctrl.Start))
	f.app.Post("/settings/api/user-client/code", handler.BodyHandler(ctrl.Code))
	f.app.Post("/settings/api/user-client/password", handler.BodyHandler(ctrl.Password))
	f.app.Get("/settings/api/inbox/recent-dialogs", handler.ResponseHandler(ctrl.RecentDialogs))
	f.app.Get("/settings/api/inbox/search-dialogs", handler.EmptyHandler(ctrl.SearchDialogs))
	return f
}

func (f *fixture) call(t *testing.T, method, path, body string) (int, map[string]any) {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := f.app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	decoded := map[string]any{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("body %q: %v", raw, err)
	}
	return response.StatusCode, decoded
}

const startBody = `{"api_id":12345,"api_hash":"hash-abc","phone":"+886900000000"}`

// Feature: 使用者帳號登入 API
//
//	Scenario: 送碼、驗證碼、2FA 三步的 JSON 與狀態碼與 Rust 一致（go-user-client: User-client login API parity）
//	  Given 需要 2FA 的假 MTProto
//	  When 依序 POST start、code、password
//	  Then 各回 {ok:true, step:need_code}、{ok:true, step:need_password}、{ok:true, step:authorized, connected:true}；中途 status 的 pending 為 in_progress，結束後為 null
func Test_Routes_LoginFlowWithPassword(t *testing.T) {
	f := newFixture(t)
	f.login.NeedPassword = true

	startStatus, started := f.call(t, http.MethodPost, "/settings/api/user-client/start", startBody)
	_, midway := f.call(t, http.MethodGet, "/settings/api/user-client/status", "")
	codeStatus, coded := f.call(t, http.MethodPost, "/settings/api/user-client/code", `{"code":"12345"}`)
	passwordStatus, done := f.call(t, http.MethodPost, "/settings/api/user-client/password", `{"password":"pw"}`)
	_, after := f.call(t, http.MethodGet, "/settings/api/user-client/status", "")

	if startStatus != 200 || started["ok"] != true || started["step"] != "need_code" {
		t.Fatalf("start %d %v", startStatus, started)
	}
	if codeStatus != 200 || coded["ok"] != true || coded["step"] != "need_password" {
		t.Fatalf("code %d %v", codeStatus, coded)
	}
	if passwordStatus != 200 || done["ok"] != true || done["step"] != "authorized" || done["connected"] != true {
		t.Fatalf("password %d %v", passwordStatus, done)
	}
	if midway["pending"] != "in_progress" || after["pending"] != nil {
		t.Fatalf("pending: midway %v, after %v", midway["pending"], after["pending"])
	}
}

// Feature: 使用者帳號登入 API
//
//	Scenario: 失敗的步驟回 400 與 {ok:false, error}；存檔失敗回 500；沒有進行中的登入回 400（go-user-client: User-client login API parity）
//	  Given 送碼失敗的 MTProto；驗證碼錯誤的 MTProto；收尾失敗的 MTProto；沒有進行中登入
//	  When 各自 POST
//	  Then 400／400／500／400，error 為對應文字
func Test_Routes_ErrorCodes(t *testing.T) {
	failing := newFixture(t)
	failing.login.RequestError = userclient.Failure("連線 Telegram 失敗：boom")
	startStatus, started := failing.call(t, http.MethodPost, "/settings/api/user-client/start", startBody)

	wrongCode := newFixture(t)
	wrongCode.login.CodeError = userclient.Failure(userclient.MessageInvalidCode)
	wrongCode.call(t, http.MethodPost, "/settings/api/user-client/start", startBody)
	codeStatus, coded := wrongCode.call(t, http.MethodPost, "/settings/api/user-client/code", `{"code":"0"}`)

	unfinished := newFixture(t)
	unfinished.login.FinishError = fake.ErrBoom
	unfinished.call(t, http.MethodPost, "/settings/api/user-client/start", startBody)
	finishStatus, finished := unfinished.call(t, http.MethodPost, "/settings/api/user-client/code", `{"code":"1"}`)

	idle := newFixture(t)
	idleStatus, idled := idle.call(t, http.MethodPost, "/settings/api/user-client/password", `{"password":"x"}`)

	if startStatus != 400 || started["ok"] != false || started["error"] != "連線 Telegram 失敗：boom" {
		t.Fatalf("start %d %v", startStatus, started)
	}
	if codeStatus != 400 || coded["ok"] != false || coded["error"] != userclient.MessageInvalidCode {
		t.Fatalf("code %d %v", codeStatus, coded)
	}
	if finishStatus != 500 || finished["ok"] != false || finished["error"] != "boom" {
		t.Fatalf("finish %d %v", finishStatus, finished)
	}
	if idleStatus != 400 || idled["ok"] != false || idled["error"] != userclient.MessageNoLogin {
		t.Fatalf("idle %d %v", idleStatus, idled)
	}
}

// Feature: 使用者帳號登入 API
//
//	Scenario: 狀態只含連線與健康欄位，不含 session 內容、路徑或 api_hash（go-user-client: User-client login API parity）
//	  Given 已設定並有有效 session、api_hash 為機密字串、收訊中有進度
//	  When GET status
//	  Then 欄位恰為 ok／connected／user_client_configured／credentials_stored／pending／receive_active／last_update_at／stall_reconnect_count；回應文字不含 api_hash 與 session 路徑
func Test_Status_FieldsAndNoSecrets(t *testing.T) {
	f := newFixture(t)
	config := settingsdomain.NewFirstRunConfig()
	config.Inbox.UserClientConfigured = true
	config.Inbox.UserClientAPIHash = "super-secret-hash"
	f.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}
	f.sessions.IsValid = true
	f.hub.SetReceiveActive(true)
	f.hub.NoteProgress(time.Date(2026, 8, 1, 1, 0, 0, 0, time.UTC))
	f.hub.NoteStallReconnect()

	request := httptest.NewRequest(http.MethodGet, "/settings/api/user-client/status", nil)
	response, err := f.app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}

	if len(decoded) != 8 || decoded["ok"] != true || decoded["connected"] != true || decoded["user_client_configured"] != true || decoded["credentials_stored"] != false || decoded["pending"] != nil ||
		decoded["receive_active"] != true || decoded["last_update_at"] != "2026-08-01T01:00:00+00:00" || decoded["stall_reconnect_count"] != float64(1) {
		t.Fatalf("status %s", raw)
	}
	if strings.Contains(string(raw), "super-secret-hash") || strings.Contains(string(raw), "session") {
		t.Fatalf("status leaks: %s", raw)
	}
}

// Feature: 使用者帳號狀態（測試 feed 模式）
//
//	Scenario: feed 取代 MTProto 時沒有 session 檔：狀態 connected 為假但 user_client_configured 與 receive_active 如實回報，最近對話清單為空（go-inbox-candidates: Digest and inbox API parity）
//	  Given 已設定、沒有有效 session、收訊任務在 feed 上運作中（hub 標示 receive_active、有進度），沒有對話快照
//	  When GET status 與 recent-dialogs
//	  Then connected 為假、user_client_configured 為真、receive_active 為真、last_update_at 有值；recent-dialogs 為 connected=false 與空陣列
func Test_Status_InFeedMode(t *testing.T) {
	f := newFixture(t)
	config := settingsdomain.NewFirstRunConfig()
	config.Inbox.UserClientConfigured = true
	f.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}
	f.sessions.IsValid = false
	f.hub.SetReceiveActive(true)
	f.hub.NoteProgress(time.Date(2026, 11, 22, 8, 0, 0, 0, time.UTC))

	_, status := f.call(t, http.MethodGet, "/settings/api/user-client/status", "")
	_, dialogs := f.call(t, http.MethodGet, "/settings/api/inbox/recent-dialogs", "")

	list, _ := dialogs["dialogs"].([]any)
	if status["connected"] != false || status["user_client_configured"] != true || status["receive_active"] != true || status["last_update_at"] != "2026-11-22T08:00:00+00:00" ||
		dialogs["connected"] != false || len(list) != 0 {
		t.Fatalf("status %v, dialogs %v", status, dialogs)
	}
}

// Feature: 使用者帳號狀態（session 失效）
//
//	Scenario: 登入旗標已被關掉但 api_id 與 api_hash 仍保存時，狀態回 credentials_stored 為真、connected 與 user_client_configured 為假，且不含 api_hash
//	  Given configured 為假、api_id 與 api_hash 已保存、沒有有效 session
//	  When GET status
//	  Then credentials_stored 為真、connected 為假、user_client_configured 為假；回應文字不含 api_hash
func Test_Status_CredentialsKeptAfterSessionLost(t *testing.T) {
	f := newFixture(t)
	config := settingsdomain.NewFirstRunConfig()
	apiID := int32(12345)
	config.Inbox.UserClientAPIID, config.Inbox.UserClientAPIHash = &apiID, "super-secret-hash"
	f.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}
	f.sessions.IsValid = false

	_, status := f.call(t, http.MethodGet, "/settings/api/user-client/status", "")

	raw, _ := json.Marshal(status)
	if status["credentials_stored"] != true || status["connected"] != false || status["user_client_configured"] != false || strings.Contains(string(raw), "super-secret-hash") {
		t.Fatalf("status %s", raw)
	}
}

// accountPager is the live connection of an account that has the given dialogs on one page, or fails with err.
type accountPager struct {
	userclient.Live
	dialogs []userclient.Dialog
	err     error
}

func (account *accountPager) DialogPage(context.Context, *userclient.DialogCursor, int) (userclient.DialogPage, error) {
	return userclient.DialogPage{Dialogs: account.dialogs}, account.err
}

// Feature: 搜尋對話 API
//
//	Scenario: 未連線回 connected=false 與空陣列；已連線回符合的對話；不合法的 q 回 400；flood wait 回 502 並寫出秒數（inbox-capture: Dialog search over the whole account）
//	  Given 有效或無效的 session、帳號有「舊同事群」「小美」，與一個會 flood wait 的帳號
//	  When GET search-dialogs?q=舊同事（未連線與已連線）、q 空白、q 過長、flood wait 時
//	  Then 未連線：200 connected=false 且 dialogs 為空陣列；已連線：只有「舊同事群」帶 chat_id、title、is_group；空白與過長：400 且 ok=false 有 error；flood wait：502 且 error 含 45 秒
func Test_SearchDialogs_Routes(t *testing.T) {
	f := newFixture(t)
	config := settingsdomain.NewFirstRunConfig()
	config.Inbox.UserClientConfigured = true
	f.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}
	title, other := "舊同事群", "小美"
	account := &accountPager{dialogs: []userclient.Dialog{{ChatID: -1000000000777, Title: &title, IsGroup: true}, {ChatID: 42, Title: &other}}}
	f.hub.SetLive(account)

	f.sessions.IsValid = false
	offlineStatus, offline := f.call(t, http.MethodGet, "/settings/api/inbox/search-dialogs?q=%E8%88%8A%E5%90%8C%E4%BA%8B", "")
	f.sessions.IsValid = true
	onlineStatus, online := f.call(t, http.MethodGet, "/settings/api/inbox/search-dialogs?q=%E8%88%8A%E5%90%8C%E4%BA%8B", "")
	blankStatus, blank := f.call(t, http.MethodGet, "/settings/api/inbox/search-dialogs?q=%20", "")
	longStatus, tooLong := f.call(t, http.MethodGet, "/settings/api/inbox/search-dialogs?q="+strings.Repeat("a", 101), "")
	f.hub.ClearDialogs()
	account.err = &userclient.FloodWaitError{Seconds: 45}
	floodStatus, flood := f.call(t, http.MethodGet, "/settings/api/inbox/search-dialogs?q=x", "")

	empty, isList := offline["dialogs"].([]any)
	if offlineStatus != 200 || offline["ok"] != true || offline["connected"] != false || !isList || len(empty) != 0 {
		t.Fatalf("not connected: %d %v", offlineStatus, offline)
	}
	found, _ := online["dialogs"].([]any)
	first, _ := found[0].(map[string]any)
	if onlineStatus != 200 || online["connected"] != true || len(found) != 1 || first["chat_id"] != float64(-1000000000777) || first["title"] != "舊同事群" || first["is_group"] != true {
		t.Fatalf("connected: %d %v", onlineStatus, online)
	}
	for name, got := range map[string]struct {
		status int
		body   map[string]any
	}{"blank": {blankStatus, blank}, "too long": {longStatus, tooLong}} {
		if got.status != 400 || got.body["ok"] != false || got.body["error"] == "" || got.body["error"] == nil {
			t.Fatalf("%s: %d %v", name, got.status, got.body)
		}
	}
	if message, _ := flood["error"].(string); floodStatus != 502 || flood["ok"] != false || !strings.Contains(message, "45 秒") {
		t.Fatalf("flood wait: %d %v", floodStatus, flood)
	}
}

// Feature: 最近對話 API
//
//	Scenario: 已連線時列出對話，未連線時回空清單與 connected=false（go-user-client: Recent dialogs are listed）
//	  Given 收訊任務列出的兩筆對話；有效／無效的 session
//	  When GET recent-dialogs
//	  Then 有效 session：connected=true 與兩筆 {chat_id,title,is_group}（title 可為 null）；無效 session：connected=false、dialogs 為空陣列
func Test_RecentDialogs_ConnectedAndNot(t *testing.T) {
	f := newFixture(t)
	config := settingsdomain.NewFirstRunConfig()
	config.Inbox.UserClientConfigured = true
	f.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}
	title := "工作群"
	f.hub.SetDialogs([]userclient.Dialog{{ChatID: -1000000000777, Title: &title, IsGroup: true}, {ChatID: 777}})

	f.sessions.IsValid = false
	_, disconnected := f.call(t, http.MethodGet, "/settings/api/inbox/recent-dialogs", "")
	f.sessions.IsValid = true
	_, connected := f.call(t, http.MethodGet, "/settings/api/inbox/recent-dialogs", "")

	empty, isList := disconnected["dialogs"].([]any)
	if disconnected["ok"] != true || disconnected["connected"] != false || !isList || len(empty) != 0 {
		t.Fatalf("not connected: %v", disconnected)
	}
	dialogs, _ := connected["dialogs"].([]any)
	first, _ := dialogs[0].(map[string]any)
	second, _ := dialogs[1].(map[string]any)
	if connected["ok"] != true || connected["connected"] != true || len(dialogs) != 2 ||
		first["chat_id"] != float64(-1000000000777) || first["title"] != "工作群" || first["is_group"] != true ||
		second["chat_id"] != float64(777) || second["title"] != nil || second["is_group"] != false {
		t.Fatalf("connected: %v", connected)
	}
}
