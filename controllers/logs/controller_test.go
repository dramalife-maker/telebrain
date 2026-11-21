package logs_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"telebrain/controllers/handler"
	logsctrl "telebrain/controllers/logs"
	"telebrain/environment"
)

var fixedNow = time.Date(2026, 11, 21, 3, 0, 0, 0, time.UTC)

func get(t *testing.T, directory string) logsctrl.Response {
	t.Helper()
	controller := logsctrl.NewController(directory, func() time.Time { return fixedNow })
	response, err := controller.Get(&handler.EmptyRequest{})
	if err != nil {
		t.Fatal(err)
	}
	return response
}

// Feature: 紀錄 API
//
//	Scenario: 系統匣模式讀今天的日誌檔（go-desktop-shell: Tray-mode logs and failures）
//	  Given 日誌目錄有今天（台灣日期）的日誌檔
//	  When GET /api/logs
//	  Then ok、source 為 file、沒有說明，text 是檔案內容
func Test_Logs_Get_ReadsTodaysFile(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, environment.LogFileName(fixedNow)), []byte("line one\nline two\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	response := get(t, directory)

	if !response.OK || response.Source != "file" || response.Notice != nil || response.Text != "line one\nline two\n" {
		t.Fatalf("response = %+v", response)
	}
}

// Feature: 紀錄 API
//
//	Scenario: 只回檔尾 64 KB（go-desktop-shell: Tray-mode logs and failures）
//	  Given 超過 64 KB 的今日日誌，開頭是 HEAD、結尾是 TAIL
//	  When GET /api/logs
//	  Then text 不含開頭、含結尾，長度不超過 64 KB
func Test_Logs_Get_ReturnsOnlyTheTail(t *testing.T) {
	directory := t.TempDir()
	content := "HEAD" + strings.Repeat("x", 100*1024) + "TAIL"
	if err := os.WriteFile(filepath.Join(directory, environment.LogFileName(fixedNow)), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	response := get(t, directory)

	if strings.Contains(response.Text, "HEAD") || !strings.HasSuffix(response.Text, "TAIL") || len(response.Text) > 64*1024 {
		t.Fatalf("text length %d", len(response.Text))
	}
}

// Feature: 紀錄 API
//
//	Scenario: 沒有日誌時回 none 與說明（go-desktop-shell: Tray-mode logs and failures）
//	  Given 日誌目錄不存在、目錄存在但沒有今天的檔、以及日誌路徑是檔案而不是目錄
//	  When GET /api/logs
//	  Then source 都是 none；說明依序為「目前沒有紀錄檔…」「尚無今日紀錄」「紀錄讀取失敗」，text 為空
func Test_Logs_Get_WithoutALogFile_IsNone(t *testing.T) {
	base := t.TempDir()
	notADirectory := filepath.Join(base, "file")
	if err := os.WriteFile(notADirectory, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		directory string
		notice    string
	}{
		{name: "missing directory", directory: filepath.Join(base, "none"), notice: "目前沒有紀錄檔；前景模式的紀錄會顯示在終端機"},
		{name: "no file today", directory: t.TempDir(), notice: "尚無今日紀錄"},
		{name: "not a directory", directory: notADirectory, notice: "紀錄讀取失敗"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			response := get(t, testCase.directory)

			if !response.OK || response.Source != "none" || response.Notice == nil || *response.Notice != testCase.notice || response.Text != "" {
				t.Fatalf("response = %+v", response)
			}
		})
	}
}

// Feature: 紀錄 API
//
//	Scenario: 回應的 JSON 形狀（go-desktop-shell: Tray-mode logs and failures）
//	  Given 沒有日誌目錄
//	  When 編碼成 JSON
//	  Then 有 ok、source、notice、text 四個欄位
func Test_Logs_Response_JSONShape(t *testing.T) {
	encoded, err := json.Marshal(get(t, filepath.Join(t.TempDir(), "none")))

	for _, field := range []string{`"ok":true`, `"source":"none"`, `"notice":"`, `"text":""`} {
		if err != nil || !strings.Contains(string(encoded), field) {
			t.Fatalf("body %s lacks %s", encoded, field)
		}
	}
}
