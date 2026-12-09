package conversation

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	memorycommand "telebrain/application/memory/command"
	memoryquery "telebrain/application/memory/query"
	memoryfake "telebrain/application/memory/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/chat"
	"telebrain/domain/command"
	"telebrain/domain/memory"
)

type recordingReloader struct {
	calls []string
}

func (reloader *recordingReloader) Reload(_ context.Context, chatID string, threadID *string) string {
	thread := ""
	if threadID != nil {
		thread = *threadID
	}
	reloader.calls = append(reloader.calls, chatID+"/"+thread)
	return "助理 session 已重載。"
}

func newRunner(t *testing.T) (*Commands, *recordingReloader, *memoryfake.Memories) {
	t.Helper()
	repository, publisher := memoryfake.NewMemories(), &todofake.Publisher{}
	reloader := &recordingReloader{}
	runner := NewCommands(reloader, &recordingSwitcher{}, nil, nil, nil, &recordingChanges{},
		memorycommand.NewAddMemory(repository, publisher, time.Now), memorycommand.NewUpdateMemory(repository, publisher, time.Now),
		memorycommand.NewRemoveMemory(repository, publisher), memoryquery.NewListVisibleMemories(repository), ProjectCommands{})
	return runner, reloader, repository
}

func topicMessage(text, threadID string) chat.IncomingMessage {
	message := chat.IncomingMessage{ConversationID: "1001", Text: text}
	if threadID != "" {
		message.ThreadID = &threadID
	}
	return message
}

// Feature: 斜線指令執行
//
//	Scenario: /help、/start 回說明，/reset 重載當下的 chat 與 thread（go-commands-memory: Slash command parity）
//	  Given 一個指令執行器
//	  When 送出 /help、/start、主聊天的 /reset、話題 11 的 /reset、帶多餘參數的 /reset
//	  Then /help 與 /start 回完整說明；/reset 以該訊息的 chat 與 thread 呼叫重載並回其結果；多餘參數回用法且不重載
func Test_Commands_HelpAndReset(t *testing.T) {
	runner, reloader, _ := newRunner(t)

	help := runner.Run(t.Context(), topicMessage("/help", ""))
	start := runner.Run(t.Context(), topicMessage("/start", ""))
	mainReset := runner.Run(t.Context(), topicMessage("/reset", ""))
	topicReset := runner.Run(t.Context(), topicMessage("/reset", "11"))
	usage := runner.Run(t.Context(), topicMessage("/reset now", ""))

	if help != command.Usage() || start != command.Usage() {
		t.Fatalf("help = %q, start = %q", help, start)
	}
	if mainReset != "助理 session 已重載。" || topicReset != "助理 session 已重載。" || usage != "用法：/reset" {
		t.Fatalf("replies: %q %q %q", mainReset, topicReset, usage)
	}
	if strings.Join(reloader.calls, ",") != "1001/,1001/11" {
		t.Fatalf("reload calls = %v", reloader.calls)
	}
}

// Feature: 斜線指令執行
//
//	Scenario: /remember 新增、列出、更新、刪除與範圍（go-commands-memory: Slash command parity）
//	  Given 話題 11 與話題 12 的指令
//	  When 在話題 11 新增話題記憶與 --global 記憶、在話題 12 新增一筆，再在話題 11 列出、更新、刪除
//	  Then 回覆文字與 Rust 版相同；話題記憶綁寫入的 chat 與 thread；列表含全域（標示）與話題 11 的、不含話題 12 的；範圍外的 id 與不存在的 id 同樣回找不到；全域 id 因可見而可更新
func Test_Commands_Remember_Lifecycle(t *testing.T) {
	runner, _, repository := newRunner(t)
	run := func(text, threadID string) string { return runner.Run(t.Context(), topicMessage(text, threadID)) }

	added := run("/remember add 回覆要短", "11")
	global := run("/remember add --global 全域規則", "11")
	other := run("/remember add 另一個話題的事", "12")
	stored, _ := repository.Get(t.Context(), 1)
	globalStored, _ := repository.Get(t.Context(), 2)
	list := run("/remember list", "11")
	updated := run("/remember update 1 回覆要更短", "11")
	updatedGlobal := run("/remember update 2 全域改過", "11")
	hidden := run(fmt.Sprintf("/remember update %d 新內容", 3), "11")
	hiddenRemove := run("/remember remove 3", "11")
	unknown := run("/remember remove 99", "11")
	removed := run("/remember remove 1", "11")
	empty := run("/remember list", "13")

	if added != "已新增長期記憶 M-1：回覆要短" || global != "已新增長期記憶 M-2：全域規則" || other != "已新增長期記憶 M-3：另一個話題的事" {
		t.Fatalf("add replies: %q %q %q", added, global, other)
	}
	if !stored.Scope.Equal(memory.Scope{ChatID: text("1001"), ThreadID: text("11")}) || !globalStored.IsGlobal() {
		t.Fatalf("scopes: %+v %+v", stored.Scope, globalStored.Scope)
	}
	if list != "M-1: 回覆要短\nM-2: [全域] 全域規則" {
		t.Fatalf("list = %q", list)
	}
	if updated != "已更新長期記憶 M-1：回覆要更短" || updatedGlobal != "已更新長期記憶 M-2：全域改過" {
		t.Fatalf("update replies: %q %q", updated, updatedGlobal)
	}
	if hidden != "錯誤：找不到長期記憶 M-3。" || hiddenRemove != "錯誤：找不到長期記憶 M-3。" || unknown != "錯誤：找不到長期記憶 M-99。" {
		t.Fatalf("hidden: %q %q %q", hidden, hiddenRemove, unknown)
	}
	if removed != "已刪除長期記憶 M-1。" || empty != "M-2: [全域] 全域改過" {
		t.Fatalf("removed = %q, list from a topic with only the global one = %q", removed, empty)
	}
}

// Feature: 斜線指令執行
//
//	Scenario: /remember 的寫入錯誤與用法（go-commands-memory: Slash command parity）
//	  Given 全域範圍已滿 100 筆
//	  When 新增過長內容、新增已滿範圍、沒有文字的 add、沒有編號的 remove、沒有任何記憶時列出
//	  Then 各回 Rust 版的固定文字，用法錯誤回用法說明
func Test_Commands_Remember_ErrorsAndUsage(t *testing.T) {
	runner, _, repository := newRunner(t)
	for range memory.MaxCount {
		_, _ = repository.Insert(t.Context(), memory.Memory{Content: "全域", Scope: memory.Scope{}}, time.Now())
	}
	run := func(text string) string { return runner.Run(t.Context(), topicMessage(text, "")) }

	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "too long", got: run("/remember add " + strings.Repeat("字", memory.MaxChars+1)), want: "錯誤：單筆記憶最多 1200 字。"},
		{name: "scope full", got: run("/remember add --global 第 101 筆"), want: "錯誤：長期記憶已達上限 100 筆，請先 /remember remove。"},
		{name: "add without text", got: run("/remember add"), want: command.RememberUsage},
		{name: "remove without id", got: run("/remember remove"), want: command.RememberUsage},
		{name: "no verb action", got: run("/remember"), want: command.RememberUsage},
	}
	for _, testCase := range tests {
		if testCase.got != testCase.want {
			t.Fatalf("%s: got %q, want %q", testCase.name, testCase.got, testCase.want)
		}
	}
	emptyRunner, _, _ := newRunner(t)
	if got := emptyRunner.Run(t.Context(), topicMessage("/remember list", "")); got != "目前沒有長期記憶。" {
		t.Fatalf("empty list = %q", got)
	}
}

// Feature: 斜線指令執行
//
//	Scenario: 還沒搬過來與不認得的指令（go-commands-memory: Slash command parity）
//	  Given 一個指令執行器
//	  When 送出 /project frob、不認得的 /whatever、引號沒收尾的指令
//	  Then /project frob 回不認得的動作；不認得的回 Rust 版的「不認得的指令」加說明；引號錯誤回解析失敗文字
func Test_Commands_UnsupportedUnknownAndBadQuote(t *testing.T) {
	runner, _, _ := newRunner(t)

	unknownAction := runner.Run(t.Context(), topicMessage("/project frob", ""))
	unknown := runner.Run(t.Context(), topicMessage("/whatever", ""))
	badQuote := runner.Run(t.Context(), topicMessage(`/remember add "oops`, ""))

	if unknownAction != "不認得的動作 \"frob\"。\n\n"+command.Usage() || unknown != command.UnknownReply("whatever") || badQuote != command.BadQuoteReply {
		t.Fatalf("replies: %q %q %q", unknownAction, unknown, badQuote)
	}
}

func text(value string) *string { return &value }

// Feature: 斜線指令執行
//
//	Scenario: /remember update|remove 接受 M-N、m-N、#N 與數字；別種編號回錯誤且不動記憶（entity-id-prefix: Id inputs accept prefixed and bare forms）
//	  Given 話題 11 的三筆記憶
//	  When 以 M-1 更新、以 #2 與 3 刪除，再以 S-1、T-1 更新與刪除
//	  Then 前者成功；後者回「錯誤：S-1 是排程編號，這裡要記憶編號（M-…）」等，記憶沒變
//
// spectra-scenario: entity-id-prefix / Id inputs accept prefixed and bare forms
func Test_Commands_Remember_AcceptsPrefixedIDs(t *testing.T) {
	runner, _, repository := newRunner(t)
	run := func(text string) string { return runner.Run(t.Context(), topicMessage(text, "11")) }
	for _, content := range []string{"一", "二", "三"} {
		run("/remember add " + content)
	}

	updated := run("/remember update M-1 一改")
	removedHash := run("/remember remove #2")
	removedBare := run("/remember remove 3")
	refusedRemove := run("/remember remove S-1")
	refusedUpdate := run("/remember update T-1 不該改")

	stored, _ := repository.Get(t.Context(), 1)
	if updated != "已更新長期記憶 M-1：一改" || removedHash != "已刪除長期記憶 M-2。" || removedBare != "已刪除長期記憶 M-3。" {
		t.Fatalf("updated %q, removed %q %q", updated, removedHash, removedBare)
	}
	if refusedRemove != "錯誤：S-1 是排程編號，這裡要記憶編號（M-…）" || refusedUpdate != "錯誤：T-1 是待辦編號，這裡要記憶編號（M-…）" || stored.Content != "一改" {
		t.Fatalf("refused %q %q, memory 1 = %+v", refusedRemove, refusedUpdate, stored)
	}
}
