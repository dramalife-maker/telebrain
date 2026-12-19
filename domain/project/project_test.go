package project_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/domain/project"
)

// Feature: 專案路徑
//
//	Scenario: 路徑必須是存在的目錄，轉成絕對路徑，~ 展開成家目錄（go-project-system-prompt: Project API parity）
//	  Given 一個存在的目錄、一個不存在的路徑、一個檔案，與以 ~ 開頭的路徑
//	  When 解析路徑
//	  Then 存在的目錄回絕對路徑；不存在與檔案回「<路徑> 不是一個存在的目錄。」；~ 展開後解析
func Test_ResolvePath_Table(t *testing.T) {
	directory := t.TempDir()
	file := filepath.Join(directory, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, "work"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	same := func(left, right string) bool {
		leftResolved, _ := filepath.EvalSymlinks(left)
		rightResolved, _ := filepath.EvalSymlinks(right)
		return strings.EqualFold(filepath.Clean(leftResolved), filepath.Clean(rightResolved))
	}

	resolved, err := project.ResolvePath(directory)
	missing, missingErr := project.ResolvePath(filepath.Join(directory, "nope"))
	_, fileErr := project.ResolvePath(file)
	expanded, tildeErr := project.ResolvePath("~" + string(filepath.Separator) + "work")

	if err != nil || !filepath.IsAbs(resolved) || !same(resolved, directory) {
		t.Fatalf("directory: %q %v", resolved, err)
	}
	if missingErr == nil || missing != "" || !strings.Contains(missingErr.Error(), "不是一個存在的目錄") || fileErr == nil {
		t.Fatalf("missing: %q %v, file: %v", missing, missingErr, fileErr)
	}
	if tildeErr != nil || !same(expanded, filepath.Join(home, "work")) {
		t.Fatalf("tilde: %q %v", expanded, tildeErr)
	}
}

// Feature: 專案錯誤
//
//	Scenario: 找不到專案的錯誤可被辨識，文字與 Rust 版一致（go-project-system-prompt: Project API parity）
//	  Given 依名稱與依 id 找不到、名稱重複與名稱為空
//	  When 取得錯誤文字與是否為找不到
//	  Then 文字為「找不到專案 "x"。」「找不到專案 P-7。」「已經有一個專案叫 "x" 了。」「name 不能是空的。」，只有前兩個是找不到
func Test_Errors(t *testing.T) {
	tests := []struct {
		err          error
		wantText     string
		wantNotFound bool
	}{
		{err: project.NotFoundName("x"), wantText: `找不到專案 "x"。`, wantNotFound: true},
		{err: project.NotFoundID(7), wantText: "找不到專案 P-7。", wantNotFound: true},
		{err: project.DuplicateName("x"), wantText: `已經有一個專案叫 "x" 了。`},
		{err: project.ErrEmptyName, wantText: "name 不能是空的。"},
	}
	for _, testCase := range tests {
		if testCase.err.Error() != testCase.wantText || project.IsNotFound(testCase.err) != testCase.wantNotFound {
			t.Fatalf("%v: not found %v", testCase.err, project.IsNotFound(testCase.err))
		}
	}
}

// Feature: 可存取的專案
//
//	Scenario: 只有啟用且在清單 id 裡的專案算可存取，順序照原清單
//	  Given 啟用與停用的專案
//	  When 以一組 id 篩選
//	  Then 回啟用且 id 在內的專案；沒有 id 回空
func Test_Accessible(t *testing.T) {
	listed := []project.Project{{ID: 3, Enabled: true}, {ID: 1, Enabled: true}, {ID: 2, Enabled: false}, {ID: 4, Enabled: true}}

	got := project.Accessible(listed, []int64{1, 2, 3, 9})

	if len(got) != 2 || got[0].ID != 3 || got[1].ID != 1 || len(project.Accessible(listed, nil)) != 0 {
		t.Fatalf("accessible = %+v", got)
	}
}
