package agenthome

import (
	"path/filepath"
	"testing"
)

// Feature: agent 的家
//
//	Scenario: 沒有設定家時用資料庫旁的 agents\<編號>，有設定時用設定的資料夾（agent-home: Agents have a stable id and a home）
//	  Given 資料庫路徑與編號 7
//	  When 解析空白與自訂的家
//	  Then 空白得到 <資料庫資料夾>\agents\7；自訂得到原值
//
// spectra-scenario: agent-home / Default home uses the id
// spectra-scenario: agent-home / Configured home
func Test_Homes_Of(t *testing.T) {
	data := t.TempDir()
	homes, custom := Homes{DatabasePath: filepath.Join(data, "telebrain.db")}, t.TempDir()

	fallback, configured := homes.Of(7, ""), homes.Of(7, custom)

	if fallback != filepath.Join(data, "agents", "7") || configured != custom {
		t.Fatalf("default %q, configured %q", fallback, configured)
	}
}

// Feature: agent 家裡的 skill 管理
//
//	Scenario: skill 參照只能是兩個 skills 資料夾裡的一層資料夾（agent-home: Agent home skills can be managed）
//	  Given 各種 root 與資料夾名稱
//	  When 檢查參照
//	  Then 只有認得的位置加單一路徑元素通過
func Test_SkillRef_Validate(t *testing.T) {
	for folder, accepted := range map[string]bool{
		"crm-update": true, "My_Skill": true, "週報": true,
		"": false, ".": false, "..": false, ".. ": false, "x.": false, "x ": false, "a/b": false, `a\b`: false, "c:x": false,
	} {
		if err := (SkillRef{Root: ClaudeSkills, Folder: folder}).Validate(); (err == nil) != accepted {
			t.Errorf("%q: %v", folder, err)
		}
	}
	if (SkillRef{Root: "other", Folder: "x"}).Validate() == nil {
		t.Error("an unknown root passed")
	}
}
