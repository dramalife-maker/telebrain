package todotype_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	settingsquery "telebrain/application/settings/query"
	"telebrain/application/todo/unit_test/fake"
	todotypecommand "telebrain/application/todotype/command"
	todotypequery "telebrain/application/todotype/query"
	userclientfake "telebrain/application/userclient/unit_test/fake"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	todotypectrl "telebrain/controllers/todotype"
	settingsdomain "telebrain/domain/settings"

	"github.com/gofiber/fiber/v3"
)

// Feature: 助理顯示名稱
//
//	Scenario: 回給控制台的欄位錯誤用顯示名稱（assistant-display-name: Operator-facing text uses the display name）
//	  Given 顯示名稱「小美」
//	  When 存超過 1000 字的類型說明
//	  Then 回「給小美的說明不可超過 1000 字」
func Test_Controller_DisplayName_InTheInstructionError(t *testing.T) {
	config := settingsdomain.NewFirstRunConfig()
	config.Brain.DisplayName = "小美"
	settings := &userclientfake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}}
	store, publisher := fake.NewTypeStore(), &fake.Publisher{}
	controller := todotypectrl.NewController(
		todotypequery.NewListTodoTypes(store),
		todotypecommand.NewCreateTodoType(store, publisher),
		todotypecommand.NewUpdateTodoType(store, publisher),
		todotypecommand.NewDeleteTodoType(store, publisher, time.Now),
		settingsquery.NewGetAssistantName(settings),
	)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Patch("/api/todo-types/:id", handler.BodyHandler(controller.Update, handler.WithUnmarshalMessage("請求無法解析")))

	status, body := send(t, app, http.MethodPatch, "/api/todo-types/1", `{"ai_instruction":"`+strings.Repeat("字", 1001)+`"}`)

	if status != http.StatusBadRequest || body != `{"ok":false,"error":"給小美的說明不可超過 1000 字"}` {
		t.Fatalf("%d %s", status, body)
	}
}
