package contracttests

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

const (
	handoverMark = "HM-ONE"
	answerMark   = "ANSWER-MARK"
	// quotedOwnerHeader heads the copy of the owner's second message (studio message 3) that the PM attaches with
	// owner_message_ids; the worker's opening instructions name the header with #編號, never with a number
	quotedOwnerHeader = "[擁有者原話，工作室對話 #3]"
	// the replies of the coordinator to the notices; the first is never to reach the owner
	handoverNoticeReply = "NOTICE-HANDOVER 開了任務"
	reportNoticeReply   = "REPORT-TOLD 整理好了"
	// what the PM answers itself, and how the coordinator passes it on
	lookupAnswer      = "逾時設定是 60 分鐘"
	lookupNoticeReply = "LOOKUP-TOLD 逾時設定是 60 分鐘"
)

// coordinatorScript runs the whole way of a handover with one fake agent. The first owner message of the main
// conversation is H-1 and the second H-2; in the studio the copy of an owner message gets the number before the
// message of the handover that carries it, so the handovers are #2 and #4 and the second copy is message 3.
func coordinatorScript() harness.Script {
	return harness.Script{Rules: []harness.Rule{
		{Match: "[系統通知｜工作室轉交]", Actions: []harness.Action{{Reply: handoverNoticeReply}}},
		{Match: "[系統通知｜工作室回報]", Actions: []harness.Action{{Reply: reportNoticeReply}}},
		{Match: "worker 已結束", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_report", Args: map[string]any{
				"task_id": 1, "conclusion": "用表格整理好了", "summary": "照擁有者選的格式", "blocker": "", "needs_decision": false, "evidence": []string{},
			}}},
			{Reply: "已交回報"},
		}},
		{Match: "[協調者轉交 #2]", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_task_new", Args: map[string]any{"task": workerTaskMark + " 整理待辦", "title": "整理格式"}}},
		}},
		{Match: "[協調者轉交 #4]", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_task_send", Args: map[string]any{"task_id": 1, "message": "照擁有者說的做", "owner_message_ids": []int{3}}}},
		}},
		{Match: "[擁有者選了] 表格", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_event", Args: map[string]any{"kind": "done", "summary": "用表格整理好了"}}},
			{Reply: "做完了"},
		}},
		{Match: quotedOwnerHeader, Actions: []harness.Action{{Reply: "等他回答"}}},
		{Match: workerTaskMark, Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_ask", Args: map[string]any{"question": "要用哪種格式？", "options": []map[string]any{{"label": "表格"}, {"label": "清單"}}}}},
			{Reply: "等擁有者回答"},
		}},
		{Match: "msg=H-2]", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_send", Args: map[string]any{"studio_id": "W-1", "owner_message_ids": []string{"H-2"}, "text": "擁有者說要表格"}}},
			{Reply: "已轉給工作室"},
		}},
		{Match: "msg=H-1]", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_list", Args: map[string]any{}}},
			{Call: &harness.Call{Tool: "studio_send", Args: map[string]any{"studio_id": "W-1", "owner_message_ids": []string{"H-1"}, "text": "請開一件任務整理待辦"}}},
			{Reply: "已交給工作室"},
		}},
	}}
}

// promptWith is the first prompt the agent got that holds every text, "" for none.
func promptWith(inst *harness.Instance, texts ...string) string {
	for _, prompt := range inst.Agent.ListPrompts() {
		found := true
		for _, text := range texts {
			found = found && strings.Contains(prompt, text)
		}
		if found {
			return prompt
		}
	}
	return ""
}

// deliveredTo counts the messages the fake Telegram got for the main chat that hold text.
func deliveredTo(inst *harness.Instance, text string) int {
	count := 0
	for _, request := range inst.Bot.ListDelivered(inst.ChatID) {
		if strings.Contains(request.Text(), text) {
			count++
		}
	}
	return count
}

// Feature: coordinator-studio-tools — the owner hands work over in the main conversation and reads the report there; a
// worker's question reaches the owner by a notice, and words in the main conversation do not answer it
func Test_Studios_HandoverAndReportThroughTheMainConversation(t *testing.T) {
	verifies(t, "coordinator-studio-tools", "Coordinator passes on the owner's words")
	verifies(t, "coordinator-studio-tools", "Coordinator learns the new task id")
	verifies(t, "studios", "Studio questions go to the owner without the coordinator")
	verifies(t, "studios", "PM opens tasks")
	verifies(t, "studios", "Report hands the task to the owner")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{studioTestAgent}})
	inst.Agent.SetScript(t, coordinatorScript())
	id := createStudio(ctx, t, inst, "整理")

	// 1. the owner speaks in the main conversation: the coordinator looks the studios up and hands the words over
	inst.Bot.SendText(inst.ChatID, inst.UserID, handoverMark+" 請交給工作室整理待辦")
	harness.Eventually(t, 3*eventTimeout, "the coordinator looks at the studios and hands the owner's words over", func() bool {
		return len(inst.Agent.ListToolResults("studio_list")) == 1 && len(inst.Agent.ListToolResults("studio_send")) >= 1
	})
	for _, tool := range []string{"studio_list", "studio_send"} {
		if results := inst.Agent.ListToolResults(tool); len(results) == 0 || results[0].IsError {
			t.Fatalf("%s results %+v", tool, results)
		}
	}

	// 2. the PM opens the task; the coordinator is told with its number and the owner is told nothing
	harness.Eventually(t, 3*eventTimeout, "the PM opens the task for the handover", func() bool {
		tasks := studioTasks(ctx, t, inst, id)
		return len(tasks) == 1 && tasks[0]["status"] == "needs_you"
	})
	if handover := promptWith(inst, "[協調者轉交 #2]", handoverMark); handover == "" {
		t.Fatalf("the PM was not given the handover #2 with the owner's words: %q", inst.Agent.ListPrompts())
	}
	var handoverNotice string
	harness.Eventually(t, 3*eventTimeout, "the coordinator is told what the PM opened", func() bool {
		handoverNotice = promptWith(inst, "[系統通知｜工作室轉交]", "開了任務 #1「整理格式」")
		return handoverNotice != ""
	})

	// 3. the owner gets one notice of the worker's question; the coordinator is not told of it
	inst.Bot.WaitDelivered(t, inst.ChatID, "工作室有 1 項決定在等你\n整理：要用哪種格式？", 3*eventTimeout)
	if studio := studioDetail(ctx, t, inst, id); readNumber(t, studio, "needs_you") != 1 {
		t.Fatalf("the studio while it waits for the owner = %v", studio)
	}

	// 4. words in the main conversation reach the worker and do not answer the question; the button in the console does
	inst.Bot.SendText(inst.ChatID, inst.UserID, answerMark+" 用表格")
	harness.Eventually(t, 3*eventTimeout, "the worker reads the owner's words", func() bool { return promptWith(inst, quotedOwnerHeader, answerMark) != "" })
	if results := inst.Agent.ListToolResults("studio_task_send"); len(results) != 1 || results[0].IsError || !strings.Contains(fmt.Sprint(results[0]), "主場的話和你的話都不算回答") {
		t.Fatalf("studio_task_send results %+v", results)
	}
	if tasks := studioTasks(ctx, t, inst, id); len(tasks) != 1 || tasks[0]["status"] != "needs_you" {
		t.Fatalf("the task after words in the main conversation = %v", tasks)
	}
	if prompt := promptWith(inst, "[系統通知｜工作室問題]"); prompt != "" {
		t.Fatalf("the coordinator was told of the question: %q", prompt)
	}
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/studio-tasks/1/answer", map[string]any{"option": 1})
	inst.Bot.WaitDelivered(t, inst.ChatID, "目前沒有工作室的決定在等你", 3*eventTimeout)
	harness.Eventually(t, 3*eventTimeout, "the task is done after the answer", func() bool {
		tasks := studioTasks(ctx, t, inst, id)
		return len(tasks) == 1 && tasks[0]["status"] == "review"
	})
	task := readObject(t, inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/studio-tasks/1", nil).DecodeObject(t), "task")
	if readString(t, task, "question") != "" || len(readList(t, task, "options")) != 0 {
		t.Fatalf("the question after the answer = %v", task)
	}

	// 5. the PM's report reaches the main conversation once, with the task number
	inst.Bot.WaitDelivered(t, inst.ChatID, "REPORT-TOLD", 3*eventTimeout)
	if notice := promptWith(inst, "[系統通知｜工作室回報]", "任務 #1「整理格式」", "用表格整理好了"); notice == "" {
		t.Fatalf("the coordinator was not given the report with the task number: %q", inst.Agent.ListPrompts())
	}
	if count := deliveredTo(inst, "REPORT-TOLD"); count != 1 {
		t.Fatalf("the report reached the main conversation %d times, want once", count)
	}

	// the notices are given in order, so by now the one about the opened task has been handled too: it said
	// something, and the owner was not told
	if count := deliveredTo(inst, "NOTICE-HANDOVER"); count != 0 {
		t.Fatalf("the owner was told that the PM only opened a task, %d times", count)
	}
	if promptWith(inst, "[系統通知｜工作室轉交]") == "" {
		t.Fatalf("the coordinator was never told of a handover: %s", fmt.Sprint(inst.Agent.ListPrompts()))
	}
}

// lookupScript has the coordinator hand a question over and the PM answer it itself with studio_say, without a task. The
// coordinator does what the notice allows: it answers NOTHING_TO_TELL when the notice offers that, else it passes on the
// answer.
func lookupScript() harness.Script {
	return harness.Script{Rules: []harness.Rule{
		{Match: "只回 NOTHING_TO_TELL", Actions: []harness.Action{{Reply: "NOTHING_TO_TELL"}}},
		{Match: "[系統通知｜工作室轉交]", Actions: []harness.Action{{Reply: lookupNoticeReply}}},
		{Match: "[協調者轉交 #2]", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_say", Args: map[string]any{"body": lookupAnswer}}},
			{Reply: "回答了"},
		}},
		{Match: "msg=H-1]", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_send", Args: map[string]any{"studio_id": "W-1", "owner_message_ids": []string{"H-1"}, "text": "請查了回報"}}},
			{Reply: "已轉給工作室"},
		}},
	}}
}

// Feature: studios — the owner asks the coordinator to have a studio look something up; the PM answers without opening a
// task and the answer reaches the owner in the main conversation, once
func Test_Studios_AnswerOfThePMReachesTheOwner(t *testing.T) {
	verifies(t, "studios", "Studio notices reach the owner")
	verifies(t, "studios", "PM's handling of a handover goes back to the coordinator")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{studioTestAgent}})
	inst.Agent.SetScript(t, lookupScript())
	id := createStudio(ctx, t, inst, "整理")

	inst.Bot.SendText(inst.ChatID, inst.UserID, handoverMark+" 請工作室查逾時設定是多少，查完跟我說")

	harness.Eventually(t, 3*eventTimeout, "the coordinator is told what the PM said", func() bool {
		return promptWith(inst, "[系統通知｜工作室轉交]", "PM 說："+lookupAnswer) != ""
	})
	inst.Bot.WaitDelivered(t, inst.ChatID, lookupNoticeReply, 3*eventTimeout)
	if count := deliveredTo(inst, lookupNoticeReply); count != 1 {
		t.Fatalf("the answer reached the main conversation %d times, want once", count)
	}
	if tasks := studioTasks(ctx, t, inst, id); len(tasks) != 0 {
		t.Fatalf("the PM opened tasks: %v", tasks)
	}
}

// stopScript has the PM open three tasks for the owner, the first of which lists its steps; on H-1 the coordinator looks
// the tasks up and stops the first.
func stopScript() harness.Script {
	hold := func(actions ...harness.Action) []harness.Action {
		return append(actions, harness.Action{DelayMs: 120000}, harness.Action{Reply: "做完了"})
	}
	open := func(name string) harness.Action {
		return harness.Action{Call: &harness.Call{Tool: "studio_task_new", Args: map[string]any{"task": workerTaskMark + " " + name, "title": name}}}
	}
	return harness.Script{Rules: []harness.Rule{
		{Match: "擁有者把這件任務停掉了", Actions: hold()},
		{Match: "msg=H-1]", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_tasks", Args: map[string]any{}}},
			{Call: &harness.Call{Tool: "studio_stop", Args: map[string]any{"task_id": 1, "owner_message_ids": []string{"H-1"}}}},
			{Reply: "已停止整理圖片"},
		}},
		{Match: workerTaskMark + " 整理圖片", Actions: hold(harness.Action{Call: &harness.Call{Tool: "studio_steps", Args: map[string]any{"steps": []map[string]any{
			{"text": "讀清單", "mark": "done"}, {"text": "換掉路徑", "mark": "doing"}, {"text": "檢查", "mark": "todo"},
		}}}})},
		{Match: workerTaskMark, Actions: hold()},
		{Match: ownerTaskMark, Actions: []harness.Action{open("整理圖片"), open("整理文章"), open("盤點設定"), {Reply: "已開任務"}}},
	}}
}

// Feature: coordinator-stops-studio-tasks — the owner has a task stopped in the main conversation and continues it on
// its page
func Test_Studios_CoordinatorStopsATaskAndTheOwnerContinuesIt(t *testing.T) {
	verifies(t, "studios", "Owner asks for one running task to be stopped")
	verifies(t, "studios", "Freed slot is reported")
	verifies(t, "studios", "PM learns where the task stopped")
	verifies(t, "studios", "Continue a stopped task")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{studioTestAgent}})
	inst.Agent.SetScript(t, stopScript())
	id := createStudio(ctx, t, inst, "整理")
	statuses := func() string {
		texts := make([]string, 4)
		for _, task := range studioTasks(ctx, t, inst, id) {
			texts[int(readNumber(t, task, "id"))] = readString(t, task, "status")
		}
		return strings.Join(texts[1:], ",")
	}
	sayToStudio(ctx, t, inst, id, ownerTaskMark+" 開三件")
	harness.Eventually(t, 3*eventTimeout, "two tasks run and one queues, with the steps of the first", func() bool {
		return statuses() == "running,running,queued" && len(inst.Agent.ListToolResults("studio_steps")) == 1
	})

	inst.Bot.SendText(inst.ChatID, inst.UserID, "圖片整理那件停掉")
	inst.Bot.WaitDelivered(t, inst.ChatID, "已停止整理圖片", 3*eventTimeout)

	stops := inst.Agent.ListToolResults("studio_stop")
	if len(stops) != 1 || stops[0].IsError {
		t.Fatalf("studio_stop results %+v", stops)
	}
	harness.Eventually(t, eventTimeout, "the task is stopped and the queued one runs", func() bool { return statuses() == "stopped,running,running" })
	harness.Eventually(t, 3*eventTimeout, "the PM learns where it stopped, with the owner's words", func() bool {
		return promptWith(inst, "擁有者停止了任務 #1「整理圖片」：做到第 2 步（共 3 步）", "換掉路徑", "｜主場 H-1｜", "圖片整理那件停掉") != ""
	})

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/studio-tasks/2/stop", nil)
	resumed := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/studio-tasks/1/resume", nil).DecodeObject(t)
	if readString(t, readObject(t, resumed, "task"), "status") != "running" {
		t.Fatalf("resumed = %v", resumed)
	}
	if prompt := inst.Agent.WaitPrompt(t, "擁有者把這件任務停掉了，現在要你接著做", 3*eventTimeout); strings.Contains(fmt.Sprint(prompt), "重啟中斷") {
		t.Fatalf("the prompt names a restart: %v", prompt)
	}
}
