package agenthome_test

import (
	"os"
	"path/filepath"
	"testing"

	domain "telebrain/domain/agenthome"
	"telebrain/services/agenthome"
)

// Feature: 工作室資料夾
//
//	Scenario: 建立工作室時在 agent home 底下建 studios/<編號>/，home 不存在也一併建立；重複建立沒有影響、不動裡面的檔案；編號不是正整數或路徑被檔案佔住就失敗
//	  Given 一個還不存在的 agent home
//	  When 為工作室 1 建資料夾、放一個 skill 檔後再建一次、為 0 與 -3 建、為路徑被檔案佔住的 2 建
//	  Then 回傳 <home>/studios/1 且它是資料夾；第二次回同一個路徑、skill 檔還在；0、-3、2 都回錯誤
//
// spectra-scenario: studios / Creating a studio makes its folder
func Test_Files_CreateStudioFolder(t *testing.T) {
	home := filepath.Join(t.TempDir(), "agents", "1")
	files := agenthome.Files{}

	folder, err := files.CreateStudioFolder(home, 1)
	skill := filepath.Join(folder, ".claude", "skills", "flow", "SKILL.md")
	if err == nil {
		if err = os.MkdirAll(filepath.Dir(skill), 0o750); err == nil {
			err = os.WriteFile(skill, []byte("流程"), 0o600)
		}
	}
	again, againErr := files.CreateStudioFolder(home, 1)

	if err != nil || againErr != nil || folder != filepath.Join(home, "studios", "1") || again != folder || !domain.IsFolder(folder) || folder != domain.StudioFolder(home, 1) {
		t.Fatalf("folder %q %v, again %q %v", folder, err, again, againErr)
	}
	if content, readErr := os.ReadFile(skill); readErr != nil || string(content) != "流程" {
		t.Errorf("the skill file after the second call: %q, %v", content, readErr)
	}
	for _, id := range []int64{0, -3} {
		if _, err := files.CreateStudioFolder(home, id); err == nil {
			t.Errorf("a folder for studio %d was created", id)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "studios", "2"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := files.CreateStudioFolder(home, 2); err == nil {
		t.Error("a folder was created where a file is")
	}
}
