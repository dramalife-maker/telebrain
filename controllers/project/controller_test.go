package project_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"telebrain/application/project/command"
	"telebrain/application/project/query"
	"telebrain/application/project/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	projectctrl "telebrain/controllers/project"

	"github.com/gofiber/fiber/v3"
)

func newApp() (*fiber.App, *todofake.Publisher, *fake.Projects) {
	repository, publisher := fake.NewProjects(), &todofake.Publisher{}
	controller := projectctrl.NewController(
		query.NewListProjects(repository),
		command.NewCreateProject(repository, publisher, time.Now),
		command.NewUpdateProject(repository, publisher),
		command.NewDeleteProject(repository, publisher),
	)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/projects", handler.ResponseHandler(controller.List))
	app.Post("/api/projects", handler.BodyHandler(controller.Create, handler.WithUnmarshalMessage("請求無法解析")))
	app.Put("/api/projects/:id", handler.BodyHandler(controller.Update, handler.WithUnmarshalMessage("請求無法解析")))
	app.Delete("/api/projects/:id", handler.ResponseHandler(controller.Delete))
	return app, publisher, repository
}

func send(t *testing.T, app *fiber.App, method, path, body string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content)
}

func jsonString(value string) string { return `"` + strings.ReplaceAll(value, `\`, `\\`) + `"` }

// Feature: 控制台專案 API
//
//	Scenario: 新增、列出、更新、刪除，JSON 欄位與 Rust 版一致（go-project-system-prompt: Project API parity）
//	  Given 空的專案庫與一個存在的目錄
//	  When 新增（未給 writable/enabled）、列出、以全部欄位更新、再列出、刪除、再列出
//	  Then 新增回 {ok,id}；預設唯讀且啟用、aliases 為 []、沒有 system_prompt 欄位（送了也不收）；更新後欄位改變；刪除後列表為空；每次寫入發布 projects
func Test_Controller_ProjectLifecycle(t *testing.T) {
	app, publisher, _ := newApp()
	directory := t.TempDir()
	path := jsonString(directory)

	createStatus, createBody := send(t, app, http.MethodPost, "/api/projects", `{"name":" alpha ","path":`+path+`}`)
	_, firstList := send(t, app, http.MethodGet, "/api/projects", "")
	updateStatus, updateBody := send(t, app, http.MethodPut, "/api/projects/1",
		`{"name":"alpha2","path":`+path+`,"writable":true,"enabled":false,"description":"說明","aliases":["a"],"system_prompt":"  先讀 README  "}`)
	_, secondList := send(t, app, http.MethodGet, "/api/projects", "")
	deleteStatus, deleteBody := send(t, app, http.MethodDelete, "/api/projects/1", "")
	_, lastList := send(t, app, http.MethodGet, "/api/projects", "")

	if createStatus != http.StatusOK || createBody != `{"ok":true,"id":1}` {
		t.Fatalf("create: %d %s", createStatus, createBody)
	}
	if !strings.Contains(firstList, `"name":"alpha"`) || !strings.Contains(firstList, `"aliases":[]`) ||
		!strings.Contains(firstList, `"writable":false`) || !strings.Contains(firstList, `"enabled":true`) ||
		strings.Contains(firstList, `system_prompt`) || !strings.HasPrefix(firstList, `{"ok":true,"projects":[{"id":1,`) {
		t.Fatalf("first list = %s", firstList)
	}
	if updateStatus != http.StatusOK || updateBody != `{"ok":true}` {
		t.Fatalf("update: %d %s", updateStatus, updateBody)
	}
	if !strings.Contains(secondList, `"name":"alpha2"`) || !strings.Contains(secondList, `"aliases":["a"]`) || !strings.Contains(secondList, `"writable":true`) ||
		!strings.Contains(secondList, `"enabled":false`) || !strings.Contains(secondList, `"description":"說明"`) || strings.Contains(secondList, `system_prompt`) {
		t.Fatalf("second list = %s", secondList)
	}
	if deleteStatus != http.StatusOK || deleteBody != `{"ok":true}` || lastList != `{"ok":true,"projects":[]}` || len(publisher.Topics()) != 3 {
		t.Fatalf("delete: %d %s, list %s, topics %v", deleteStatus, deleteBody, lastList, publisher.Topics())
	}
}

// Feature: 控制台專案 API
//
//	Scenario: 寫入被拒時的狀態碼與文字（go-project-system-prompt: Project API parity）
//	  Given 專案 alpha 已存在
//	  When 新增空名稱、不存在的路徑、重複名稱、無法解析的內文，更新與刪除不存在的 id，id 不是整數
//	  Then 驗證失敗回 400 與 {ok:false,error}；不存在的 id 回 404「找不到專案 P-99。」；id 非整數回 400
func Test_Controller_ProjectWrites_Reject_Table(t *testing.T) {
	directory := t.TempDir()
	path := jsonString(directory)
	missingPath := jsonString(directory + "/nope")
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantError  string
	}{
		{name: "blank name", method: http.MethodPost, path: "/api/projects", body: `{"name":" ","path":` + path + `}`, wantStatus: 400, wantError: "name 不能是空的。"},
		{name: "path missing", method: http.MethodPost, path: "/api/projects", body: `{"name":"b","path":` + missingPath + `}`, wantStatus: 400, wantError: " 不是一個存在的目錄。"},
		{name: "duplicate", method: http.MethodPost, path: "/api/projects", body: `{"name":"ALPHA","path":` + path + `}`, wantStatus: 400, wantError: `已經有一個專案叫 \"ALPHA\" 了。`},
		{name: "unparsable", method: http.MethodPost, path: "/api/projects", body: `{`, wantStatus: 400, wantError: "請求無法解析"},
		{name: "update unknown", method: http.MethodPut, path: "/api/projects/99", body: `{"name":"x","path":` + path + `}`, wantStatus: 404, wantError: "找不到專案 P-99。"},
		{name: "delete unknown", method: http.MethodDelete, path: "/api/projects/99", wantStatus: 404, wantError: "找不到專案 P-99。"},
		{name: "id must be an integer", method: http.MethodDelete, path: "/api/projects/abc", wantStatus: 400},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			app, publisher, _ := newApp()
			if status, _ := send(t, app, http.MethodPost, "/api/projects", `{"name":"alpha","path":`+path+`}`); status != http.StatusOK {
				t.Fatalf("seed status = %d", status)
			}
			seeded := len(publisher.Topics())

			status, body := send(t, app, testCase.method, testCase.path, testCase.body)

			if status != testCase.wantStatus || !strings.HasPrefix(body, `{"ok":false,"error":"`) || !strings.Contains(body, testCase.wantError) || len(publisher.Topics()) != seeded {
				t.Fatalf("status = %d body = %s", status, body)
			}
		})
	}
}

// Feature: 控制台專案 API
//
//	Scenario: 儲存層失敗時寫入回 400 與失敗文字，列出回 500「列出專案失敗」（go-project-system-prompt: Project API parity）
//	  Given 儲存層每次呼叫都失敗
//	  When 新增、更新、刪除與列出專案
//	  Then 新增、更新、刪除回 400 且 error 含失敗文字；列出回 500 且 error 為「列出專案失敗」
func Test_Controller_StoreFailure_Table(t *testing.T) {
	path := jsonString(t.TempDir())
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantError  string
	}{
		{name: "create", method: http.MethodPost, path: "/api/projects", body: `{"name":"a","path":` + path + `}`, wantStatus: 400, wantError: "disk is gone"},
		{name: "update", method: http.MethodPut, path: "/api/projects/1", body: `{"name":"a","path":` + path + `}`, wantStatus: 400, wantError: "disk is gone"},
		{name: "delete", method: http.MethodDelete, path: "/api/projects/1", wantStatus: 400, wantError: "disk is gone"},
		{name: "list", method: http.MethodGet, path: "/api/projects", wantStatus: 500, wantError: "列出專案失敗"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			app, publisher, repository := newApp()
			repository.FailWith = errors.New("disk is gone")

			status, body := send(t, app, testCase.method, testCase.path, testCase.body)

			if status != testCase.wantStatus || !strings.HasPrefix(body, `{"ok":false,"error":"`) || !strings.Contains(body, testCase.wantError) || len(publisher.Topics()) != 0 {
				t.Fatalf("status = %d body = %s", status, body)
			}
		})
	}
}
