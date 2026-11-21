package command_test

import (
	"strconv"
	"testing"
	"time"

	"telebrain/application/audit/command"
	"telebrain/application/audit/unit_test/fake"
)

// Feature: 稽核紀錄修剪
//
//	Scenario: 只保留最近 10000 筆（go-schedules: Audit log is bounded）
//	  Given 10005 行稽核紀錄
//	  When 修剪、再修剪一次
//	  Then 第一次刪掉最舊的 5 行並留下 10000 行（最舊的是 line 6）；第二次刪 0 行
func Test_TrimAuditLog_KeepsTheNewest10000(t *testing.T) {
	log := fake.NewLog()
	for line := 1; line <= command.MaxAuditLines+5; line++ {
		_ = log.Add(t.Context(), "line "+strconv.Itoa(line), time.Now())
	}
	trim := command.NewTrimAuditLog(log)

	first, firstErr := trim.Handle(t.Context())
	second, secondErr := trim.Handle(t.Context())

	left, _ := log.Recent(t.Context(), command.MaxAuditLines+100)
	if firstErr != nil || secondErr != nil || first != 5 || second != 0 || len(left) != command.MaxAuditLines || left[0] != "line 6" {
		t.Fatalf("removed %d then %d (%v %v), left %d starting %q", first, second, firstErr, secondErr, len(left), left[0])
	}
}
