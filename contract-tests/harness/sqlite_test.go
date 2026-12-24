package harness

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Feature: 不靠 sqlite3 指令列工具讀寫受測資料庫
//
//	Scenario: 多個敘述依序執行，回傳最後一個敘述的列，格式同 sqlite3 shell 的 list 模式
//	  Given 一個空的資料庫檔
//	  When 一次執行建表、寫入與查詢
//	  Then 每列的欄位以 | 相接，NULL 是空字串，整數與小數照 shell 印法
func Test_RunSQL_RunsScriptAndPrintsLastStatementRows(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "t.db")
	lines, err := RunSQL(dbPath, `
CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT, score REAL);
INSERT INTO notes (id, body, score) VALUES (1, 'a;b', 1.5), (2, NULL, 2);
SELECT id, body, score FROM notes ORDER BY id;
`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(lines, "\n") != "1|a;b|1.5\n2||2.0" {
		t.Fatalf("lines = %q", lines)
	}
	if lines, err := RunSQL(dbPath, `UPDATE notes SET body = 'c' WHERE id = 2;`); err != nil || len(lines) != 0 {
		t.Fatalf("update = %q, %v", lines, err)
	}
	if got := ExecSQL(t, &Instance{DBPath: dbPath}, `SELECT group_concat(body, ',') FROM notes;`); got != "a;b,c" {
		t.Fatalf("ExecSQL = %q", got)
	}
	if _, err := RunSQL(dbPath, `INSERT INTO missing VALUES (1);`); err == nil {
		t.Fatal("a statement on a missing table did not fail")
	}
}

// Feature: 不靠 sqlite3 指令列工具讀寫受測資料庫
//
//	Scenario: PRAGMA writable_schema 可以改 sqlite_master，下一個連線讀到新的 schema
//	  Given 一張 CHECK 只允許 'a' 的表
//	  When 以 writable_schema 把 CHECK 改成也允許 'b'
//	  Then 下一次執行可以寫入 'b'
func Test_RunSQL_WritableSchemaRewritesTable(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "t.db")
	if _, err := RunSQL(dbPath, `CREATE TABLE kinds (kind TEXT NOT NULL CHECK (kind IN ('a')));`); err != nil {
		t.Fatal(err)
	}
	if _, err := RunSQL(dbPath, `PRAGMA writable_schema=ON;
UPDATE sqlite_master SET sql = replace(sql, '(''a'')', '(''a'', ''b'')') WHERE type = 'table' AND name = 'kinds';`); err != nil {
		t.Fatal(err)
	}
	if _, err := RunSQL(dbPath, `INSERT INTO kinds (kind) VALUES ('b');`); err != nil {
		t.Fatalf("insert after the rewrite: %v", err)
	}
}

// Feature: 不靠 sqlite3 指令列工具讀寫受測資料庫
//
//	Scenario: 契約測試的程式不呼叫 sqlite3 指令列工具
//	  Given contract-tests 底下所有 .go 檔
//	  When 找啟動 sqlite3 執行檔的呼叫
//	  Then 一個都沒有；讀寫資料庫用 RunSQL／ExecSQL
func Test_ContractTests_DoNotRunTheSQLite3Executable(t *testing.T) {
	needle := `exec.Command("` + "sqlite3" + `"`
	root := ".."
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(content), needle) {
			t.Errorf("%s runs the sqlite3 executable; use RunSQL or ExecSQL", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
