package rdbms

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
)

func openForTest(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	db, err := Open(ctx, filepath.Join(t.TempDir(), "hardening.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = Close(db) })
	return ctx, db
}

// Feature: SQLite 連線
//
//	Scenario: 連線使用 synchronous=NORMAL，連線池最多 4 條（go-db-hardening: Concurrent writers wait instead of failing）
//	  Given 新開的資料庫
//	  When 讀 PRAGMA synchronous 與連線池上限
//	  Then synchronous 為 1（NORMAL），連線池上限為 4
func Test_Open_SetsSynchronousNormalAndPoolLimit(t *testing.T) {
	ctx, db := openForTest(t)

	var synchronous string
	if err := db.WithContext(ctx).Raw("PRAGMA synchronous").Scan(&synchronous).Error; err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}

	if synchronous != "1" || sqlDB.Stats().MaxOpenConnections != 4 {
		t.Fatalf("synchronous = %q, max open connections = %d", synchronous, sqlDB.Stats().MaxOpenConnections)
	}
}

// Feature: SQLite 連線
//
//	Scenario: 交易一開始就取得寫入鎖（_txlock=immediate）（go-db-hardening: Concurrent writers wait instead of failing）
//	  Given 一個已開始、約 400 毫秒後才結束的交易
//	  When 另一條連線在這段時間內開始交易
//	  Then 第二個交易的開始被擋到第一個結束才成功（至少等了 300 毫秒），沒有錯誤
func Test_Open_TransactionsBeginImmediate(t *testing.T) {
	ctx, db := openForTest(t)
	holder := db.WithContext(ctx).Begin()
	if holder.Error != nil {
		t.Fatal(holder.Error)
	}
	go func() {
		time.Sleep(400 * time.Millisecond)
		_ = holder.Rollback()
	}()

	started := time.Now()
	second := db.WithContext(ctx).Begin()
	waited := time.Since(started)
	if second.Error == nil {
		_ = second.Rollback()
	}

	if second.Error != nil || waited < 300*time.Millisecond {
		t.Fatalf("second transaction error = %v, waited %v", second.Error, waited)
	}
}

// Feature: SQLite 連線
//
//	Scenario: 先讀後寫的交易並發時彼此等待，不會回 database is locked（go-db-hardening: Concurrent writers wait instead of failing）
//	  Given 一個計數器列，值為 0
//	  When 10 個 goroutine 各在交易內讀取計數器再寫回加 1
//	  Then 全部成功沒有任何錯誤，最後的值是 10
func Test_Open_ReadThenWriteTransactionsDoNotFail(t *testing.T) {
	ctx, db := openForTest(t)
	if err := db.WithContext(ctx).Exec("CREATE TABLE counters (id INTEGER PRIMARY KEY, value INTEGER NOT NULL)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.WithContext(ctx).Exec("INSERT INTO counters (id, value) VALUES (1, 0)").Error; err != nil {
		t.Fatal(err)
	}
	const workers = 10
	errs := make([]error, workers)
	var group sync.WaitGroup
	for worker := range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			errs[worker] = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
				var value int
				if err := tx.Raw("SELECT value FROM counters WHERE id = 1").Scan(&value).Error; err != nil {
					return err
				}
				time.Sleep(10 * time.Millisecond)
				return tx.Exec("UPDATE counters SET value = ? WHERE id = 1", value+1).Error
			})
		}()
	}
	group.Wait()

	var final int
	if err := db.WithContext(ctx).Raw("SELECT value FROM counters WHERE id = 1").Scan(&final).Error; err != nil {
		t.Fatal(err)
	}
	for worker, err := range errs {
		if err != nil {
			t.Fatalf("worker %d: %v", worker, err)
		}
	}
	if final != workers {
		t.Fatalf("final value = %d, want %d", final, workers)
	}
}
