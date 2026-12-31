package contracttests

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

const adviceFYIReply = `{"decision":"suggest","title":"部署時間","kind":"fyi","summary":"Amy 同步 v2.3 部署時間","facts":[],"questions":[],"next_step":"","reply_draft":null,"memo":{"title":"ProjectX v2.3 部署時間","content":"2026-12-11 18:00 部署","tag":null,"expires_at":"2999-12-12"}}`

// startInformationalAdvice delivers one advice of kind fyi and returns its notice text and listed entry.
func startInformationalAdvice(t *testing.T) (context.Context, *harness.Instance, string, map[string]any) {
	t.Helper()
	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	rule := harness.AdviceSuggestRule()
	rule.Actions = []harness.Action{{Reply: adviceFYIReply}}
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{rule, harness.ClassifierYesRule(), pingRule()}})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(940, inboxGroupID, true, "@alice v2.3 週五 18:00 部署", true),
	)
	notice := waitAdviceNotice(t, inst)
	listed := listAdvice(ctx, t, inst)
	if len(listed) != 1 {
		t.Fatalf("advice list = %v", listed)
	}
	return ctx, inst, notice.Text(), listed[0]
}

// Feature: inbox-http-api — save the memo of an advice
//
//	Scenario: 知會建議通知開頭標知會；記下後寫入全域記憶並離開收件匣
//	  Given 一則分析為 fyi、草稿沒有標籤的建議
//	  When 讀清單後 POST memo
//	  Then 通知以【知會】開頭；清單帶 kind fyi 與補上聊天名的標籤；記下回 dismissed；清單不再有它；記憶是全域並帶來源建議
//
// spectra-scenario: inbox-http-api / Informational memo is saved and the Advice leaves the list
// spectra-scenario: inbox-proactive-advice / Informational Advice is labelled in Telegram
func Test_Inbox_Advice_InformationalMemoIsSaved(t *testing.T) {
	verifies(t, "inbox-http-api", "Save an Advice memo to long-term memory")
	ctx, inst, notice, item := startInformationalAdvice(t)
	id := int64(readNumber(t, item, "id"))
	memo, _ := item["memo"].(map[string]any)

	saved := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/inbox/advice/"+formatTodoID(float64(id))+"/memo", map[string]any{
		"title": memo["title"], "content": memo["content"], "tag": memo["tag"], "expires_at": memo["expires_at"],
	}).DecodeObject(t)

	if !strings.HasPrefix(notice, "<b>【知會】") || item["kind"] != "fyi" || memo["tag"] != "工作群" {
		t.Fatalf("notice %q, item %v", notice, item)
	}
	if saved["dismissed"] != true || len(listAdvice(ctx, t, inst)) != 0 {
		t.Fatalf("saved = %v", saved)
	}
	listing := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/memories", nil).DecodeObject(t)
	memories, _ := listing["memories"].([]any)
	if len(memories) != 1 {
		t.Fatalf("memories = %v", listing)
	}
	stored, _ := memories[0].(map[string]any)
	if stored["is_global"] != true || stored["source_advice_id"] != float64(id) || stored["title"] != "ProjectX v2.3 部署時間" || stored["expires_at"] != "2999-12-12" {
		t.Fatalf("stored = %v", stored)
	}
}

// Feature: inbox-advice-thread — discussion sessions cannot write memories
//
//	Scenario: 討論 session 呼叫 memory_add 失敗且不寫入，讀取與提議照常
//	  Given 一則已送出的建議，討論回合的 agent 依序呼叫 memory_add、memory_search、inbox_advice_propose
//	  When 從控制台送一則討論訊息
//	  Then memory_add 回錯誤、沒有任何記憶；memory_search 成功；建議出現記憶草稿提議
//
// spectra-scenario: inbox-advice-thread / Discussion session does not see memory writes
func Test_Inbox_Advice_DiscussionCannotWriteMemories(t *testing.T) {
	verifies(t, "inbox-advice-thread", "Discussion sessions cannot write memories")
	ctx, inst, _, item := startInformationalAdvice(t)
	id := int64(readNumber(t, item, "id"))
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: "改到週日", Actions: []harness.Action{
			{Call: &harness.Call{Tool: "memory_add", Args: map[string]any{"chat_id": itoa(inst.ChatID), "content": "不該寫入"}}},
			{Call: &harness.Call{Tool: "memory_search", Args: map[string]any{"chat_id": itoa(inst.ChatID), "keyword": "部署"}}},
			{Call: &harness.Call{Tool: "inbox_advice_propose", Args: map[string]any{"advice_id": id, "memo": map[string]any{"title": "部署時間", "content": "週日部署", "expires_at": "2999-12-13"}}}},
			{Reply: "已提議"},
		}},
		pingRule(),
	}})

	inst.Console.Expect(ctx, t, http.StatusAccepted, http.MethodPost, "/api/inbox/advice/"+formatTodoID(float64(id))+"/messages", map[string]any{"text": "改到週日"})

	harness.Eventually(t, adviceTimeout, "memo proposal", func() bool {
		return getAdviceThread(ctx, t, inst, id, http.StatusOK)["proposal"] != nil
	})
	added, searched := inst.Agent.ListToolResults("memory_add"), inst.Agent.ListToolResults("memory_search")
	if len(added) != 1 || !added[0].IsError || len(searched) != 1 || searched[0].IsError {
		t.Fatalf("memory_add %+v, memory_search %+v", added, searched)
	}
	listing := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/memories", nil).DecodeObject(t)
	if memories, _ := listing["memories"].([]any); len(memories) != 0 {
		t.Fatalf("memories = %v", memories)
	}
	proposal, _ := getAdviceThread(ctx, t, inst, id, http.StatusOK)["proposal"].(map[string]any)
	if memo, _ := proposal["memo"].(map[string]any); memo["expires_at"] != "2999-12-13" {
		t.Fatalf("proposal = %v", proposal)
	}
}
