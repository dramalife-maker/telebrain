package conversation

import (
	"path/filepath"
	"strings"
	"testing"

	"telebrain/domain/command"
)

const (
	readOnlyHint = "  唯讀：agent 只能讀跟分析。要放開用 `project writable`。"
	writableHint = "  可寫：agent 可以改檔也可以跑任意指令。"
	resetHint    = "\n若助理還記得舊權限，打 /reset 清脈絡。"
)

// Feature: /project list／add／writable／remove 指令執行
//
//	Scenario: 回覆文字與資料效果比照 Rust 版（go-project-commands: Project management command parity）
//	  Given 專案 beta、alpha（啟用）與 off（停用）
//	  When 依序送 list、add（含 --writable、重複名稱、壞路徑、空名稱、缺參數）、writable（含壞值與未知專案）、remove（含未知專案與缺參數）與未知動作
//	  Then list 依名稱排序並標示停用；add 回「已註冊 名稱 → 絕對路徑」加唯讀或可寫說明，重複、壞路徑與空名稱回「錯誤：…」，缺參數回用法；writable 回「<名稱> 現在可寫——…」或「現在唯讀。」加 /reset 提示（名稱照輸入），旗標確實改變；remove 回「已移除 名稱。…」且專案消失，找不到回「錯誤：找不到專案 "名稱"。」；未知動作回「不認得的動作」加說明
func Test_Commands_ProjectManagement_Table(t *testing.T) {
	runner, _, projects := newProjectRunner(t)
	directory, other := t.TempDir(), t.TempDir()
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		t.Fatal(err)
	}
	otherResolved, err := filepath.EvalSymlinks(other)
	if err != nil {
		t.Fatal(err)
	}
	run := func(text string) string { return runner.Run(t.Context(), topicMessage(text, "")) }

	list := run("/project list")
	addReadOnly := run("/project add demo " + directory)
	addWritable := run("/project add --writable team " + other)
	duplicate := run("/project add DEMO " + directory)
	missingPath := filepath.Join(directory, "nope")
	badPath := run("/project add ghost " + missingPath)
	blankName := run(`/project add " " ` + directory)
	usageAdd := run("/project add demo")
	writableOn := run("/project writable DEMO on")
	demoAfterOn, _ := projects.Find(t.Context(), "demo")
	writableOff := run("/project writable demo off")
	demoAfterOff, _ := projects.Find(t.Context(), "demo")
	usageWritable := run("/project writable demo maybe")
	unknownWritable := run("/project writable ghost on")
	removed := run("/project remove TEAM")
	teamAfterRemove, _ := projects.Find(t.Context(), "team")
	unknownRemove := run("/project remove ghost")
	usageRemove := run("/project remove")
	unknownAction := run("/project Frobnicate")

	checks := []struct{ name, got, want string }{
		{"add read-only", addReadOnly, "已註冊 demo → " + resolved + "\n" + readOnlyHint},
		{"add writable", addWritable, "已註冊 team → " + otherResolved + "\n" + writableHint},
		{"add duplicate", duplicate, `錯誤：已經有一個專案叫 "DEMO" 了。`},
		{"add bad path", badPath, "錯誤：" + missingPath + " 不是一個存在的目錄。"},
		{"add blank name", blankName, "錯誤：name 不能是空的。"},
		{"add usage", usageAdd, command.ProjectAddUsage},
		{"writable on", writableOn, "DEMO 現在可寫——agent 在這個專案裡可以改檔並執行任意指令。" + resetHint},
		{"writable off", writableOff, "demo 現在唯讀。" + resetHint},
		{"writable usage", usageWritable, command.ProjectWritableUsage},
		{"writable unknown", unknownWritable, `錯誤：找不到專案 "ghost"。`},
		{"remove", removed, "已移除 TEAM。相關的排程下次觸發時會自動停用。"},
		{"remove unknown", unknownRemove, `錯誤：找不到專案 "ghost"。`},
		{"remove usage", usageRemove, command.ProjectRemoveUsage},
		{"unknown action", unknownAction, "不認得的動作 \"frobnicate\"。\n\n" + command.Usage()},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s:\n got %q\nwant %q", check.name, check.got, check.want)
		}
	}
	lines := strings.Split(list, "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "alpha ") || !strings.HasPrefix(lines[1], "beta ") ||
		!strings.HasPrefix(lines[2], "off ") || !strings.Contains(lines[2], " 唯讀 [停用]") || strings.Contains(lines[0], "[停用]") {
		t.Fatalf("list = %q", list)
	}
	if demoAfterOn == nil || !demoAfterOn.Writable || demoAfterOff == nil || demoAfterOff.Writable || teamAfterRemove != nil {
		t.Fatalf("demo after on %+v, after off %+v, team after remove %+v", demoAfterOn, demoAfterOff, teamAfterRemove)
	}
}

// Feature: /project list 指令執行
//
//	Scenario: 沒有專案時回固定句（go-project-commands: Project management command parity）
//	  Given 專案都被移除了
//	  When 送 /project list
//	  Then 回「還沒有註冊任何專案。」
func Test_Commands_ProjectList_Empty(t *testing.T) {
	runner, _, _ := newProjectRunner(t)
	for _, name := range []string{"alpha", "beta", "off"} {
		_ = runner.Run(t.Context(), topicMessage("/project remove "+name, ""))
	}

	if got := runner.Run(t.Context(), topicMessage("/project list", "")); got != "還沒有註冊任何專案。" {
		t.Fatalf("list = %q", got)
	}
}
