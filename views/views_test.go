package views_test

import (
	"io/fs"
	"testing"

	"telebrain/views"
)

// Feature: 控制台前端
//
//	Scenario: 內嵌的前端含入口頁、樣式與腳本
//	  Given 內嵌的前端檔案
//	  When 讀取 index.html、css/tokens.css 與 js/app.js
//	  Then 三個檔案都存在且不是空的
func Test_FS_ContainsConsoleFiles(t *testing.T) {
	for _, name := range []string{"index.html", "css/tokens.css", "js/app.js"} {
		content, err := fs.ReadFile(views.FS, name)

		if err != nil || len(content) == 0 {
			t.Fatalf("%s: %d bytes, %v", name, len(content), err)
		}
	}
}
