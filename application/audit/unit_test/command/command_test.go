package command_test

import (
	"errors"
	"testing"
	"time"

	"telebrain/application/audit/command"
	"telebrain/application/audit/unit_test/fake"
)

// Feature: 稽核紀錄寫入
//
//	Scenario: 依序寫入文字；空白文字被拒；儲存層失敗回傳錯誤（go-task-close-topics: Project writable gate parity）
//	  Given 空的稽核紀錄
//	  When 寫入兩行、寫入空白、儲存層失敗時寫入
//	  Then 兩行依序留存，空白被拒且不留存，失敗時回傳原錯誤
func Test_AddAuditLog_Handle(t *testing.T) {
	log := fake.NewLog()
	handler := command.NewAddAuditLog(log, time.Now)

	firstErr := handler.Handle(t.Context(), "[大腦越權被拒] edit a.go")
	secondErr := handler.Handle(t.Context(), "second")
	blankErr := handler.Handle(t.Context(), "  ")
	lines, _ := log.Recent(t.Context(), 10)
	log.FailWith = errors.New("disk is gone")
	failure := handler.Handle(t.Context(), "third")

	if firstErr != nil || secondErr != nil || blankErr == nil || len(lines) != 2 || lines[0] != "[大腦越權被拒] edit a.go" || lines[1] != "second" {
		t.Fatalf("errors %v %v %v, lines %q", firstErr, secondErr, blankErr, lines)
	}
	if failure == nil || failure.Error() != "disk is gone" {
		t.Fatalf("failure = %v", failure)
	}
}
