package conversation

import (
	"strings"
	"testing"

	"telebrain/domain/command"
)

// Feature: 移除的指令
//
//	Scenario: /project switch 與 /project system 回未知動作，不碰任何 session（go-project-system-prompt: Project switch and system prompt command parity）
//	  Given 專案 alpha、beta、off
//	  When 送 /project switch alpha 與 /project system alpha 先讀 README
//	  Then 各回「不認得的動作」加說明；沒有呼叫大腦
//
// spectra-scenario: go-project-system-prompt / Removed project commands
func Test_Commands_RemovedProjectActions(t *testing.T) {
	runner, session, _ := newProjectRunner(t)

	switched := runner.Run(t.Context(), topicMessage("/project switch alpha", ""))
	prompted := runner.Run(t.Context(), topicMessage("/project system alpha 先讀 README", ""))

	if switched != "不認得的動作 \"switch\"。\n\n"+command.Usage() || prompted != "不認得的動作 \"system\"。\n\n"+command.Usage() || len(session.calls) != 0 {
		t.Fatalf("switch %q, system %q, calls %v", switched, prompted, session.calls)
	}
}

// Feature: 移除的指令
//
//	Scenario: /task 回未知指令，說明不再列出移除的指令，/close 與 /project list 仍在（task-project-routing 移除）
//	  Given 一個指令執行器
//	  When 送 /task 修 bug 與 /help
//	  Then /task 回未知指令；說明沒有 /task、/project switch、/project system，仍有 /close 與 /project list
func Test_Commands_RemovedTask(t *testing.T) {
	runner, session := newTopicRunner(t)

	task := runner.Run(t.Context(), topicMessage("/task 修 bug", ""))
	help := runner.Run(t.Context(), topicMessage("/help", ""))

	if task != command.UnknownReply("task") || len(session.calls) != 0 {
		t.Fatalf("task %q, calls %v", task, session.calls)
	}
	for _, removed := range []string{"/task", "/project switch", "/project system"} {
		if strings.Contains(help, removed) {
			t.Errorf("help still lists %s", removed)
		}
	}
	if !strings.Contains(help, "/close") || !strings.Contains(help, "/project list") {
		t.Errorf("help lost a command:\n%s", help)
	}
}
