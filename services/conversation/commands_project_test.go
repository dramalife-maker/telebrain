package conversation

import (
	"context"
	"testing"
	"time"

	memorycommand "telebrain/application/memory/command"
	memoryquery "telebrain/application/memory/query"
	memoryfake "telebrain/application/memory/unit_test/fake"
	projectcommand "telebrain/application/project/command"
	projectquery "telebrain/application/project/query"
	projectfake "telebrain/application/project/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/command"
	"telebrain/domain/project"
)

// recordingProjectSession records the /project switch and /system calls the commands hand to the brain.
type recordingProjectSession struct{ calls []string }

func (session *recordingProjectSession) SwitchProject(_ context.Context, chatID string, threadID *string, name string) string {
	session.calls = append(session.calls, "switch:"+chatID+"/"+threadText(threadID)+"/"+name)
	return "已切換到專案 " + name + " 並重建 session。"
}

func (session *recordingProjectSession) SetSystemPrompt(_ context.Context, chatID string, threadID *string, prompt string) string {
	session.calls = append(session.calls, "system:"+chatID+"/"+threadText(threadID)+"/"+prompt)
	return "system prompt 已更新。"
}

func threadText(threadID *string) string {
	if threadID == nil {
		return ""
	}
	return *threadID
}

func newProjectRunner(t *testing.T) (*Commands, *recordingProjectSession, *projectfake.Projects) {
	t.Helper()
	projects, publisher, session := projectfake.NewProjects(), &todofake.Publisher{}, &recordingProjectSession{}
	for _, draft := range []project.Draft{{Name: "beta", Enabled: true}, {Name: "alpha", Enabled: true}, {Name: "off"}} {
		if _, err := projects.Create(t.Context(), draft, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	memories := memoryfake.NewMemories()
	runner := NewCommands(&recordingReloader{}, &recordingSwitcher{}, session, nil, nil, &recordingChanges{},
		memorycommand.NewAddMemory(memories, publisher, time.Now), memorycommand.NewUpdateMemory(memories, publisher, time.Now),
		memorycommand.NewRemoveMemory(memories, publisher), memoryquery.NewListVisibleMemories(memories),
		ProjectCommands{
			List: projectquery.NewListProjects(projects), SetPrompt: projectcommand.NewSetProjectSystemPrompt(projects, publisher),
			Create: projectcommand.NewCreateProject(projects, publisher, time.Now), SetWritable: projectcommand.NewSetProjectWritable(projects, publisher),
			Remove: projectcommand.NewRemoveProject(projects, publisher),
		})
	return runner, session, projects
}

// Feature: /project switch 指令執行
//
//	Scenario: 已啟用的專案（不分大小寫）與 none 以該訊息的 chat 與 thread 切換，其餘回含可用專案的用法且不切換（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 啟用的專案 alpha、beta 與停用的 off
//	  When 在話題 11 送 /project switch ALPHA、在主聊天送 /project switch NONE，再送 nope、off、沒有名稱與兩個名稱
//	  Then 前兩個以正式名稱 alpha 與 none 呼叫切換並回其結果；後四個都回「用法：/project switch <名稱>|none」與「可用專案：alpha, beta」且沒有呼叫切換
func Test_Commands_ProjectSwitch(t *testing.T) {
	runner, session, _ := newProjectRunner(t)

	topic := runner.Run(t.Context(), topicMessage("/project switch ALPHA", "11"))
	none := runner.Run(t.Context(), topicMessage("/project switch NONE", ""))
	unknown := runner.Run(t.Context(), topicMessage("/project switch nope", ""))
	disabled := runner.Run(t.Context(), topicMessage("/project switch off", ""))
	missing := runner.Run(t.Context(), topicMessage("/project switch", ""))
	extra := runner.Run(t.Context(), topicMessage("/project switch alpha beta", ""))

	usage := command.ProjectSwitchUsage([]string{"alpha", "beta"})
	if topic != "已切換到專案 alpha 並重建 session。" || none != "已切換到專案 none 並重建 session。" {
		t.Fatalf("switch replies = %q, %q", topic, none)
	}
	if len(session.calls) != 2 || session.calls[0] != "switch:1001/11/alpha" || session.calls[1] != "switch:1001//none" {
		t.Fatalf("calls = %v", session.calls)
	}
	for _, reply := range []string{unknown, disabled, missing, extra} {
		if reply != usage {
			t.Fatalf("usage reply = %q, want %q", reply, usage)
		}
	}
}

// Feature: /project system 指令執行
//
//	Scenario: 設定與清除專案預設提示詞，名稱照使用者輸入回報；未知專案與缺少參數有固定回覆（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 專案 alpha
//	  When 送 /project system ALPHA <文字>、/project system alpha ""、/project system ghost x、/project system alpha
//	  Then 回「ALPHA 的 project system prompt 已設定。」「alpha 的 project system prompt 已清除。」「錯誤：找不到專案 "ghost"。」與用法；專案的提示詞先是文字、後被清除；沒有呼叫大腦
func Test_Commands_ProjectSystem(t *testing.T) {
	runner, session, projects := newProjectRunner(t)

	set := runner.Run(t.Context(), topicMessage("/project system ALPHA 先讀 README", ""))
	stored, _ := projects.Find(t.Context(), "alpha")
	cleared := runner.Run(t.Context(), topicMessage(`/project system alpha ""`, ""))
	after, _ := projects.Find(t.Context(), "alpha")
	unknown := runner.Run(t.Context(), topicMessage("/project system ghost x", ""))
	usage := runner.Run(t.Context(), topicMessage("/project system alpha", ""))

	if set != "ALPHA 的 project system prompt 已設定。" || cleared != "alpha 的 project system prompt 已清除。" {
		t.Fatalf("replies = %q, %q", set, cleared)
	}
	if stored.SystemPrompt == nil || *stored.SystemPrompt != "先讀 README" || after.SystemPrompt != nil {
		t.Fatalf("stored %v, after %v", stored.SystemPrompt, after.SystemPrompt)
	}
	if unknown != `錯誤：找不到專案 "ghost"。` || usage != command.ProjectSystemUsage || len(session.calls) != 0 {
		t.Fatalf("unknown %q, usage %q, calls %v", unknown, usage, session.calls)
	}
}

// Feature: /system 指令執行
//
//	Scenario: 設定與清除目前 chat 與 thread 的提示詞（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 一個指令執行器
//	  When 在話題 11 送 /system 請簡短，在主聊天送 /system
//	  Then 以該訊息的 chat 與 thread 呼叫大腦，文字為「請簡短」與空字串，並回大腦的結果
func Test_Commands_System(t *testing.T) {
	runner, session, _ := newProjectRunner(t)

	set := runner.Run(t.Context(), topicMessage("/system 請簡短", "11"))
	cleared := runner.Run(t.Context(), topicMessage("/system", ""))

	if set != "system prompt 已更新。" || cleared != "system prompt 已更新。" {
		t.Fatalf("replies = %q, %q", set, cleared)
	}
	if len(session.calls) != 2 || session.calls[0] != "system:1001/11/請簡短" || session.calls[1] != "system:1001//" {
		t.Fatalf("calls = %v", session.calls)
	}
}
