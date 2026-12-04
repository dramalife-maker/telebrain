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
