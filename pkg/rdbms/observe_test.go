package rdbms_test

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"pkg/rdbms"

	"gorm.io/gorm"
)

type recorder struct {
	mutex sync.Mutex
	calls [][]string
}

func (recorded *recorder) observe(tables []string) {
	recorded.mutex.Lock()
	defer recorded.mutex.Unlock()
	recorded.calls = append(recorded.calls, slices.Clone(tables))
}

func (recorded *recorder) snapshot() [][]string {
	recorded.mutex.Lock()
	defer recorded.mutex.Unlock()
	return slices.Clone(recorded.calls)
}

func openObserved(t *testing.T) (*gorm.DB, *recorder) {
	t.Helper()
	db, err := rdbms.Open(context.Background(), filepath.Join(t.TempDir(), "observe.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	for _, statement := range []string{
		"CREATE TABLE alpha (id INTEGER PRIMARY KEY, name TEXT)",
		"CREATE TABLE beta (id INTEGER PRIMARY KEY, name TEXT)",
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatalf("create table: %v", err)
		}
	}
	recorded := &recorder{}
	if err := rdbms.Observe(db, recorded.observe); err != nil {
		t.Fatalf("observe: %v", err)
	}
	return db, recorded
}

func assertCalls(t *testing.T, recorded *recorder, want [][]string) {
	t.Helper()
	if got := recorded.snapshot(); !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Fatalf("observed calls = %v, want %v", got, want)
	}
}

// Feature: 資料表寫入觀察
//
//	Scenario: 單一寫入語句成功後通知被寫的資料表
//	  Given 一個已註冊觀察者的資料庫
//	  When 對 alpha 執行 INSERT、UPDATE、DELETE
//	  Then 觀察者依序收到三次 [alpha]
func Test_Observe_StatementOutsideTransaction_ReportsTable(t *testing.T) {
	db, recorded := openObserved(t)

	for _, statement := range []string{
		"INSERT INTO alpha (name) VALUES ('a')",
		"UPDATE alpha SET name = 'b'",
		"DELETE FROM alpha",
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	assertCalls(t, recorded, [][]string{{"alpha"}, {"alpha"}, {"alpha"}})
}

// Feature: 資料表寫入觀察
//
//	Scenario: 讀取與結構變更不通知
//	  Given 一個已註冊觀察者的資料庫
//	  When 執行 SELECT 與 CREATE TABLE
//	  Then 觀察者沒有被呼叫
func Test_Observe_ReadAndSchemaStatements_StaySilent(t *testing.T) {
	db, recorded := openObserved(t)

	var count int64
	if err := db.Raw("SELECT count(*) FROM alpha").Scan(&count).Error; err != nil {
		t.Fatalf("select: %v", err)
	}
	if err := db.Exec("CREATE TABLE gamma (id INTEGER PRIMARY KEY)").Error; err != nil {
		t.Fatalf("create: %v", err)
	}

	assertCalls(t, recorded, nil)
}

// Feature: 資料表寫入觀察
//
//	Scenario: 失敗的寫入不通知
//	  Given 一個已註冊觀察者的資料庫
//	  When 對不存在的資料表執行 INSERT
//	  Then 語句回錯且觀察者沒有被呼叫
func Test_Observe_FailedStatement_StaysSilent(t *testing.T) {
	db, recorded := openObserved(t)

	if err := db.Exec("INSERT INTO missing (name) VALUES ('a')").Error; err == nil {
		t.Fatal("insert into a missing table succeeded")
	}

	assertCalls(t, recorded, nil)
}

// Feature: 資料表寫入觀察
//
//	Scenario: 交易內的寫入在 commit 後一次通知，且表名不重複
//	  Given 一個已註冊觀察者的資料庫
//	  When 交易內先寫 beta 再寫 alpha 兩次，commit 之前檢查觀察者，commit 之後再檢查
//	  Then commit 之前沒有通知；commit 之後收到一次 [alpha beta]
func Test_Observe_Transaction_ReportsOnceAfterCommit(t *testing.T) {
	db, recorded := openObserved(t)

	err := db.Transaction(func(tx *gorm.DB) error {
		for _, statement := range []string{
			"INSERT INTO beta (name) VALUES ('c')",
			"INSERT INTO alpha (name) VALUES ('a')",
			"INSERT INTO alpha (name) VALUES ('b')",
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return err
			}
		}
		assertCalls(t, recorded, nil)
		return nil
	})
	if err != nil {
		t.Fatalf("transaction: %v", err)
	}

	assertCalls(t, recorded, [][]string{{"alpha", "beta"}})
}

// Feature: 資料表寫入觀察
//
//	Scenario: 回滾的交易不通知
//	  Given 一個已註冊觀察者的資料庫
//	  When 交易內寫入 alpha 後回滾
//	  Then 觀察者沒有被呼叫
func Test_Observe_RolledBackTransaction_StaysSilent(t *testing.T) {
	db, recorded := openObserved(t)

	_ = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("INSERT INTO alpha (name) VALUES ('a')").Error; err != nil {
			return err
		}
		return gorm.ErrInvalidTransaction
	})

	assertCalls(t, recorded, nil)
}

// Feature: 資料表寫入觀察
//
//	Scenario: GORM 產生的寫入與 SQL 大小寫、引號寫法都辨識出資料表
//	  Given 一個已註冊觀察者的資料庫
//	  When 以 GORM 的 Table().Create、小寫 insert、帶引號的 UPDATE、INSERT OR REPLACE 寫入
//	  Then 每次都收到對應資料表
func Test_Observe_StatementForms_ReportTable(t *testing.T) {
	db, recorded := openObserved(t)

	if err := db.Table("alpha").Create(map[string]any{"name": "a"}).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	for _, statement := range []string{
		"insert into beta (name) values ('b')",
		"  UPDATE \"alpha\" SET name = 'c'",
		"INSERT OR REPLACE INTO `beta` (id, name) VALUES (1, 'd')",
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	assertCalls(t, recorded, [][]string{{"alpha"}, {"beta"}, {"alpha"}, {"beta"}})
}

type alphaRow struct {
	ID   uint `gorm:"primaryKey"`
	Name string
}

func (alphaRow) TableName() string { return "alpha" }

// Feature: 資料表寫入觀察
//
//	Scenario: GORM 模型寫入（帶 RETURNING 的 INSERT）在交易外與交易內都通知
//	  Given 一個已註冊觀察者的資料庫
//	  When 以模型 Create 一列，再在交易內以模型 Create 一列
//	  Then 先收到 [alpha]，交易 commit 後再收到 [alpha]
func Test_Observe_ModelCreate_ReportsTable(t *testing.T) {
	db, recorded := openObserved(t)

	if err := db.Create(&alphaRow{Name: "a"}).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	err := db.Transaction(func(tx *gorm.DB) error { return tx.Create(&alphaRow{Name: "b"}).Error })
	if err != nil {
		t.Fatalf("transaction: %v", err)
	}

	assertCalls(t, recorded, [][]string{{"alpha"}, {"alpha"}})
}

// Feature: 資料表寫入觀察
//
//	Scenario: 沒有改到任何列的寫入不通知
//	  Given 一個已註冊觀察者的資料庫，alpha 沒有資料
//	  When 執行沒有符合列的 UPDATE、DELETE，以及全部衝突被略過的 INSERT ... DO NOTHING，另外在交易內再做一次
//	  Then 觀察者沒有被呼叫
func Test_Observe_StatementChangingNoRow_StaysSilent(t *testing.T) {
	db, recorded := openObserved(t)
	if err := db.Exec("INSERT INTO alpha (id, name) VALUES (1, 'a')").Error; err != nil {
		t.Fatalf("seed: %v", err)
	}
	seeded := len(recorded.snapshot())

	for _, statement := range []string{
		"UPDATE alpha SET name = 'b' WHERE id = 99",
		"DELETE FROM alpha WHERE id = 99",
		"INSERT INTO alpha (id, name) VALUES (1, 'again') ON CONFLICT DO NOTHING",
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	err := db.Transaction(func(tx *gorm.DB) error { return tx.Exec("UPDATE alpha SET name = 'c' WHERE id = 99").Error })
	if err != nil {
		t.Fatalf("transaction: %v", err)
	}

	if got := len(recorded.snapshot()); got != seeded {
		t.Fatalf("observed %d calls after the seed, want none: %v", got-seeded, recorded.snapshot()[seeded:])
	}
}

// Feature: 資料表寫入觀察
//
//	Scenario: 沒有註冊觀察者時資料庫照常運作；再次註冊取代前一個
//	  Given 一個尚未註冊觀察者的資料庫
//	  When 寫入、註冊第一個、再註冊第二個後寫入
//	  Then 第一個觀察者沒有收到任何通知，第二個收到一次
func Test_Observe_ReplacesPreviousObserver(t *testing.T) {
	db, first := openObserved(t)
	second := &recorder{}
	if err := rdbms.Observe(db, second.observe); err != nil {
		t.Fatalf("observe: %v", err)
	}

	if err := db.Exec("INSERT INTO alpha (name) VALUES ('a')").Error; err != nil {
		t.Fatalf("insert: %v", err)
	}

	assertCalls(t, first, nil)
	assertCalls(t, second, [][]string{{"alpha"}})
}
