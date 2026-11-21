package repository

import (
	"context"
	"io"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"

	"pkg/rdbms"
)

// Feature: 稽核紀錄修剪
//
//	Scenario: 只保留最新的 N 筆，少於 N 筆時什麼都不刪，id 有缺口也照最新的算（go-schedules: Audit log is bounded）
//	  Given 寫了 25 行稽核紀錄，其中 id 5 被刪掉
//	  When 保留 10 筆修剪、再保留 100 筆修剪、再保留 0 筆修剪
//	  Then 第一次刪掉最舊的 14 行（剩 line 16 到 line 25 共 10 行）；第二次刪 0 行；保留 0 筆時全部刪光
func Test_AuditRepository_Trim(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "audit.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	repository := NewAuditRepository(db)
	for line := 1; line <= 25; line++ {
		if err := repository.Add(ctx, "line "+strconv.Itoa(line), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.WithContext(ctx).Exec("DELETE FROM audit_log WHERE id = 5").Error; err != nil {
		t.Fatal(err)
	}

	removed, err := repository.Trim(ctx, 10)
	left, _ := repository.Recent(ctx, 100)
	none, noneErr := repository.Trim(ctx, 100)
	all, allErr := repository.Trim(ctx, 0)
	empty, _ := repository.Recent(ctx, 100)

	if err != nil || removed != 14 || len(left) != 10 || left[0] != "line 16" || left[9] != "line 25" {
		t.Fatalf("removed %d (%v), left %q", removed, err, left)
	}
	if noneErr != nil || none != 0 || allErr != nil || all != 10 || len(empty) != 0 {
		t.Fatalf("none %d (%v), all %d (%v), empty %q", none, noneErr, all, allErr, empty)
	}
}
