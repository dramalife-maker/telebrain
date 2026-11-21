package command_test

import (
	"strings"
	"testing"

	"telebrain/domain/command"
)

// Feature: 斜線指令解析
//
//	Scenario: 辨識以斜線開頭的訊息（go-commands-memory: Slash command parity）
//	  Given 各種文字
//	  When 呼叫 LooksLikeCommand
//	  Then 去掉開頭空白後以 / 開頭才是指令
func Test_LooksLikeCommand_Table(t *testing.T) {
	tests := map[string]bool{"/reset": true, "  /reset": true, "\n/help": true, "reset": false, "": false, "hi /reset": false}
	for text, want := range tests {
		if got := command.LooksLikeCommand(text); got != want {
			t.Fatalf("LooksLikeCommand(%q) = %v, want %v", text, got, want)
		}
	}
}

// Feature: 斜線指令解析
//
//	Scenario: 解析各指令與用法錯誤（go-commands-memory: Slash command parity）
//	  Given 管理員可能送出的指令文字
//	  When 呼叫 Parse
//	  Then /help、/start、/reset 與 /remember 的子指令解析成對應的指令；多餘或缺少的參數是用法錯誤；/reset@bot 與大小寫照 Rust 版處理
func Test_Parse_Table(t *testing.T) {
	tests := []struct {
		name string
		text string
		want command.Command
	}{
		{name: "help", text: "/help", want: command.Command{Kind: command.KindHelp}},
		{name: "start", text: "/start", want: command.Command{Kind: command.KindHelp}},
		{name: "reset", text: "/reset", want: command.Command{Kind: command.KindReset}},
		{name: "reset with bot name and capitals", text: "  /Reset@my_bot", want: command.Command{Kind: command.KindReset}},
		{name: "reset with arguments", text: "/reset now", want: command.Command{Kind: command.KindReset, IsUsage: true}},
		{name: "remember list", text: "/remember list", want: command.Command{Kind: command.KindRemember, Remember: command.Remember{Action: command.ActionList}}},
		{name: "remember list with arguments", text: "/remember list now", want: command.Command{Kind: command.KindRemember, IsUsage: true}},
		{name: "remember add", text: "/remember add 回覆要短", want: command.Command{Kind: command.KindRemember, Remember: command.Remember{Action: command.ActionAdd, Content: "回覆要短"}}},
		{name: "remember add several words", text: "/remember add  回覆  要 短 ", want: command.Command{Kind: command.KindRemember, Remember: command.Remember{Action: command.ActionAdd, Content: "回覆 要 短"}}},
		{name: "remember add global", text: "/remember add --global 全域規則", want: command.Command{Kind: command.KindRemember, Remember: command.Remember{Action: command.ActionAdd, Content: "全域規則", IsGlobal: true}}},
		{name: "remember add quoted", text: `/remember add "a b" 'c d'`, want: command.Command{Kind: command.KindRemember, Remember: command.Remember{Action: command.ActionAdd, Content: "a b c d"}}},
		{name: "remember add without text", text: "/remember add", want: command.Command{Kind: command.KindRemember, IsUsage: true}},
		{name: "remember add global without text", text: "/remember add --global", want: command.Command{Kind: command.KindRemember, IsUsage: true}},
		{name: "remember update", text: "/remember update 3 回覆要更短", want: command.Command{Kind: command.KindRemember, Remember: command.Remember{Action: command.ActionUpdate, ID: 3, Content: "回覆要更短"}}},
		{name: "remember update without text", text: "/remember update 3", want: command.Command{Kind: command.KindRemember, IsUsage: true}},
		{name: "remember update with a bad id", text: "/remember update x 文字", want: command.Command{Kind: command.KindRemember, IsUsage: true}},
		{name: "remember remove", text: "/remember remove 4", want: command.Command{Kind: command.KindRemember, Remember: command.Remember{Action: command.ActionRemove, ID: 4}}},
		{name: "remember remove without id", text: "/remember remove", want: command.Command{Kind: command.KindRemember, IsUsage: true}},
		{name: "remember remove with a bad id", text: "/remember remove abc", want: command.Command{Kind: command.KindRemember, IsUsage: true}},
		{name: "remember without action", text: "/remember", want: command.Command{Kind: command.KindRemember, IsUsage: true}},
		{name: "remember unknown action", text: "/remember nonsense", want: command.Command{Kind: command.KindRemember, IsUsage: true}},
		{name: "remember action in capitals", text: "/remember LIST", want: command.Command{Kind: command.KindRemember, Remember: command.Remember{Action: command.ActionList}}},
		{name: "known but not ported", text: "/task 做事", want: command.Command{Kind: command.KindUnsupported, Verb: "task"}},
		{name: "project list is not ported", text: "/project list", want: command.Command{Kind: command.KindUnsupported, Verb: "project"}},
		{name: "bare project is not ported", text: "/project", want: command.Command{Kind: command.KindUnsupported, Verb: "project"}},
		{name: "project switch", text: "/project switch alpha", want: command.Command{Kind: command.KindProjectSwitch, Project: "alpha"}},
		{name: "project switch in capitals with bot name", text: "/Project@my_bot SWITCH Alpha", want: command.Command{Kind: command.KindProjectSwitch, Project: "Alpha"}},
		{name: "project switch none", text: "/project switch none", want: command.Command{Kind: command.KindProjectSwitch, Project: "none"}},
		{name: "project switch without name", text: "/project switch", want: command.Command{Kind: command.KindProjectSwitch, IsUsage: true}},
		{name: "project switch with two names", text: "/project switch a b", want: command.Command{Kind: command.KindProjectSwitch, IsUsage: true}},
		{name: "project system", text: "/project system alpha 先讀 README", want: command.Command{Kind: command.KindProjectSystem, Project: "alpha", Text: "先讀 README"}},
		{name: "project system quoted text", text: `/project system alpha "a  b"`, want: command.Command{Kind: command.KindProjectSystem, Project: "alpha", Text: "a  b"}},
		{name: "project system empty text clears", text: `/project system alpha ""`, want: command.Command{Kind: command.KindProjectSystem, Project: "alpha"}},
		{name: "project system without text", text: "/project system alpha", want: command.Command{Kind: command.KindProjectSystem, IsUsage: true}},
		{name: "project system without name", text: "/project system", want: command.Command{Kind: command.KindProjectSystem, IsUsage: true}},
		{name: "system with text", text: "/system 不要動 migration", want: command.Command{Kind: command.KindSystem, Text: "不要動 migration"}},
		{name: "system without text clears", text: "/system", want: command.Command{Kind: command.KindSystem}},
		{name: "system with blank quotes clears", text: `/system " "`, want: command.Command{Kind: command.KindSystem}},
		{name: "unknown verb", text: "/whatever", want: command.Command{Kind: command.KindUnknown, Verb: "whatever"}},
		{name: "unbalanced quote", text: `/remember add "oops`, want: command.Command{Kind: command.KindBadQuote}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := command.Parse(testCase.text); got != testCase.want {
				t.Fatalf("Parse(%q) = %+v, want %+v", testCase.text, got, testCase.want)
			}
		})
	}
}

// Feature: 斜線指令文字
//
//	Scenario: 指令說明與用法文字與 Rust 版一致（go-commands-memory: Slash command parity）
//	  Given 內建的說明與用法常數
//	  When 讀取它們
//	  Then 說明列出 /reset 與 /remember 的各子指令；用法文字固定
func Test_Texts(t *testing.T) {
	for _, want := range []string{"可用指令：", "/reset\n  重載目前 chat/thread 對應的 session", "/remember add [--global] <文字>", "/remember remove <id>", "其他訊息都會交給我。"} {
		if !strings.Contains(command.Usage(), want) {
			t.Fatalf("help text lacks %q", want)
		}
	}
	if command.ResetUsage != "用法：/reset" || command.RememberUsage != "用法：/remember add [--global] <文字> | list | update <id> <文字> | remove <id>" {
		t.Fatalf("usage texts: %q, %q", command.ResetUsage, command.RememberUsage)
	}
	if got := command.UnknownReply("whatever"); !strings.HasPrefix(got, "不認得的指令 /whatever。\n\n可用指令：") {
		t.Fatalf("UnknownReply = %q", got)
	}
}

// Feature: /project 用法文字
//
//	Scenario: 切換用法列出可用專案並排序，沒有專案時寫（沒有）（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 專案名稱 [beta alpha] 與空清單
//	  When 取得 /project switch 的用法
//	  Then 「用法：/project switch <名稱>|none」後接「可用專案：alpha, beta」或「可用專案：（沒有）」
func Test_ProjectSwitchUsage(t *testing.T) {
	withNames := command.ProjectSwitchUsage([]string{"beta", "alpha"})
	withoutNames := command.ProjectSwitchUsage(nil)

	if withNames != "用法：/project switch <名稱>|none\n可用專案：alpha, beta" || withoutNames != "用法：/project switch <名稱>|none\n可用專案：（沒有）" {
		t.Fatalf("usage = %q / %q", withNames, withoutNames)
	}
	if command.ProjectSystemUsage != "用法：/project system <名稱> <文字>" {
		t.Fatalf("system usage = %q", command.ProjectSystemUsage)
	}
}
