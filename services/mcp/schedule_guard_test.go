package mcp

import (
	"strings"
	"testing"
)

// Feature: MCP 排程工具
//
//	Scenario: schedule_edit 改到允許清單外的聊天被拒絕且排程不變；同一聊天改 thread 照常（go-schedule-chat-guard: Schedule target changes respect the allow-list）
//	  Given 建立在聊天 1001 的排程，允許清單只有 1001
//	  When schedule_edit 把 chat_id 改成 3003、再只改 thread 為 77
//	  Then 第一次回「錯誤：chat_id 不在允許清單內」，排程仍在 1001；第二次成功，thread 為 77
func Test_ScheduleTools_Edit_TargetOutsideTheAllowlist_IsRejected(t *testing.T) {
	fixture := newScheduleFixture(nil)
	fixture.tools.Add(t.Context(), staticArguments())

	rejected := fixture.tools.Edit(t.Context(), ScheduleEditArguments{ScheduleID: 1, ChatID: ptrID("3003")})
	untouched, _ := fixture.repository.Get(t.Context(), 1)
	moved := fixture.tools.Edit(t.Context(), ScheduleEditArguments{ScheduleID: 1, ThreadID: ptrID("77")})
	stored, _ := fixture.repository.Get(t.Context(), 1)

	if rejected != "錯誤：chat_id 不在允許清單內" || untouched.ChatID != 1001 {
		t.Fatalf("rejected %q, stored %+v", rejected, untouched)
	}
	if !strings.HasPrefix(moved, "排程 S-1 已更新。") || stored.ThreadID == nil || *stored.ThreadID != 77 {
		t.Fatalf("moved %q, stored %+v", moved, stored)
	}
}

// Feature: MCP 排程工具
//
//	Scenario: schedule_add 建立到允許清單外的聊天被拒絕且沒有寫入，主場聊天可以建立（go-schedule-add-guard: Brain-created schedules respect the allow-list）
//	  Given 允許清單只有聊天 1001
//	  When schedule_add 建立到聊天 3003、再建立到聊天 1001
//	  Then 第一次回「錯誤：chat_id 不在允許清單內」且沒有排程；第二次成功並存下
func Test_ScheduleTools_Add_RespectsTheAllowlist(t *testing.T) {
	fixture := newScheduleFixture(nil)
	outside := staticArguments()
	outside.ChatID = "3003"

	rejected := fixture.tools.Add(t.Context(), outside)
	stored, _ := fixture.repository.List(t.Context())
	accepted := fixture.tools.Add(t.Context(), staticArguments())
	afterAccepted, _ := fixture.repository.List(t.Context())

	if rejected != "錯誤：chat_id 不在允許清單內" || len(stored) != 0 {
		t.Fatalf("rejected %q, stored %d", rejected, len(stored))
	}
	if !strings.HasPrefix(accepted, "已建立排程 S-1") || len(afterAccepted) != 1 || afterAccepted[0].ChatID != 1001 {
		t.Fatalf("accepted %q, stored %+v", accepted, afterAccepted)
	}
}
