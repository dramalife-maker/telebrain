package schedule_test

import (
	"net/http"
	"testing"
)

// Feature: 控制台排程 API
//
//	Scenario: 編輯時把排程改到允許清單外的聊天被拒絕且資料不變，改到允許的聊天則生效（go-schedule-chat-guard: Schedule target changes respect the allow-list）
//	  Given 建立在聊天 1001 的排程，允許清單為 1001 與 2002
//	  When PUT 把 chat_id 改成 3003、再改成 2002
//	  Then 第一次回 400「chat_id 不在允許清單內」，排程仍在 1001 且標題沒變；第二次回 200，排程改到 2002
func Test_Controller_Update_TargetOutsideTheAllowlist_IsRejected(t *testing.T) {
	h := newHarness(t)
	h.settings.Value.AllowedChats = []int64{1001, 2002}
	h.send(t, http.MethodPost, "/api/schedules", staticBody)

	rejectedStatus, rejectedBody := h.send(t, http.MethodPut, "/api/schedules/1", `{"title":"改名","prompt":"記得喝水","sphere":"personal","chat_id":"3003"}`)
	untouched, _ := h.repository.Get(t.Context(), 1)
	allowedStatus, _ := h.send(t, http.MethodPut, "/api/schedules/1", `{"title":"改名","prompt":"記得喝水","sphere":"personal","chat_id":"2002"}`)
	moved, _ := h.repository.Get(t.Context(), 1)

	if rejectedStatus != http.StatusBadRequest || rejectedBody != `{"ok":false,"error":"chat_id 不在允許清單內"}` || untouched.ChatID != 1001 || untouched.Title != "喝水" {
		t.Fatalf("rejected: %d %s, stored %+v", rejectedStatus, rejectedBody, untouched)
	}
	if allowedStatus != http.StatusOK || moved.ChatID != 2002 || moved.Title != "改名" {
		t.Fatalf("allowed: %d, stored %+v", allowedStatus, moved)
	}
}
