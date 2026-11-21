package permission_test

import (
	"testing"

	"telebrain/domain/permission"
)

// Feature: 工具種類對應動作
//
//	Scenario: agent 回報的工具種類（不分大小寫）對應到讀取、寫入或執行指令，未知種類視為寫入（go-task-close-topics: Project writable gate parity）
//	  Given agent 可能回報的各種 kind
//	  When 轉成動作
//	  Then read／search／fetch／think 是讀取；execute 是執行指令；edit／delete／move 與其他（含 other 與空字串）是寫入
func Test_ActionOf_Table(t *testing.T) {
	tests := map[string]permission.Action{
		"read": permission.Read, "search": permission.Read, "fetch": permission.Read, "think": permission.Read,
		"execute": permission.Execute, "EXECUTE": permission.Execute,
		"edit": permission.Write, "delete": permission.Write, "move": permission.Write, "EDIT": permission.Write,
		"other": permission.Write, "": permission.Write, "switch_mode": permission.Write,
	}
	for kind, want := range tests {
		if got := permission.ActionOf(kind); got != want {
			t.Fatalf("ActionOf(%q) = %v, want %v", kind, got, want)
		}
	}
}

// Feature: 專案權限決策
//
//	Scenario: 唯讀專案只拒絕寫入，可寫專案全部放行，讀取一律放行（go-task-close-topics: Project writable gate parity）
//	  Given 唯讀與可寫的專案與讀取、寫入、執行三種動作
//	  When 決策
//	  Then 唯讀專案：讀取與執行允許、寫入拒絕；可寫專案：三者都允許
func Test_Allows_Table(t *testing.T) {
	tests := []struct {
		name     string
		action   permission.Action
		writable bool
		want     bool
	}{
		{name: "read on read-only", action: permission.Read, writable: false, want: true},
		{name: "execute on read-only", action: permission.Execute, writable: false, want: true},
		{name: "write on read-only", action: permission.Write, writable: false, want: false},
		{name: "read on writable", action: permission.Read, writable: true, want: true},
		{name: "execute on writable", action: permission.Execute, writable: true, want: true},
		{name: "write on writable", action: permission.Write, writable: true, want: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := permission.Allows(testCase.action, testCase.writable); got != testCase.want {
				t.Fatalf("Allows = %v, want %v", got, testCase.want)
			}
		})
	}
}

// Feature: 排程觸發的權限決策
//
//	Scenario: 排程觸發時唯讀專案不能寫入也不能執行指令，聊天觸發時唯讀專案可以執行指令；讀取與可寫專案不受觸發影響（go-schedules: Scheduler execution parity）
//	  Given 聊天與排程兩種觸發、唯讀與可寫專案、讀取寫入執行三種動作
//	  When 決策
//	  Then 讀取一律允許；可寫專案一律允許；唯讀專案寫入一律拒絕；唯讀專案執行指令聊天允許、排程拒絕
func Test_Permits_Table(t *testing.T) {
	tests := []struct {
		trigger  permission.Trigger
		action   permission.Action
		writable bool
		want     bool
	}{
		{permission.Chat, permission.Read, false, true}, {permission.Schedule, permission.Read, false, true},
		{permission.Chat, permission.Write, false, false}, {permission.Schedule, permission.Write, false, false},
		{permission.Chat, permission.Execute, false, true}, {permission.Schedule, permission.Execute, false, false},
		{permission.Chat, permission.Read, true, true}, {permission.Schedule, permission.Read, true, true},
		{permission.Chat, permission.Write, true, true}, {permission.Schedule, permission.Write, true, true},
		{permission.Chat, permission.Execute, true, true}, {permission.Schedule, permission.Execute, true, true},
	}
	for _, testCase := range tests {
		if got := permission.Permits(testCase.trigger, testCase.action, testCase.writable); got != testCase.want {
			t.Errorf("Permits(trigger %d, action %d, writable %v) = %v, want %v", testCase.trigger, testCase.action, testCase.writable, got, testCase.want)
		}
	}
}
