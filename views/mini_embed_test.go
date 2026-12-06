package views_test

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"telebrain/views"
)

// Feature: 手機 Mini App 的內嵌檔案
//
//	Scenario: 手機版頁面載入的每個 /mini/* 與 /shared/* 檔案都內嵌在執行檔裡，頁面沒有行內程式
//	  Given 內嵌的 views/mini/index.html
//	  When 列出它的 script 與 stylesheet 來源
//	  Then /mini/x 對應 mini/x、/shared/y 對應 js/shared/y，檔案都存在；沒有不含 src 的 script 與 style 標籤和 style 屬性
//
// spectra-scenario: telegram-mini-app / Enabled listener serves only the Mini App
func Test_MiniAppPage_ReferencesOnlyEmbeddedFiles(t *testing.T) {
	page, err := fs.ReadFile(views.FS, "mini/index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(page)

	references := regexp.MustCompile(`(?:src|href)="(/(?:mini|shared)/[^"]+)"`).FindAllStringSubmatch(html, -1)
	if len(references) < 8 {
		t.Fatalf("only %d references found in %s", len(references), html)
	}
	for _, reference := range references {
		name := strings.TrimPrefix(reference[1], "/")
		if folder, rest, _ := strings.Cut(name, "/"); folder == "shared" {
			name = "js/shared/" + rest
		}
		if _, err := fs.Stat(views.FS, name); err != nil {
			t.Errorf("%s is not embedded: %v", reference[1], err)
		}
	}
	for _, forbidden := range []string{"<style", " style=", "<script>", "onclick=", "javascript:"} {
		if strings.Contains(html, forbidden) {
			t.Errorf("index.html contains %q, which the content security policy refuses", forbidden)
		}
	}
	for _, tag := range regexp.MustCompile(`<script[^>]*>`).FindAllString(html, -1) {
		if !strings.Contains(tag, "src=") {
			t.Errorf("inline script tag %s", tag)
		}
	}
}
