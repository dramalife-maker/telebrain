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
	"telebrain/domain/project"
)

// recordingProjectSession records the /system calls the commands hand to the brain.
type recordingProjectSession struct{ calls []string }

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
			List: projectquery.NewListProjects(projects), Create: projectcommand.NewCreateProject(projects, publisher, time.Now), SetWritable: projectcommand.NewSetProjectWritable(projects, publisher),
			Remove: projectcommand.NewRemoveProject(projects, publisher),
		})
	return runner, session, projects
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
