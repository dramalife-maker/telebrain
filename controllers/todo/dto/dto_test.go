package dto_test

import (
	"testing"
	"time"

	"telebrain/controllers/todo/dto"
	"telebrain/domain/todo"
)

// Feature: 控制台待辦輸出
//
//	Scenario: 完成時間輸出成台灣時間加 +08:00（go-time-model: Taiwan time only）
//	  Given 一筆完成於 UTC 2026-11-21 02:44 的待辦與一筆未完成的待辦
//	  When 轉成 API 的待辦
//	  Then completed_at 是 2026-11-21 10:44:00+08:00；未完成的是 nil
func Test_NewTodo_CompletedAt_TaiwanOffset(t *testing.T) {
	completed := time.Date(2026, 11, 21, 2, 44, 0, 0, time.UTC)

	done := dto.NewTodo(todo.Todo{ID: 1, Status: "done", CompletedAt: &completed})
	open := dto.NewTodo(todo.Todo{ID: 2, Status: "open"})

	if done.CompletedAt == nil || *done.CompletedAt != "2026-11-21 10:44:00+08:00" || open.CompletedAt != nil {
		t.Fatalf("done = %v, open = %v", done.CompletedAt, open.CompletedAt)
	}
}
