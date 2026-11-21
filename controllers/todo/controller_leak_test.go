package todo_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

// Feature: 控制台待辦 API
//
//	Scenario: 儲存層寫入失敗時回固定的 Rust 版訊息，內部錯誤文字不進回應（go-gate-parity-fixes: API errors do not expose internal error text）
//	  Given 儲存層的寫入都失敗並帶內部文字「disk is gone」
//	  When 新增待辦
//	  Then 回 500 與「寫入待辦失敗」，回應不含「disk」
func Test_Controller_Create_StoreFailure_ShowsFixedMessage(t *testing.T) {
	app, todos := newApp(t)
	todos.FailWith = errors.New("disk is gone")

	status, body := send(t, app, http.MethodPost, "/api/todos", `{"title":"買牛奶"}`)

	if status != http.StatusInternalServerError || body != `{"ok":false,"error":"寫入待辦失敗"}` || strings.Contains(body, "disk") {
		t.Fatalf("status = %d body = %s", status, body)
	}
}
