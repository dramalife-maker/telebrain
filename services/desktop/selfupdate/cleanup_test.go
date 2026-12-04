package selfupdate_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"telebrain/services/desktop/selfupdate"
)

// Feature: 清掉更新留下的舊執行檔
//
//	Scenario: 只刪「<exe>.old.<數字>」的檔（desktop-self-update: Verified download and self-replacement）
//	  Given 執行檔旁有 .old.<數字>、.old.<文字>、.bak、別的程式的 .old 檔與同名格式的資料夾
//	  When 清理
//	  Then 只有 .old.<數字> 的檔不見
func Test_CleanOldExecutables(t *testing.T) {
	folder := t.TempDir()
	names := []string{"app.exe", "app.exe.old.123", "app.exe.old.456", "app.exe.old.abc", "app.exe.bak", "other.exe.old.1", "app.exe.old.123.txt"}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(folder, "app.exe.old.789"), 0o750); err != nil {
		t.Fatal(err)
	}

	err := selfupdate.CleanOldExecutables(filepath.Join(folder, "app.exe"))

	entries, readErr := os.ReadDir(folder)
	if err != nil || readErr != nil {
		t.Fatal(err, readErr)
	}
	var left []string
	for _, entry := range entries {
		left = append(left, entry.Name())
	}
	want := []string{"app.exe", "app.exe.bak", "app.exe.old.123.txt", "app.exe.old.789", "app.exe.old.abc", "other.exe.old.1"}
	if !slices.Equal(left, want) {
		t.Fatalf("left %v, want %v", left, want)
	}
}
