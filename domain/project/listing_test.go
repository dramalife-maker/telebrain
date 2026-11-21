package project_test

import (
	"strings"
	"testing"

	"telebrain/domain/project"
)

// Feature: /project list 的列表文字
//
//	Scenario: 沒有專案回固定句；有專案時每列「名稱補到 16 字、模式、停用標記、路徑、說明」，與 Rust 版一致（go-project-commands: Project management command parity）
//	  Given 沒有專案；唯讀啟用、可寫停用附說明、名稱超過 16 字的專案
//	  When 產生列表文字
//	  Then 空的是「還沒有註冊任何專案。」；其餘依序輸出，名稱用空白補到 16 個字（中文算一個字），停用的帶「 [停用]」，有說明的尾端帶「  (說明)」
func Test_Listing(t *testing.T) {
	empty := project.Listing(nil)
	listed := project.Listing([]project.Project{
		{Name: "alpha", Path: "/a", Enabled: true},
		{Name: "測試專案", Path: "/b", Writable: true, Description: "說明"},
		{Name: "a-very-long-project-name", Path: "/c", Enabled: true},
	})

	want := "alpha" + strings.Repeat(" ", 11) + " 唯讀  /a\n" +
		"測試專案" + strings.Repeat(" ", 12) + " 可寫 [停用]  /b  (說明)\n" +
		"a-very-long-project-name 唯讀  /c"
	if empty != "還沒有註冊任何專案。" || listed != want {
		t.Fatalf("empty %q\nlisted %q\nwant   %q", empty, listed, want)
	}
}
