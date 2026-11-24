package mcp_test

import (
	"os"
	"path/filepath"
	"testing"

	"telebrain/domain/project"
	"telebrain/services/mcp"
)

// Feature: send_file 工具
//
//	Scenario: 專案外的路徑不論檔案存不存在都回同一個錯誤，不洩漏存在性；專案內才區分缺檔與目錄（go-heartbeat-followups: Send file checks the project first）
//	  Given 一個已啟用專案、專案外一個存在的檔案、專案外一個不存在的檔案、專案外一個不存在的目錄下的檔案、專案外的目錄
//	  When 對這些路徑呼叫 send_file，再對專案內不存在的檔案與專案內的目錄呼叫
//	  Then 專案外四種都回「錯誤：路徑不在任何已啟用的專案內。」；專案內缺檔回「錯誤：無法解析路徑；請傳絕對路徑。」、專案內目錄回「錯誤：路徑是目錄，不是檔案。」；佇列保持空
func Test_SendFile_ChecksTheProjectBeforeTheFile(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	existing := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(existing, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	tools, files, _ := generalTools(t, "Asia/Taipei", []project.Project{{Name: "alpha", Path: root, Enabled: true}})
	send := func(path string) string {
		return tools.SendFile(t.Context(), mcp.SendFileArguments{ChatID: "1001", Path: path})
	}

	const refused = "錯誤：路徑不在任何已啟用的專案內。"
	outsidePaths := map[string]string{
		"existing file":      existing,
		"missing file":       filepath.Join(outside, "nope.txt"),
		"missing directory":  filepath.Join(outside, "no", "such", "dir", "x.txt"),
		"existing directory": outside,
	}
	for name, path := range outsidePaths {
		if got := send(path); got != refused {
			t.Errorf("%s: %q, want %q", name, got, refused)
		}
	}
	if got := send(filepath.Join(root, "nope.txt")); got != "錯誤：無法解析路徑；請傳絕對路徑。" {
		t.Errorf("inside missing: %q", got)
	}
	if got := send(root); got != "錯誤：路徑是目錄，不是檔案。" {
		t.Errorf("inside directory: %q", got)
	}
	if len(files.queued) != 0 {
		t.Fatalf("queued %d files", len(files.queued))
	}
}
