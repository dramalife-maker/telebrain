package selfupdate_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	selfupdatectrl "telebrain/controllers/selfupdate"
	"telebrain/services/desktop/selfupdate"

	"github.com/gofiber/fiber/v3"
)

// updates records the actions asked for and answers failure to every one of them.
type updates struct {
	failure error
	calls   []string
}

func (fake *updates) Status(context.Context) selfupdate.Status {
	return selfupdate.Status{Current: "0.16.0", Latest: "0.16.1", Notes: "<b>x</b>", State: selfupdate.StateAvailable, AutoCheck: true}
}
func (fake *updates) record(call string) error {
	fake.calls = append(fake.calls, call)
	return fake.failure
}
func (fake *updates) Check(context.Context) error   { return fake.record("check") }
func (fake *updates) Download() error               { return fake.record("download") }
func (fake *updates) Restart(context.Context) error { return fake.record("restart") }
func (fake *updates) Skip(_ context.Context, version string) error {
	return fake.record("skip " + version)
}
func (fake *updates) SetAutoCheck(_ context.Context, isOn bool) error {
	if isOn {
		return fake.record("auto on")
	}
	return fake.record("auto off")
}

// serve answers one request on the routes as the console registers them, behind the same-origin guard.
func serve(t *testing.T, fake *updates, method, path, body, origin string) (int, string) {
	t.Helper()
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	controller := selfupdatectrl.NewController(fake)
	group := app.Group("/settings/api", middleware.SameOrigin)
	group.Get("/update", handler.ResponseHandler(controller.Get))
	group.Post("/update/check", handler.EmptyHandler(controller.Check))
	group.Post("/update/download", handler.EmptyHandler(controller.Download))
	group.Post("/update/restart", handler.EmptyHandler(controller.Restart))
	group.Post("/update/skip", handler.BodyHandler(controller.Skip))
	group.Put("/update/auto-check", handler.BodyHandler(controller.AutoCheck))
	request := httptest.NewRequest(method, "http://127.0.0.1:8765"+path, strings.NewReader(body))
	request.Host = "127.0.0.1:8765"
	request.Header.Set("Content-Type", "application/json")
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content)
}

// Feature: 更新 API
//
//	Scenario: 各端點呼叫對應的動作並回目前狀態（desktop-self-update: Update API is local-only）
//	  Given 有新版
//	  When 讀狀態、檢查、下載、重新啟動、略過、開關自動檢查
//	  Then 都是 200 帶狀態；動作依序被呼叫
func Test_Controller_Actions(t *testing.T) {
	fake := &updates{}
	for _, call := range []struct{ method, path, body string }{
		{http.MethodGet, "/settings/api/update", ""},
		{http.MethodPost, "/settings/api/update/check", ""},
		{http.MethodPost, "/settings/api/update/download", ""},
		{http.MethodPost, "/settings/api/update/restart", ""},
		{http.MethodPost, "/settings/api/update/skip", `{"version":"0.16.1"}`},
		{http.MethodPut, "/settings/api/update/auto-check", `{"enabled":false}`},
	} {
		status, body := serve(t, fake, call.method, call.path, call.body, "http://127.0.0.1:8765")
		if status != http.StatusOK || !strings.Contains(body, `"latest":"0.16.1"`) || !strings.Contains(body, `"state":"available"`) || !strings.Contains(body, `"autoCheck":true`) {
			t.Errorf("%s: %d %s", call.path, status, body)
		}
	}
	if got := strings.Join(fake.calls, ","); got != "check,download,restart,skip 0.16.1,auto off" {
		t.Fatalf("calls %q", got)
	}
}

// Feature: 更新 API
//
//	Scenario: 拒絕的動作回 409 與代碼；檢查本身失敗仍回狀態（desktop-self-update: Restart refused while work is running）
//	  Given 各種拒絕
//	  When 呼叫
//	  Then update_busy 帶哪類工作、update_state、update_disabled；啟動 helper 失敗是 500 helper_failed；檢查的網路錯誤是 200
func Test_Controller_Refusals(t *testing.T) {
	for name, test := range map[string]struct {
		failure error
		path    string
		status  int
		want    []string
	}{
		"busy":          {&selfupdate.BusyError{Work: "對話"}, "/settings/api/update/restart", 409, []string{`"code":"update_busy"`, `"detail":"對話"`}},
		"state":         {selfupdate.ErrState, "/settings/api/update/download", 409, []string{`"code":"update_state"`}},
		"disabled":      {selfupdate.ErrDisabled, "/settings/api/update/check", 409, []string{`"code":"update_disabled"`}},
		"helper":        {errors.New("spawn"), "/settings/api/update/restart", 500, []string{`"code":"helper_failed"`}},
		"backup":        {selfupdate.ErrBackup, "/settings/api/update/restart", 409, []string{`"code":"update_backup_failed"`}},
		"check offline": {errors.New("offline"), "/settings/api/update/check", 200, []string{`"state":"available"`}},
	} {
		status, body := serve(t, &updates{failure: test.failure}, http.MethodPost, test.path, "", "")
		if status != test.status {
			t.Errorf("%s: %d %s", name, status, body)
		}
		for _, want := range test.want {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s: %s", name, want, body)
			}
		}
	}
}

// Feature: 更新 API
//
//	Scenario: 缺欄位的請求被拒、不呼叫動作（desktop-self-update: Update API is local-only）
//	  Given 沒有 version 的略過、沒有 enabled 的開關
//	  When 呼叫
//	  Then 400
func Test_Controller_MissingFields(t *testing.T) {
	fake := &updates{}

	skip, _ := serve(t, fake, http.MethodPost, "/settings/api/update/skip", `{}`, "")
	auto, _ := serve(t, fake, http.MethodPut, "/settings/api/update/auto-check", `{}`, "")

	if skip != 400 || auto != 400 || len(fake.calls) != 0 {
		t.Fatalf("skip %d, auto %d, calls %v", skip, auto, fake.calls)
	}
}

// Feature: 更新 API
//
//	Scenario: 別的來源的請求被拒、不執行任何動作（desktop-self-update: Update API is local-only）
//	  Given 帶別站 Origin 的請求
//	  When 重新啟動
//	  Then 403，沒有呼叫動作
//
// spectra-scenario: desktop-self-update / Cross-origin request refused
func Test_Controller_CrossOriginRefused(t *testing.T) {
	fake := &updates{}

	status, _ := serve(t, fake, http.MethodPost, "/settings/api/update/restart", "", "http://evil.example")

	if status != http.StatusForbidden || len(fake.calls) != 0 {
		t.Fatalf("status %d, calls %v", status, fake.calls)
	}
}
