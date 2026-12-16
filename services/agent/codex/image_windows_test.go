package codex_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/codex"
)

// Feature: codex 帶圖片的回合
//
//	Scenario: codex.cmd 且工作目錄含空格與中文時，圖片改用相對工作目錄的路徑，回合照常（telegram-document-upload: Attachment Notice in Agent Prompt）
//	  Given 名稱是「R&D 專案」的工作目錄，經 .cmd 啟動的假 codex
//	  When 帶該目錄下的一張圖送出
//	  Then 回合成功；--image 後是 .brain\temp\555_photo.jpg，參數不含目錄名
func Test_Backend_BatchCommand_ImageInAnUnsafeDirectory(t *testing.T) {
	h := newHarness(t, nil)
	project := filepath.Join(t.TempDir(), "R&D 專案")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(project, ".brain", "temp", "555_photo.jpg")

	err := promptWithImages(t, codex.NewBackend(npmShim(t, t.TempDir()), nil), domain.OpenOptions{Cwd: project}, "", []string{image})

	calls := h.calls()
	if err != nil || len(calls) != 1 {
		t.Fatalf("err = %v calls = %+v", err, calls)
	}
	at := slices.Index(calls[0].Args, "--image")
	if at < 0 || calls[0].Args[at+1] != `.brain\temp\555_photo.jpg` || strings.Contains(strings.Join(calls[0].Args, " "), "R&D") {
		t.Fatalf("args = %q", calls[0].Args)
	}
}
