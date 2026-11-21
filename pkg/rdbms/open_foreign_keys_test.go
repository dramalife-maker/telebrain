package rdbms

import (
	"sync"
	"testing"
)

// Feature: SQLite 連線
//
//	Scenario: 連線池裡的每一條連線都開著 foreign_keys（go-db-cleanup: Todo tables enforce referential integrity）
//	  Given 新開的資料庫與連線池上限 4 條
//	  When 同時佔住 4 條連線，各讀一次 PRAGMA foreign_keys
//	  Then 四條都是 1
func Test_Open_EveryPooledConnectionEnforcesForeignKeys(t *testing.T) {
	ctx, db := openForTest(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	const held = 4
	var (
		ready  sync.WaitGroup
		finish = make(chan struct{})
		mutex  sync.Mutex
		values []string
		failed []error
	)
	ready.Add(held)
	var done sync.WaitGroup
	for range held {
		done.Add(1)
		go func() {
			defer done.Done()
			connection, connErr := sqlDB.Conn(ctx)
			if connErr != nil {
				mutex.Lock()
				failed = append(failed, connErr)
				mutex.Unlock()
				ready.Done()
				return
			}
			defer connection.Close()
			var value string
			queryErr := connection.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&value)
			mutex.Lock()
			values = append(values, value)
			if queryErr != nil {
				failed = append(failed, queryErr)
			}
			mutex.Unlock()
			ready.Done()
			<-finish
		}()
	}
	ready.Wait()
	close(finish)
	done.Wait()

	if len(failed) != 0 || len(values) != held {
		t.Fatalf("errors %v, values %v", failed, values)
	}
	for _, value := range values {
		if value != "1" {
			t.Fatalf("foreign_keys values = %v", values)
		}
	}
}
