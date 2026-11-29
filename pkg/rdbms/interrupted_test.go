package rdbms

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

// slowRows is a query that runs for seconds when nothing interrupts it.
const slowRows = `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 30000000) SELECT count(*) FROM n`

// Feature: 資料庫連線
//
//	Scenario: 辨認因 context 取消而中斷的敘述（go-desktop-shell: Shutdown during startup is a clean exit）
//	  Given 一個執行中的慢寫入、一個違反約束的寫入
//	  When 前者的 context 被取消
//	  Then 只有前者的錯誤（包在別的錯誤裡也一樣）是被中斷
func Test_IsInterrupted(t *testing.T) {
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "interrupt.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Close(db) })
	if err := db.Exec("CREATE TABLE seed (x INTEGER UNIQUE)").Error; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(300*time.Millisecond, cancel)

	interrupted := db.WithContext(ctx).Exec("INSERT INTO seed " + slowRows).Error
	if err := db.Exec("INSERT INTO seed VALUES (1)").Error; err != nil {
		t.Fatal(err)
	}
	violation := db.Exec("INSERT INTO seed VALUES (1)").Error

	if interrupted == nil || !IsInterrupted(interrupted) || !IsInterrupted(fmt.Errorf("migrate: %w", interrupted)) {
		t.Fatalf("interrupted statement: %v", interrupted)
	}
	if violation == nil || IsInterrupted(violation) || IsInterrupted(errors.New("interrupted (9)")) || IsInterrupted(nil) {
		t.Fatalf("other errors count as interrupted; violation %v", violation)
	}
}
