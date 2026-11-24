package makecmd

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const versionFileFixture = `package migrate

import "telebrain/cmd/rdbms/migrate/files"

var versions = []Version{
	{ID: 1, Func: &files.Migrate1{}, DependsOn: []int64{}},
}
`

func newTestGenerator(t *testing.T) (Generator, string) {
	t.Helper()
	root := t.TempDir()
	folder := filepath.Join(root, "files")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	versionFile := filepath.Join(root, "version.go")
	if err := os.WriteFile(versionFile, []byte(versionFileFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	fixed := time.Unix(1795181600, 0)
	return Generator{Folder: folder, VersionFile: versionFile, Package: "files", Now: func() time.Time { return fixed }}, root
}

// Feature: rdbms make
//
//	Scenario: 產生遷移檔並登錄到版本清單
//	  Given 版本清單與資料夾，同一秒內建立兩個遷移與一個 seeder
//	  When 呼叫 Generate
//	  Then 檔案依序建立、時間戳不重複，版本清單新增對應項目且仍是合法 Go
func Test_Generator_Generate_CreatesFilesAndRegistersVersions(t *testing.T) {
	generator, root := newTestGenerator(t)

	if err := generator.Generate("migrate", []int64{1}, []string{"create_items_table", "update_items_table"}); err != nil {
		t.Fatalf("Generate migrate: %v", err)
	}
	if err := generator.Generate("seeder", nil, []string{"update_items_table"}); err != nil {
		t.Fatalf("Generate seeder: %v", err)
	}

	for _, name := range []string{"1795181600_create_items_table.go", "1795181601_update_items_table.go", "1795181602_update_items_table.go"} {
		if _, err := os.Stat(filepath.Join(root, "files", name)); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}
	content, err := os.ReadFile(filepath.Join(root, "version.go"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "version.go", content, parser.AllErrors); err != nil {
		t.Fatalf("version.go is not valid Go: %v\n%s", err, content)
	}
	for _, want := range []string{
		"{ID: 1795181600, Func: &files.Migrate1795181600{}, DependsOn: []int64{1}},",
		"{ID: 1795181601, Func: &files.Migrate1795181601{}, DependsOn: []int64{1}},",
		"{ID: 1795181602, Func: &files.Seeder1795181602{}, DependsOn: []int64{}},",
	} {
		if !strings.Contains(string(content), want) {
			t.Errorf("version.go lacks %q:\n%s", want, content)
		}
	}
}

// Feature: rdbms make
//
//	Scenario: 未知的動作
//	  Given 動作為 nope
//	  When 呼叫 Generate
//	  Then 回傳錯誤且不改版本清單
func Test_Generator_Generate_RejectsUnknownAction(t *testing.T) {
	generator, root := newTestGenerator(t)

	if err := generator.Generate("nope", nil, []string{"create_items_table"}); err == nil {
		t.Fatal("unknown action was accepted")
	}

	content, _ := os.ReadFile(filepath.Join(root, "version.go"))
	if string(content) != versionFileFixture {
		t.Fatalf("version.go changed:\n%s", content)
	}
}

// Feature: rdbms make
//
//	Scenario: 由名稱推出資料表名稱
//	  Given 含 create_／update_ 前綴與 _table／_index 後綴的名稱
//	  When 呼叫 getTableName
//	  Then 去掉前後綴
func Test_GetTableName_StripsPrefixAndSuffix_Table(t *testing.T) {
	tests := []struct{ name, want string }{
		{name: "create_items_table", want: "items"},
		{name: "update_todos_table", want: "todos"},
		{name: "create_todo_types_table", want: "todo_types"},
		{name: "update_items_index", want: "items"},
		{name: "items", want: "items"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := getTableName(testCase.name); got != testCase.want {
				t.Fatalf("getTableName(%q) = %q, want %q", testCase.name, got, testCase.want)
			}
		})
	}
}
