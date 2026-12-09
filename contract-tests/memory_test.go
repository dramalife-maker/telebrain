package contracttests

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
	"telebrain/contract-tests/internal/mcpclient"
)

// Limits of the memory store; the same numbers the Rust executable enforces.
const (
	memoryMaxChars = 1200
	memoryMaxCount = 100
)

var memoryIDPattern = regexp.MustCompile(`M-(\d+)`)

// replyID returns the memory id a confirmation such as "已新增長期記憶 M-3：…" names.
func replyID(t *testing.T, reply string) int64 {
	t.Helper()
	match := memoryIDPattern.FindStringSubmatch(reply)
	if match == nil {
		t.Fatalf("no memory id in %q", reply)
	}
	id, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// findMemory returns the stored memory with id, or nil.
func findMemory(memories []harness.Memory, id int64) *harness.Memory {
	for index := range memories {
		if memories[index].ID == id {
			return &memories[index]
		}
	}
	return nil
}

func isScopedTo(memory *harness.Memory, chatID, threadID string) bool {
	if memory == nil || memory.IsGlobal || memory.ChatID == nil || *memory.ChatID != chatID {
		return false
	}
	if threadID == "" {
		return memory.ThreadID == nil
	}
	return memory.ThreadID != nil && *memory.ThreadID == threadID
}

// Feature: 長期記憶指令
//
//	Scenario: /remember 新增、列出、更新、刪除，且只看得到全域與自己的 chat/thread
//	  Given 運作中的實例；話題 11 與 12 是同一個聊天室的兩個話題
//	  When 管理員在話題 11 新增一筆話題記憶與一筆 --global 記憶，在話題 12 新增一筆；在話題 11 列出、更新、刪除
//	  Then 新增回覆帶新 id，話題記憶綁寫入的 chat 與 thread、全域記憶範圍為空；列表含全域（標示全域）與話題 11 的記憶、不含話題 12 的；更新只改內容不改範圍；刪除移除該列；指令沒有轉給 agent
//
//	對應 openspec explicit-long-term-memory: User can manage memories via /remember；
//	Memory entries carry a chat/thread scope
func Test_Remember_Commands_ManageVisibleMemories(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "User can manage memories via /remember")
	verifies(t, "explicit-long-term-memory", "Memory entries carry a chat/thread scope")
	ctx, inst := startInstance(t)
	chat := strconv.FormatInt(inst.ChatID, 10)

	ownID := replyID(t, commandReply(t, inst, firstTopic, "/remember add 回覆要短"))
	globalID := replyID(t, commandReply(t, inst, firstTopic, "/remember add --global 全域規則"))
	otherID := replyID(t, commandReply(t, inst, secondTopic, "/remember add 另一個話題的事"))
	stored := inst.ListMemories(ctx, t)
	if own := findMemory(stored, ownID); !isScopedTo(own, chat, harness.ThreadText(firstTopic)) || own.Content != "回覆要短" {
		t.Fatalf("thread-scoped memory = %+v", own)
	}
	if global := findMemory(stored, globalID); global == nil || !global.IsGlobal || global.ChatID != nil || global.ThreadID != nil {
		t.Fatalf("global memory = %+v", global)
	}

	list := commandReply(t, inst, firstTopic, "/remember list")
	if !strings.Contains(list, fmt.Sprintf("M-%d: 回覆要短", ownID)) || !strings.Contains(list, fmt.Sprintf("M-%d: [全域] 全域規則", globalID)) ||
		strings.Contains(list, "另一個話題的事") {
		t.Fatalf("list from the first topic:\n%s", list)
	}

	updated := commandReply(t, inst, firstTopic, fmt.Sprintf("/remember update %d 回覆要更短", ownID))
	if !strings.Contains(updated, "已更新長期記憶") || !strings.Contains(updated, "回覆要更短") {
		t.Fatalf("update reply = %q", updated)
	}
	if own := findMemory(inst.ListMemories(ctx, t), ownID); !isScopedTo(own, chat, harness.ThreadText(firstTopic)) || own.Content != "回覆要更短" {
		t.Fatalf("memory after update = %+v", own)
	}
	removed := commandReply(t, inst, firstTopic, fmt.Sprintf("/remember remove %d", ownID))
	if !strings.Contains(removed, "已刪除長期記憶") || findMemory(inst.ListMemories(ctx, t), ownID) != nil {
		t.Fatalf("remove reply = %q, memories = %+v", removed, inst.ListMemories(ctx, t))
	}
	if findMemory(inst.ListMemories(ctx, t), otherID) == nil {
		t.Fatal("the other topic's memory disappeared")
	}
	if prompts := inst.Agent.ListPrompts(); len(prompts) != 0 {
		t.Fatalf("a /remember command reached the agent: %v", prompts)
	}
}

// Feature: 長期記憶指令
//
//	Scenario: 範圍外或不存在的 id 一律回找不到，內容與列都不變
//	  Given 話題 12 的一筆記憶與一筆全域記憶
//	  When 管理員在話題 11 對話題 12 的 id 與不存在的 id 執行 update 與 remove，並對全域 id 執行 update
//	  Then 範圍外與不存在的 id 回相同格式的「找不到長期記憶」錯誤且不改任何列；全域 id 因在列表可見而可更新
//
//	對應 openspec explicit-long-term-memory: User can manage memories via /remember
func Test_Remember_Commands_RejectInvisibleIDs(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "User can manage memories via /remember")
	ctx, inst := startInstance(t)
	chat := strconv.FormatInt(inst.ChatID, 10)
	otherID := inst.AddMemory(ctx, t, "另一個話題的事", chat, harness.ThreadText(secondTopic))
	globalID := inst.AddMemory(ctx, t, "全域規則", "", "")
	const unknownID = int64(9999)

	for _, id := range []int64{otherID, unknownID} {
		wantError := fmt.Sprintf("錯誤：找不到長期記憶 M-%d。", id)
		if got := commandReply(t, inst, firstTopic, fmt.Sprintf("/remember update %d 新內容", id)); got != wantError {
			t.Fatalf("update M-%d reply = %q, want %q", id, got, wantError)
		}
		if got := commandReply(t, inst, firstTopic, fmt.Sprintf("/remember remove %d", id)); got != wantError {
			t.Fatalf("remove M-%d reply = %q, want %q", id, got, wantError)
		}
	}
	if other := findMemory(inst.ListMemories(ctx, t), otherID); !isScopedTo(other, chat, harness.ThreadText(secondTopic)) || other.Content != "另一個話題的事" {
		t.Fatalf("out-of-scope memory changed: %+v", other)
	}

	updated := commandReply(t, inst, firstTopic, fmt.Sprintf("/remember update %d 全域規則改過", globalID))
	if !strings.Contains(updated, "已更新長期記憶") {
		t.Fatalf("global update reply = %q", updated)
	}
	if global := findMemory(inst.ListMemories(ctx, t), globalID); global == nil || !global.IsGlobal || global.Content != "全域規則改過" {
		t.Fatalf("global memory after update = %+v", global)
	}
}

// Feature: 長期記憶指令
//
//	Scenario: 用法錯誤回用法說明且不改資料
//	  Given 運作中的實例
//	  When 管理員送出沒有文字的 /remember add、沒有編號的 /remember remove、不認得的子指令
//	  Then 每個都回用法說明，記憶表維持空
//
//	對應 openspec explicit-long-term-memory: User can manage memories via /remember
func Test_Remember_Commands_ReportUsage_Table(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "User can manage memories via /remember")
	ctx, inst := startInstance(t)
	const usage = "用法：/remember add [--global] <文字> | list | update <id> <文字> | remove <id>"

	for _, command := range []string{"/remember add", "/remember add --global", "/remember remove", "/remember remove abc", "/remember update 1", "/remember nonsense"} {
		t.Run(command, func(t *testing.T) {
			if got := commandReply(t, inst, 0, command); got != usage {
				t.Fatalf("reply = %q, want %q", got, usage)
			}
		})
	}
	if memories := inst.ListMemories(ctx, t); len(memories) != 0 {
		t.Fatalf("memories = %+v, want none", memories)
	}
}

// callMemoryTool calls an MCP memory tool as the session of chat 1001 and the given topic (0 is no topic).
func callMemoryTool(ctx context.Context, t *testing.T, inst *harness.Instance, client *mcpclient.Client, tool string, threadID int64, arguments map[string]any) string {
	t.Helper()
	arguments["chat_id"] = strconv.FormatInt(inst.ChatID, 10)
	if threadID != 0 {
		arguments["thread_id"] = harness.ThreadText(threadID)
	}
	return inst.CallTool(ctx, t, client, tool, arguments)
}

// Feature: 大腦記憶工具
//
//	Scenario: 大腦只能新增、列出、更新、刪除自己 chat/thread 的記憶
//	  Given 一筆全域記憶與一筆話題 12 的記憶，MCP 客戶端以話題 11 的身分呼叫
//	  When 呼叫 memory_add、memory_list、memory_update、memory_remove，並對全域與話題 12 的 id 呼叫 update 與 remove
//	  Then add 綁呼叫者的 chat 與 thread 並回新 id；list 含全域（標示全域）與自己的、不含話題 12 的；update 只改自己的內容、不改範圍；全域與他人的 id 回與不存在相同的找不到錯誤且列不變；remove 只刪自己的
//
//	對應 openspec explicit-long-term-memory: Brain can manage memories via MCP tools；
//	Memory entries carry a chat/thread scope
func Test_MemoryTools_ManageOwnScopeOnly(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "Brain can manage memories via MCP tools")
	verifies(t, "explicit-long-term-memory", "Memory entries carry a chat/thread scope")
	ctx, inst := startInstance(t)
	client := inst.NewMCPClient(ctx, t)
	chat := strconv.FormatInt(inst.ChatID, 10)
	globalID := inst.AddMemory(ctx, t, "全域規則", "", "")
	otherID := inst.AddMemory(ctx, t, "另一個話題的事", chat, harness.ThreadText(secondTopic))

	added := callMemoryTool(ctx, t, inst, client, "memory_add", firstTopic, map[string]any{"content": "回覆要短"})
	ownID := replyID(t, added)
	if !strings.Contains(added, "已新增長期記憶") || !isScopedTo(findMemory(inst.ListMemories(ctx, t), ownID), chat, harness.ThreadText(firstTopic)) {
		t.Fatalf("memory_add result %q, memories %+v", added, inst.ListMemories(ctx, t))
	}
	mainID := replyID(t, callMemoryTool(ctx, t, inst, client, "memory_add", 0, map[string]any{"content": "主聊天的事"}))
	if !isScopedTo(findMemory(inst.ListMemories(ctx, t), mainID), chat, "") {
		t.Fatalf("memory added without a topic = %+v", findMemory(inst.ListMemories(ctx, t), mainID))
	}

	listed := callMemoryTool(ctx, t, inst, client, "memory_list", firstTopic, map[string]any{})
	if !strings.Contains(listed, fmt.Sprintf("M-%d 回覆要短", ownID)) || !strings.Contains(listed, fmt.Sprintf("M-%d [全域] 全域規則", globalID)) ||
		strings.Contains(listed, "另一個話題的事") || strings.Contains(listed, "主聊天的事") {
		t.Fatalf("memory_list result:\n%s", listed)
	}

	updated := callMemoryTool(ctx, t, inst, client, "memory_update", firstTopic, map[string]any{"memory_id": ownID, "content": "回覆要更短"})
	if !strings.Contains(updated, "已更新長期記憶") {
		t.Fatalf("memory_update result = %q", updated)
	}
	if own := findMemory(inst.ListMemories(ctx, t), ownID); !isScopedTo(own, chat, harness.ThreadText(firstTopic)) || own.Content != "回覆要更短" {
		t.Fatalf("memory after update = %+v", own)
	}

	for _, id := range []int64{globalID, otherID, 9999} {
		wantError := fmt.Sprintf("錯誤：找不到長期記憶 M-%d。", id)
		if got := callMemoryTool(ctx, t, inst, client, "memory_update", firstTopic, map[string]any{"memory_id": id, "content": "被改了"}); got != wantError {
			t.Fatalf("memory_update M-%d = %q, want %q", id, got, wantError)
		}
		if got := callMemoryTool(ctx, t, inst, client, "memory_remove", firstTopic, map[string]any{"memory_id": id}); got != wantError {
			t.Fatalf("memory_remove M-%d = %q, want %q", id, got, wantError)
		}
	}
	stored := inst.ListMemories(ctx, t)
	if global := findMemory(stored, globalID); global == nil || global.Content != "全域規則" {
		t.Fatalf("global memory changed: %+v", global)
	}
	if other := findMemory(stored, otherID); other == nil || other.Content != "另一個話題的事" {
		t.Fatalf("other topic's memory changed: %+v", other)
	}

	removed := callMemoryTool(ctx, t, inst, client, "memory_remove", firstTopic, map[string]any{"memory_id": ownID})
	if !strings.Contains(removed, "已刪除長期記憶") || findMemory(inst.ListMemories(ctx, t), ownID) != nil {
		t.Fatalf("memory_remove result %q, memories %+v", removed, inst.ListMemories(ctx, t))
	}
}

// Feature: 大腦記憶工具
//
//	Scenario: memory_get 與 memory_search 只讀得到全域與自己 chat/thread 的記憶
//	  Given 一筆全域記憶、一筆話題 12 的記憶，MCP 客戶端以話題 11 的身分新增一筆帶標題、標籤、有效期的記憶
//	  When 以話題 11 的身分 memory_get 三個 id、memory_search 三筆都有的字
//	  Then 全域與自己的讀得到全文，話題 12 的回找不到；搜尋不含話題 12 的
//
// spectra-scenario: explicit-long-term-memory / memory_get hides another thread's memory
func Test_MemoryTools_ReadOnlyVisibleMemories(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "Brain can read and search memories on demand")
	ctx, inst := startInstance(t)
	client := inst.NewMCPClient(ctx, t)
	chat := strconv.FormatInt(inst.ChatID, 10)
	globalID := inst.AddMemory(ctx, t, "部署的全域規則", "", "")
	otherID := inst.AddMemory(ctx, t, "部署的別人秘密", chat, harness.ThreadText(secondTopic))
	ownID := replyID(t, callMemoryTool(ctx, t, inst, client, "memory_add", firstTopic, map[string]any{
		"content": "週五晚上部署\n部署前凍結", "title": "部署時間", "tag": "ProjectX", "expires_at": "2999-01-01",
	}))

	got := callMemoryTool(ctx, t, inst, client, "memory_get", firstTopic, map[string]any{"ids": []int64{globalID, ownID, otherID}})
	found := callMemoryTool(ctx, t, inst, client, "memory_search", firstTopic, map[string]any{"keyword": "部署"})

	for _, want := range []string{"部署的全域規則", "週五晚上部署\n部署前凍結", "有效期：2999-01-01", fmt.Sprintf("錯誤：找不到長期記憶 M-%d。", otherID)} {
		if !strings.Contains(got, want) {
			t.Fatalf("memory_get lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "別人秘密") || strings.Contains(found, "別人秘密") {
		t.Fatalf("another thread's memory was read:\n%s\n%s", got, found)
	}
	if want := fmt.Sprintf("M-%d [ProjectX] 部署時間\nM-%d [全域] 部署的全域規則", ownID, globalID); found != want {
		t.Fatalf("memory_search = %q, want %q", found, want)
	}
}

// Feature: 長期記憶大小限制
//
//	Scenario: 空白與過長的內容被拒，剛好上限的內容通過
//	  Given 運作中的實例與 MCP 客戶端
//	  When 以 memory_add 與 /remember add 寫入空白內容、1201 字、1200 字，並以 memory_update 把既有記憶改成空白與 1201 字
//	  Then 空白與過長的寫入回對應錯誤且不新增列、不改內容；1200 字通過
//
//	對應 openspec explicit-long-term-memory: Memory writes enforce size limits
func Test_MemoryWrites_RejectEmptyAndOversizedContent(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "Memory writes enforce size limits")
	ctx, inst := startInstance(t)
	client := inst.NewMCPClient(ctx, t)
	chat := strconv.FormatInt(inst.ChatID, 10)
	const (
		emptyError   = "錯誤：記憶內容不能是空的。"
		tooLongError = "錯誤：單筆記憶最多 1200 字。"
	)
	tooLong := strings.Repeat("字", memoryMaxChars+1)
	atLimit := strings.Repeat("字", memoryMaxChars)

	if got := callMemoryTool(ctx, t, inst, client, "memory_add", 0, map[string]any{"content": "   "}); got != emptyError {
		t.Fatalf("memory_add blank = %q", got)
	}
	if got := callMemoryTool(ctx, t, inst, client, "memory_add", 0, map[string]any{"content": tooLong}); got != tooLongError {
		t.Fatalf("memory_add too long = %q", got)
	}
	if got := commandReply(t, inst, 0, "/remember add "+tooLong); got != tooLongError {
		t.Fatalf("/remember add too long = %q", got)
	}
	if memories := inst.ListMemories(ctx, t); len(memories) != 0 {
		t.Fatalf("rejected writes stored %d memories", len(memories))
	}

	acceptedID := replyID(t, callMemoryTool(ctx, t, inst, client, "memory_add", 0, map[string]any{"content": atLimit}))
	if accepted := findMemory(inst.ListMemories(ctx, t), acceptedID); accepted == nil || len([]rune(accepted.Content)) != memoryMaxChars {
		t.Fatalf("a memory of exactly %d characters was not stored: %+v", memoryMaxChars, accepted)
	}
	keptID := inst.AddMemory(ctx, t, "原內容", chat, "")
	if got := callMemoryTool(ctx, t, inst, client, "memory_update", 0, map[string]any{"memory_id": keptID, "content": "  "}); got != emptyError {
		t.Fatalf("memory_update blank = %q", got)
	}
	if got := callMemoryTool(ctx, t, inst, client, "memory_update", 0, map[string]any{"memory_id": keptID, "content": tooLong}); got != tooLongError {
		t.Fatalf("memory_update too long = %q", got)
	}
	if kept := findMemory(inst.ListMemories(ctx, t), keptID); kept == nil || kept.Content != "原內容" {
		t.Fatalf("rejected update changed the memory: %+v", kept)
	}
}

// Feature: 長期記憶大小限制
//
//	Scenario: 單一範圍滿 100 筆只擋該範圍的新增，更新不受筆數限制
//	  Given 全域範圍已有 100 筆記憶，主聊天範圍沒有
//	  When 以 /remember add --global 與 memory_add 各新增一筆全域與一筆主聊天記憶，再更新全域範圍內一筆
//	  Then 全域新增被擋並回上限錯誤、全域筆數仍為 100；主聊天範圍新增成功；全域範圍內的更新成功且筆數不變
//
//	對應 openspec explicit-long-term-memory: Memory writes enforce size limits
func Test_MemoryWrites_CountLimitAppliesPerScope(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "Memory writes enforce size limits")
	ctx, inst := startInstance(t)
	client := inst.NewMCPClient(ctx, t)
	chat := strconv.FormatInt(inst.ChatID, 10)
	var firstGlobalID int64
	for index := range memoryMaxCount {
		id := inst.AddMemory(ctx, t, fmt.Sprintf("全域第 %d 筆", index), "", "")
		if index == 0 {
			firstGlobalID = id
		}
	}
	countGlobal := func() int {
		count := 0
		for _, memory := range inst.ListMemories(ctx, t) {
			if memory.IsGlobal {
				count++
			}
		}
		return count
	}

	rejected := commandReply(t, inst, 0, "/remember add --global 第 101 筆")
	if rejected != "錯誤：長期記憶已達上限 100 筆，請先 /remember remove。" || countGlobal() != memoryMaxCount {
		t.Fatalf("over-limit global add: reply %q, global count %d", rejected, countGlobal())
	}
	accepted := callMemoryTool(ctx, t, inst, client, "memory_add", 0, map[string]any{"content": "主聊天的第一筆"})
	if !isScopedTo(findMemory(inst.ListMemories(ctx, t), replyID(t, accepted)), chat, "") {
		t.Fatalf("a different scope was blocked by the full global scope: %q", accepted)
	}
	updated := commandReply(t, inst, 0, fmt.Sprintf("/remember update %d 改過的內容", firstGlobalID))
	if !strings.Contains(updated, "已更新長期記憶") || countGlobal() != memoryMaxCount {
		t.Fatalf("update in a full scope: reply %q, global count %d", updated, countGlobal())
	}
}

// Feature: 新 session 的記憶注入
//
//	Scenario: 新的主聊天 session 在開場說明後收到全域與自己範圍的記憶
//	  Given 一筆全域記憶、一筆主聊天記憶、一筆話題 12 的記憶，尚無 session
//	  When 使用者在主聊天送出 ping
//	  Then 新 session 依序收到開場說明、含前兩筆（全域標示）而不含話題 12 的記憶清單、再收到使用者訊息；記憶清單沒有以聊天訊息送給使用者
//
//	對應 openspec explicit-long-term-memory: New main-chat sessions receive the memory list after briefing
func Test_NewMainChatSession_ReceivesVisibleMemoriesAfterBriefing(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "New main-chat sessions receive the memory list after briefing")
	ctx, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	chat := strconv.FormatInt(inst.ChatID, 10)
	globalID := inst.AddMemory(ctx, t, "全域規則", "", "")
	ownID := inst.AddMemory(ctx, t, "主聊天的事", chat, "")
	inst.AddMemory(ctx, t, "另一個話題的事", chat, harness.ThreadText(secondTopic))

	converse(t, inst, 0, "ping")

	prompts := withoutAccessNote(t, waitSessionPrompts(t, inst, 0, 4))
	if len(prompts) != 3 || !strings.Contains(prompts[0], briefingMarker) || !strings.HasPrefix(prompts[1], memoryInjectPrefix) ||
		!strings.HasSuffix(prompts[2], "ping") {
		t.Fatalf("new session prompts = %q", prompts)
	}
	for _, want := range []string{fmt.Sprintf("M-%d [全域] 全域規則", globalID), fmt.Sprintf("M-%d 主聊天的事", ownID)} {
		if !strings.Contains(prompts[1], want) {
			t.Fatalf("memory list lacks %q:\n%s", want, prompts[1])
		}
	}
	if strings.Contains(prompts[1], "另一個話題的事") {
		t.Fatalf("memory list holds another thread's memory:\n%s", prompts[1])
	}
	if countDelivered(inst, memoryInjectPrefix) != 0 {
		t.Fatal("the memory list was delivered to the user as a chat message")
	}
}

// Feature: 新 session 的記憶注入
//
//	Scenario: 沒有可見記憶時不送記憶清單；話題 session 不注入
//	  Given 只有話題 12 的記憶
//	  When 使用者在主聊天送出 ping，再在話題 11 送出 ping
//	  Then 主聊天的新 session 只收到開場說明與使用者訊息；話題的新 session 只收到使用者訊息（沒有開場說明也沒有記憶清單）
//
//	對應 openspec explicit-long-term-memory: New main-chat sessions receive the memory list after briefing
func Test_NewSession_SkipsMemoryList_WhenNoneVisibleOrNotMainChat(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "New main-chat sessions receive the memory list after briefing")
	ctx, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	chat := strconv.FormatInt(inst.ChatID, 10)
	inst.AddMemory(ctx, t, "另一個話題的事", chat, harness.ThreadText(secondTopic))

	converse(t, inst, 0, "ping")
	converse(t, inst, firstTopic, "ping")

	mainPrompts := withoutAccessNote(t, waitSessionPrompts(t, inst, 0, 3))
	topicPrompts := withoutAccessNote(t, waitSessionPrompts(t, inst, 1, 2))
	if len(mainPrompts) != 2 || !strings.Contains(mainPrompts[0], briefingMarker) || !strings.HasSuffix(mainPrompts[1], "ping") {
		t.Fatalf("main chat prompts = %q", mainPrompts)
	}
	if len(topicPrompts) != 1 || !strings.HasPrefix(topicPrompts[0], "[chat_id=") {
		t.Fatalf("topic prompts = %q", topicPrompts)
	}
}

// Feature: 新 session 的記憶注入
//
//	Scenario: 設定 home thread 時只有 home 收到記憶清單，General 不收
//	  Given group_id 為此聊天室、home_thread_id 為 42，且有一筆綁 (聊天室, 42) 的記憶
//	  When 使用者在話題 42 與在沒有話題的 General 各送出 ping
//	  Then 話題 42 的新 session 在開場說明後收到該記憶；General 的新 session 沒有收到記憶清單
//
//	對應 openspec explicit-long-term-memory: New main-chat sessions receive the memory list after briefing
func Test_NewSession_MemoryList_GoesToConfiguredHomeOnly(t *testing.T) {
	verifies(t, "explicit-long-term-memory", "New main-chat sessions receive the memory list after briefing")
	ctx, inst := startWith(t, harness.Options{MutateConfig: setHomeThread})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	chat := strconv.FormatInt(inst.ChatID, 10)
	inst.AddMemory(ctx, t, "home 專屬的事", chat, harness.ThreadText(homeTopic))

	converse(t, inst, homeTopic, "ping")
	converse(t, inst, 0, "ping")

	homePrompts := withoutAccessNote(t, waitSessionPrompts(t, inst, 0, 4))
	generalPrompts := withoutAccessNote(t, waitSessionPrompts(t, inst, 1, 2))
	if len(homePrompts) != 3 || !strings.Contains(homePrompts[0], briefingMarker) || !strings.HasPrefix(homePrompts[1], memoryInjectPrefix) ||
		!strings.Contains(homePrompts[1], "home 專屬的事") {
		t.Fatalf("home prompts = %q", homePrompts)
	}
	if containsAny(generalPrompts, memoryInjectPrefix) || containsAny(generalPrompts, briefingMarker) {
		t.Fatalf("General received main-chat context: %q", generalPrompts)
	}
}
