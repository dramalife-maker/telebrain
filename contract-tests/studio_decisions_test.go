package contracttests

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// decisionsScript has the PM open two tasks for the owner, one per message; the worker of each asks a question, and the
// first goes on to done when the owner chose.
func decisionsScript() harness.Script {
	open := func(name string) harness.Action {
		return harness.Action{Call: &harness.Call{Tool: "studio_task_new", Args: map[string]any{"task": workerTaskMark + " " + name, "title": name}}}
	}
	ask := func(question string) []harness.Action {
		return []harness.Action{
			{Call: &harness.Call{Tool: "studio_ask", Args: map[string]any{"question": question, "options": []map[string]any{{"label": "店面外觀"}, {"label": "產品近照"}}}}},
			{Reply: "等擁有者回答"},
		}
	}
	return harness.Script{Rules: []harness.Rule{
		{Match: "[擁有者選了] 產品近照", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "studio_event", Args: map[string]any{"kind": "done", "summary": "換成產品近照"}}},
			{Reply: "做完了"},
		}},
		{Match: workerTaskMark + " 換首頁大圖", Actions: ask("首頁大圖要用哪一張？")},
		{Match: workerTaskMark + " 換頁尾圖", Actions: ask("頁尾圖要用哪一張？")},
		{Match: "先開第一件", Actions: []harness.Action{open("換首頁大圖")}},
		{Match: "再開第二件", Actions: []harness.Action{open("換頁尾圖")}},
	}}
}

// noticeButton is the only button of a sent or edited message: its text and the address it opens; empty without one.
func noticeButton(t *testing.T, request harness.BotRequest) (text, address string) {
	t.Helper()
	markup, _ := request.Params["reply_markup"].(map[string]any)
	rows, _ := markup["inline_keyboard"].([]any)
	if len(rows) == 0 {
		return "", ""
	}
	row, _ := rows[0].([]any)
	if len(rows) != 1 || len(row) != 1 {
		t.Fatalf("the notice has the buttons %v", rows)
	}
	button, _ := row[0].(map[string]any)
	if button["callback_data"] != nil {
		t.Fatalf("a button of the notice answers in Telegram: %v", button)
	}
	return readString(t, button, "text"), readString(t, readObject(t, button, "web_app"), "url")
}

// Feature: studio-decisions — the questions of two workers share one notice in the studio topic, whose button opens the
// Mini App; the owner answers one there and the other in the console, and the notice follows
func Test_StudioDecisions_OneNoticeAnsweredInTheMiniApp(t *testing.T) {
	verifies(t, "studio-decisions", "One Telegram notice for the waiting studio decisions")
	verifies(t, "studio-decisions", "Studio decisions are listed and answered by question")
	verifies(t, "telegram-mini-app", "Mini App serves studio decisions")
	bot := harness.NewFakeBot(t)
	bot.SetTopicsMode(true)
	ctx, inst := startWith(t, harness.Options{Bot: bot, AgentNames: []string{studioTestAgent}})
	inst.Agent.SetScript(t, decisionsScript())
	miniPort := freeLoopbackPort(t)
	mini := &harness.Console{Base: "http://127.0.0.1:" + strconv.Itoa(miniPort)}
	applyMiniApp(ctx, t, inst, map[string]any{"enabled": true, "port": miniPort, "public_url": "https://" + miniPublicHost}, true)
	id := createStudio(ctx, t, inst, "官網改版")

	// 1. the first question: one message in the studio topic, whose button opens that decision
	sayToStudio(ctx, t, inst, id, "先開第一件")
	first := inst.Bot.WaitDelivered(t, inst.ChatID, "工作室有 1 項決定在等你\n官網改版：首頁大圖要用哪一張？", 3*eventTimeout)
	session := mini.Expect(ctx, t, http.StatusOK, http.MethodPost, "/mini/api/session", map[string]string{"init_data": miniInitData(inst.UserID)}, harness.RequestOpts{Host: miniPublicHost}).DecodeObject(t)
	owner := harness.RequestOpts{Host: miniPublicHost, Authorization: "Bearer " + readString(t, session, "token")}
	waiting := func() []any {
		return readList(t, mini.Expect(ctx, t, http.StatusOK, http.MethodGet, "/mini/api/studio-decisions", nil, owner).DecodeObject(t), "decisions")
	}
	listed := waiting()
	if len(listed) != 1 {
		t.Fatalf("listed %v", listed)
	}
	decision := int(readNumber(t, listed[0].(map[string]any), "id"))
	text, address := noticeButton(t, first)
	if first.Method != "sendMessage" || first.MessageThreadID() != strconv.FormatInt(studioTopic, 10) || text != "去 Mini App 處理" || address != fmt.Sprintf("https://%s?open=studio/%d", miniPublicHost, decision) {
		t.Fatalf("the first notice %s in topic %q with button %q to %q", first.Method, first.MessageThreadID(), text, address)
	}

	// 2. the second question edits that message
	sayToStudio(ctx, t, inst, id, "再開第二件")
	second := inst.Bot.WaitDelivered(t, inst.ChatID, "工作室有 2 項決定在等你\n官網改版：首頁大圖要用哪一張？\n官網改版：頁尾圖要用哪一張？", 3*eventTimeout)
	text, address = noticeButton(t, second)
	if second.Method != "editMessageText" || fmt.Sprint(second.Params["message_id"]) != fmt.Sprint(float64(first.ResultMessageID)) || text != "去 Mini App 處理（2 項）" || address != "https://"+miniPublicHost+"?open=studio" {
		t.Fatalf("the second notice %s of message %v, want an edit of %d, with button %q to %q", second.Method, second.Params["message_id"], first.ResultMessageID, text, address)
	}

	// 3. the owner answers the first in the Mini App; its worker goes on, and the same answer again is refused
	path := fmt.Sprintf("/mini/api/studio-decisions/%d", decision)
	detail := mini.Expect(ctx, t, http.StatusOK, http.MethodGet, path, nil, owner).DecodeObject(t)
	if len(readList(t, detail, "options")) != 2 || !strings.Contains(readString(t, detail, "task"), "換首頁大圖") {
		t.Fatalf("detail %v", detail)
	}
	mini.Expect(ctx, t, http.StatusOK, http.MethodPost, path+"/answer", map[string]any{"option": 1}, owner)
	if again := mini.Expect(ctx, t, http.StatusConflict, http.MethodPost, path+"/answer", map[string]any{"option": 0}, owner); !strings.Contains(string(again.Body), "這項決定已經處理過了") {
		t.Fatalf("a second answer: %s", again.Body)
	}
	inst.Agent.WaitPrompt(t, "[擁有者選了] 產品近照", 3*eventTimeout)
	inst.Bot.WaitDelivered(t, inst.ChatID, "工作室有 1 項決定在等你\n官網改版：頁尾圖要用哪一張？", 3*eventTimeout)

	// 4. the other is answered in the console and the notice is closed; no other notice was ever sent
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/studio-tasks/2/answer", map[string]any{"option": 1})
	closed := inst.Bot.WaitDelivered(t, inst.ChatID, "目前沒有工作室的決定在等你", 3*eventTimeout)
	if text, _ := noticeButton(t, closed); text != "" || len(waiting()) != 0 {
		t.Fatalf("the closed notice has button %q, still listed %v", text, waiting())
	}
	notices := 0
	for _, request := range inst.Bot.ListRequestsNamed("sendMessage") {
		if strings.Contains(request.Text(), "項決定在等你") {
			notices++
		}
	}
	if notices != 1 {
		t.Fatalf("%d notices were sent, want one", notices)
	}
}
