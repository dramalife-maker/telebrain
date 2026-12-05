package memory_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"telebrain/domain/memory"
)

// Feature: 控制台記憶 API
//
//	Scenario: 儲存層失敗時回固定的 Rust 版訊息，內部錯誤文字不進回應（go-gate-parity-fixes: API errors do not expose internal error text）
//	  Given 一筆已存在的記憶，儲存層之後每次呼叫都失敗並帶內部文字「disk is gone」
//	  When 列出、新增、更新與刪除記憶
//	  Then 都回 500 與固定訊息（列出記憶失敗、新增記憶失敗、更新記憶失敗、刪除記憶失敗），回應不含「disk」
func Test_Controller_StoreFailure_ShowsFixedMessage_Table(t *testing.T) {
	tests := []struct {
		name      string
		method    string
		path      string
		body      string
		wantError string
	}{
		{name: "list", method: http.MethodGet, path: "/api/memories", wantError: "列出記憶失敗"},
		{name: "create", method: http.MethodPost, path: "/api/memories", body: `{"content":"x"}`, wantError: "新增記憶失敗"},
		{name: "update", method: http.MethodPut, path: "/api/memories/1", body: `{"content":"y"}`, wantError: "更新記憶失敗"},
		{name: "delete", method: http.MethodDelete, path: "/api/memories/1", wantError: "刪除記憶失敗"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			app, repository, _ := newApp(t)
			if _, err := repository.Insert(context.Background(), memory.Memory{Content: "舊的", Scope: memory.Scope{}}, time.Now()); err != nil {
				t.Fatal(err)
			}
			repository.FailWith = errors.New("disk is gone")
			repository.FailReads = errors.New("disk is gone")

			status, body := send(t, app, testCase.method, testCase.path, testCase.body)

			if status != http.StatusInternalServerError || body != `{"ok":false,"error":"`+testCase.wantError+`"}` || strings.Contains(body, "disk") {
				t.Fatalf("status = %d body = %s", status, body)
			}
		})
	}
}
