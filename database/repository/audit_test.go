package repository

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"

	"pkg/rdbms"
)

// Feature: 稽核紀錄儲存
//
//	Scenario: 寫入的行依先後讀回，limit 取最近的幾行，時間以台灣時間寫入（go-task-close-topics: Project writable gate parity）
//	  Given 空的 audit_log 表
//	  When 依序寫入 first、second、third，取最近 2 行與最近 10 行
//	  Then 最近 2 行是 second、third；最近 10 行是三行依先後；created_at 帶 +08:00
func Test_AuditRepository_AddThenRecent(t *testing.T) {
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
	for _, line := range []string{"first", "second", "third"} {
		if err := repository.Add(ctx, line, time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	last2, err2 := repository.Recent(ctx, 2)
	all, errAll := repository.Recent(ctx, 10)

	var stamp string
	if err := db.WithContext(ctx).Raw("SELECT created_at FROM audit_log LIMIT 1").Scan(&stamp).Error; err != nil {
		t.Fatal(err)
	}
	if err2 != nil || errAll != nil || len(last2) != 2 || last2[0] != "second" || last2[1] != "third" || len(all) != 3 || all[0] != "first" {
		t.Fatalf("last2 %q %v, all %q %v", last2, err2, all, errAll)
	}
	if len(stamp) < 6 || stamp[len(stamp)-6:] != "+08:00" {
		t.Fatalf("created_at = %q", stamp)
	}
}
