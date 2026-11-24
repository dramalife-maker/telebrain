package command_test

import (
	"testing"

	"telebrain/domain/command"
)

// Feature: /project 管理子命令解析
//
//	Scenario: list、add、writable、remove 與未知動作的解析和用法錯誤（go-project-commands: Project management command parity）
//	  Given 管理員可能送出的 /project 文字
//	  When 解析
//	  Then list 忽略多餘參數；add 的 --writable 可在任何位置、路徑可含空白、少於兩個參數是用法錯誤；writable 只接受名稱加 on／off（不分大小寫）；remove 只接受一個名稱；不認得的動作帶小寫動作名；只有 /project 回說明
func Test_Parse_ProjectManagement_Table(t *testing.T) {
	tests := []struct {
		name string
		text string
		want command.Command
	}{
		{name: "bare project is the help", text: "/project", want: command.Command{Kind: command.KindHelp}},
		{name: "list", text: "/project list", want: command.Command{Kind: command.KindProjectList}},
		{name: "list in capitals with extra words", text: "/Project@my_bot LIST all", want: command.Command{Kind: command.KindProjectList}},
		{name: "add", text: "/project add demo /srv/demo", want: command.Command{Kind: command.KindProjectAdd, Project: "demo", Path: "/srv/demo"}},
		{name: "add writable flag last", text: "/project add demo /srv/demo --writable", want: command.Command{Kind: command.KindProjectAdd, Project: "demo", Path: "/srv/demo", Writable: true}},
		{name: "add writable flag first", text: "/project add --writable demo /srv/demo", want: command.Command{Kind: command.KindProjectAdd, Project: "demo", Path: "/srv/demo", Writable: true}},
		{name: "add path with spaces", text: "/project add demo /srv/my demo", want: command.Command{Kind: command.KindProjectAdd, Project: "demo", Path: "/srv/my demo"}},
		{name: "add quoted path", text: `/project add demo "C:\My Projects\demo"`, want: command.Command{Kind: command.KindProjectAdd, Project: "demo", Path: `C:\My Projects\demo`}},
		{name: "add without path", text: "/project add demo", want: command.Command{Kind: command.KindProjectAdd, IsUsage: true}},
		{name: "add with only the flag and a name", text: "/project add demo --writable", want: command.Command{Kind: command.KindProjectAdd, IsUsage: true}},
		{name: "add without anything", text: "/project add", want: command.Command{Kind: command.KindProjectAdd, IsUsage: true}},
		{name: "writable on", text: "/project writable demo on", want: command.Command{Kind: command.KindProjectWritable, Project: "demo", Writable: true}},
		{name: "writable off in capitals", text: "/project writable demo OFF", want: command.Command{Kind: command.KindProjectWritable, Project: "demo"}},
		{name: "writable with a bad value", text: "/project writable demo maybe", want: command.Command{Kind: command.KindProjectWritable, IsUsage: true}},
		{name: "writable without a value", text: "/project writable demo", want: command.Command{Kind: command.KindProjectWritable, IsUsage: true}},
		{name: "writable with extra words", text: "/project writable demo on now", want: command.Command{Kind: command.KindProjectWritable, IsUsage: true}},
		{name: "remove", text: "/project remove demo", want: command.Command{Kind: command.KindProjectRemove, Project: "demo"}},
		{name: "remove without a name", text: "/project remove", want: command.Command{Kind: command.KindProjectRemove, IsUsage: true}},
		{name: "remove with two names", text: "/project remove a b", want: command.Command{Kind: command.KindProjectRemove, IsUsage: true}},
		{name: "unknown action", text: "/project Frobnicate demo", want: command.Command{Kind: command.KindProjectUnknown, Text: "frobnicate"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := command.Parse(testCase.text); got != testCase.want {
				t.Fatalf("Parse(%q) = %+v, want %+v", testCase.text, got, testCase.want)
			}
		})
	}
}

// Feature: /project 用法文字
//
//	Scenario: 三個子命令的用法文字與 Rust 版一致（go-project-commands: Project management command parity）
//	  Given 內建的用法常數
//	  When 讀取它們
//	  Then 文字固定
func Test_ProjectManagementUsageTexts(t *testing.T) {
	if command.ProjectAddUsage != "用法：/project add <名稱> <路徑> [--writable]" ||
		command.ProjectWritableUsage != "用法：/project writable <名稱> on|off" ||
		command.ProjectRemoveUsage != "用法：/project remove <名稱>" {
		t.Fatalf("usages = %q %q %q", command.ProjectAddUsage, command.ProjectWritableUsage, command.ProjectRemoveUsage)
	}
}
