package desktop_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"telebrain/services/desktop"

	"pkg/rdbms"
)

// Feature: 結束流程
//
//	Scenario: 結束要求中斷進行中的資料庫寫入也是正常結束（go-desktop-shell: Shutdown during startup is a clean exit）
//	  Given 啟動中的服務正在執行一個很久的資料庫寫入
//	  When 以結束訊號的原因取消，或呼叫 Shutdown
//	  Then 寫入被中斷，Err 與 Shutdown 都是 nil
func Test_Lifecycle_InterruptedDatabaseWrite_IsANormalStop(t *testing.T) {
	for _, stop := range []string{"signal", "shutdown"} {
		t.Run(stop, func(t *testing.T) {
			db, err := rdbms.Open(context.Background(), filepath.Join(t.TempDir(), "stop.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = rdbms.Close(db) })
			if err := db.Exec("CREATE TABLE seed (x INTEGER)").Error; err != nil {
				t.Fatal(err)
			}
			parent, signal := context.WithCancelCause(t.Context())
			defer signal(nil)
			var written error
			lifecycle := desktop.StartLifecycle(parent, func(ctx context.Context) error {
				written = db.WithContext(ctx).Exec(`INSERT INTO seed WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 30000000) SELECT count(*) FROM n`).Error
				return fmt.Errorf("migrate: %w", written)
			})
			time.Sleep(300 * time.Millisecond)
			if stop == "signal" {
				signal(errors.New("interrupt signal received"))
				<-lifecycle.Done()
			}

			stopped := lifecycle.Shutdown(20 * time.Second)

			if !rdbms.IsInterrupted(written) {
				t.Fatalf("the write was not interrupted: %v", written)
			}
			if stopped != nil || lifecycle.Err() != nil {
				t.Fatalf("Shutdown %v, Err %v", stopped, lifecycle.Err())
			}
		})
	}
}
