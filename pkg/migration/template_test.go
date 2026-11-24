package migration

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Feature: 遷移檔樣板
//
//	Scenario: 依型別產生可編譯的遷移檔
//	  Given migrate 或 seeder 樣板與資料
//	  When 呼叫 CreateFile
//	  Then 檔名為 <時間戳>_<描述>.go，內容是語法正確的 Go，含對應的結構名稱與描述
func Test_Template_CreateFile_RendersValidGo_Table(t *testing.T) {
	tests := []struct {
		name       string
		kind       TemplateType
		wantStruct string
	}{
		{name: "migrate", kind: MigrateTemplate, wantStruct: "Migrate1795181508"},
		{name: "seeder", kind: SeederTemplate, wantStruct: "Seeder1795181508"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			directory := t.TempDir()
			data := TemplateData{Package: "files", Timestamp: "1795181508", Description: "create_items_table", TableName: "items"}
			template, err := NewTemplate(testCase.kind, data)
			if err != nil {
				t.Fatalf("NewTemplate: %v", err)
			}

			if err := template.CreateFile(directory); err != nil {
				t.Fatalf("CreateFile: %v", err)
			}

			path := filepath.Join(directory, "1795181508_create_items_table.go")
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := parser.ParseFile(token.NewFileSet(), path, content, parser.AllErrors); err != nil {
				t.Fatalf("generated file is not valid Go: %v\n%s", err, content)
			}
			if template.StructName() != testCase.wantStruct || !strings.Contains(string(content), "type "+testCase.wantStruct+" struct") || !strings.Contains(string(content), `"create_items_table"`) {
				t.Fatalf("struct name %q, content:\n%s", template.StructName(), content)
			}
		})
	}
}

// Feature: 遷移檔樣板
//
//	Scenario: 未知的樣板型別與既有檔案
//	  Given 未知型別，或同名檔案已存在
//	  When NewTemplate／CreateFile
//	  Then 回傳錯誤，不覆寫既有檔案
func Test_Template_Errors_UnknownTypeAndExistingFile(t *testing.T) {
	if _, err := NewTemplate("nope", TemplateData{}); err == nil {
		t.Fatal("unknown template type was accepted")
	}
	directory := t.TempDir()
	data := TemplateData{Package: "files", Timestamp: "1", Description: "x", TableName: "x"}
	template, _ := NewTemplate(MigrateTemplate, data)
	if err := template.CreateFile(directory); err != nil {
		t.Fatal(err)
	}

	if err := template.CreateFile(directory); err == nil {
		t.Fatal("CreateFile overwrote an existing file")
	}
}
