package todotype_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	todofake "telebrain/application/todo/unit_test/fake"
	todotypecommand "telebrain/application/todotype/command"
	todotypequery "telebrain/application/todotype/query"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	todotypectrl "telebrain/controllers/todotype"

	"github.com/gofiber/fiber/v3"
)

// Feature: 控制台待辦類型 API
//
//	Scenario: 儲存層失敗時回固定的 Rust 版訊息，內部錯誤文字不進回應（go-gate-parity-fixes: API errors do not expose internal error text）
//	  Given 一個已存在的類型，儲存層之後的寫入都失敗並帶內部文字「disk is gone」
//	  When 新增、更新與刪除類型
//	  Then 都回 500 與「新增待辦類型失敗」「更新待辦類型失敗」「刪除待辦類型失敗」，回應不含「disk」
func Test_Controller_StoreFailure_ShowsFixedMessage_Table(t *testing.T) {
	tests := []struct {
		name      string
		method    string
		path      string
		body      string
		wantError string
	}{
		{name: "create", method: http.MethodPost, path: "/api/todo-types", body: `{"name":"新的"}`, wantError: "新增待辦類型失敗"},
		{name: "update", method: http.MethodPatch, path: "/api/todo-types/1", body: `{"name":"改名"}`, wantError: "更新待辦類型失敗"},
		{name: "delete", method: http.MethodDelete, path: "/api/todo-types/1", wantError: "刪除待辦類型失敗"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			store, publisher := todofake.NewTypeStore(), &todofake.Publisher{}
			controller := todotypectrl.NewController(
				todotypequery.NewListTodoTypes(store),
				todotypecommand.NewCreateTodoType(store, publisher),
				todotypecommand.NewUpdateTodoType(store, publisher),
				todotypecommand.NewDeleteTodoType(store, publisher, time.Now),
				nil,
			)
			app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
			app.Post("/api/todo-types", handler.BodyHandler(controller.Create, handler.WithUnmarshalMessage("請求無法解析")))
			app.Patch("/api/todo-types/:id", handler.BodyHandler(controller.Update, handler.WithUnmarshalMessage("請求無法解析")))
			app.Delete("/api/todo-types/:id", handler.ResponseHandler(controller.Delete))
			if status, _ := send(t, app, http.MethodPost, "/api/todo-types", `{"name":"工作"}`); status != http.StatusCreated {
				t.Fatalf("seed status = %d", status)
			}
			store.FailWith = errors.New("disk is gone")

			status, body := send(t, app, testCase.method, testCase.path, testCase.body)

			if status != http.StatusInternalServerError || body != `{"ok":false,"error":"`+testCase.wantError+`"}` || strings.Contains(body, "disk") {
				t.Fatalf("status = %d body = %s", status, body)
			}
		})
	}
}
