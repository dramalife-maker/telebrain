package contracttests

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// Feature: inbox-proactive-advice — delivery and structured analysis
func Test_Inbox_Advice_DeliveredOnceToHome(t *testing.T) {
	verifies(t, "inbox-proactive-advice", "Serialized delivery to the operator home")
	verifies(t, "inbox-proactive-advice", "Structured suggestions from isolated analysis")
	verifies(t, "inbox-proactive-advice", "Readable and durable Advice source labels")
	verifies(t, "contract-tests", "Advice is delivered once to the home")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(500, inboxGroupID, true, "@alice 請確認活動名單範圍", true),
	)

	notice := waitAdviceNotice(t, inst)
	if !strings.Contains(notice.Text(), " · A-") {
		t.Fatalf("notice missing source label: %q", notice.Text())
	}
	if !strings.Contains(notice.Text(), "工作群") {
		t.Fatalf("notice missing chat title: %q", notice.Text())
	}
	if notice.ResultMessageID == 0 {
		t.Fatal("advice sendMessage missing ResultMessageID")
	}
	if inst.CountAdviceNotices(inst.ChatID) != 1 {
		t.Fatalf("advice notices = %d, want 1", inst.CountAdviceNotices(inst.ChatID))
	}

	advice := listAdvice(ctx, t, inst)
	if len(advice) != 1 {
		t.Fatalf("advice list = %v", advice)
	}
	if readString(t, advice[0], "summary") == "" || readString(t, advice[0], "next_step") == "" {
		t.Fatalf("advice missing summary/next_step: %v", advice[0])
	}
}

// Feature: inbox-proactive-advice — opt-in gate
func Test_Inbox_Advice_DisabledStaysQuiet(t *testing.T) {
	verifies(t, "inbox-proactive-advice", "Explicit opt-in with compatible settings persistence")

	ctx, inst, feed := startInbox(t, nil, []int64{inboxGroupID})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.AdviceSuggestRule(),
		harness.ClassifierYesRule(),
		pingRule(),
	}})
	feed.Push(harness.ObservedText(501, inboxGroupID, true, "@alice 請處理", true))
	inst.WaitChatJSONL(t, inboxGroupID, 1, eventTimeout)
	result := inst.TriggerAdviceTick(ctx, t)
	if result["status"] != "skipped" || result["reason"] != "advice_disabled" {
		t.Fatalf("advice tick = %v", result)
	}
	if inst.CountAdviceNotices(inst.ChatID) > 0 {
		t.Fatal("advice delivered while disabled")
	}
	if len(listAdvice(ctx, t, inst)) != 0 {
		t.Fatal("advice listed while disabled")
	}
}

// Feature: inbox-proactive-advice — partial settings preserve opt-in
func Test_Inbox_Advice_PartialSettingsPreserveOptIn(t *testing.T) {
	verifies(t, "inbox-proactive-advice", "Explicit opt-in with compatible settings persistence")

	ctx, inst, _ := startInboxAdvice(t, nil, []int64{inboxGroupID})
	cfg := loadConfigObject(ctx, t, inst)
	inbox := cfg["inbox"].(map[string]any)
	delete(inbox, "advice_enabled")
	putInboxConfig(ctx, t, inst, cfg, http.StatusOK)

	again := loadConfigObject(ctx, t, inst)
	got := again["inbox"].(map[string]any)["advice_enabled"]
	if got != true {
		t.Fatalf("advice_enabled after omit = %v", got)
	}
}

// Feature: inbox-proactive-advice — skip and malformed
func Test_Inbox_Advice_SkipAndMalformedNotDelivered(t *testing.T) {
	verifies(t, "inbox-proactive-advice", "Structured suggestions from isolated analysis")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.AdviceSkipRule(),
		harness.ClassifierYesRule(),
		pingRule(),
	}})
	feed.Push(harness.ObservedText(502, inboxGroupID, true, "@alice ok 收到", true))
	inst.WaitChatJSONL(t, inboxGroupID, 1, eventTimeout)
	skipTick := inst.TriggerAdviceTick(ctx, t)
	if skipTick["status"] != "ran" {
		t.Fatalf("skip advice tick = %v", skipTick)
	}
	if inst.CountAdviceNotices(inst.ChatID) > 0 {
		t.Fatal("skip decision delivered a notice")
	}

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.AdviceGarbageRule(),
		harness.ClassifierYesRule(),
		pingRule(),
	}})
	before := chatJSONLCount(t, inst, inboxGroupID)
	feed.Push(harness.ObservedText(503, inboxGroupID, true, "@alice 請安排另一件事", true))
	inst.WaitChatJSONL(t, inboxGroupID, before+1, eventTimeout)
	badTick := inst.TriggerAdviceTick(ctx, t)
	if badTick["status"] != "ran" {
		t.Fatalf("malformed advice tick = %v", badTick)
	}
	if inst.CountAdviceNotices(inst.ChatID) > 0 {
		t.Fatal("malformed analysis delivered a notice")
	}
}

// Feature: inbox-proactive-advice — language / untrusted prompt boundaries
func Test_Inbox_Advice_PromptLanguageAndUntrusted(t *testing.T) {
	verifies(t, "inbox-proactive-advice", "Explicit Advice language and evidence boundaries")
	verifies(t, "inbox-proactive-advice", "Open suggestion list is untrusted reference data")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(504, inboxGroupID, true, "@alice please confirm the spreadsheet https://example.com/x.xlsx", true),
	)
	prompt := inst.Agent.WaitPrompt(t, "inbox discussion advisor", adviceTimeout)
	if !strings.Contains(prompt, "繁體中文") {
		t.Fatalf("prompt missing Traditional Chinese requirement")
	}
	if !strings.Contains(prompt, "UNTRUSTED_INBOX_MESSAGES") {
		t.Fatalf("prompt missing untrusted marker")
	}
	if !strings.Contains(prompt, "Do not claim to have opened or read linked documents") {
		t.Fatalf("prompt missing linked-document boundary")
	}
	_ = waitAdviceNotice(t, inst)
}

// Feature: inbox-proactive-advice — inbound-only cannot resolve
func Test_Inbox_Advice_InboundOnlyCannotResolve(t *testing.T) {
	verifies(t, "inbox-proactive-advice", "Inbound-only re-evaluation cannot resolve")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(505, inboxGroupID, true, "@alice 請確認報價", true),
	)
	_ = waitAdviceNotice(t, inst)
	id := int64(readNumber(t, listAdvice(ctx, t, inst)[0], "id"))

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.GroupReevalResolvedRule(506, id),
		harness.AdviceSuggestRule(),
		harness.ClassifierYesRule(),
		pingRule(),
	}})
	feed.Push(harness.ObservedText(506, inboxGroupID, true, "這件事已處理，不用管了", true))
	inst.WaitChatJSONL(t, inboxGroupID, 2, eventTimeout)
	forceAdviceTick(ctx, t, inst)
	time.Sleep(2 * time.Second)
	still := listAdvice(ctx, t, inst)
	found := false
	for _, item := range still {
		if int64(readNumber(t, item, "id")) == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("inbound-only resolve should not close advice %d: %v", id, still)
	}
}

// Feature: inbox-proactive-advice — operator reply resolves
func Test_Inbox_Advice_OperatorReplyResolves(t *testing.T) {
	verifies(t, "inbox-proactive-advice", "Re-evaluation of sent Advice after operator replies")
	verifies(t, "inbox-proactive-advice", "Home notification follows re-evaluated Advice")
	verifies(t, "inbox-proactive-advice", "Resolved Advice leaves operator surfaces")
	verifies(t, "contract-tests", "Operator reply resolves the advice")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(515, inboxGroupID, true, "@alice 請確認報價", true),
	)
	_ = waitAdviceNotice(t, inst)
	id := int64(readNumber(t, listAdvice(ctx, t, inst)[0], "id"))

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.GroupReevalOutboundResolvedRule(id),
		harness.ReevalResolvedRule(),
		harness.AdviceSuggestRule(),
		harness.ClassifierYesRule(),
		pingRule(),
	}})
	feed.Push(harness.ObservedOutgoing(520, inboxGroupID, true, "已回覆對方，這件結束"))
	inst.WaitChatJSONL(t, inboxGroupID, 2, eventTimeout)
	forceAdviceTick(ctx, t, inst)

	inst.Bot.WaitDelivered(t, inst.ChatID, "已結束", adviceTimeout)
	inst.WaitAdviceAbsent(t, func() map[string]any { return getInbox(ctx, t, inst) }, id, adviceTimeout)
}

// Feature: inbox-proactive-advice — counterpart follow-up progress ping
func Test_Inbox_Advice_CounterpartProgressPing(t *testing.T) {
	verifies(t, "inbox-proactive-advice", "Counterpart follow-up update notifies the operator")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(600, inboxGroupID, true, "@alice 廠商登入失敗", true),
	)
	_ = waitAdviceNotice(t, inst)
	advice := listAdvice(ctx, t, inst)
	id := int64(readNumber(t, advice[0], "id"))

	summary := "廠商補充 ErrorCode 99"
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.GroupReevalUpdateRule(601, id, summary),
		harness.AdviceSuggestRule(),
		harness.ClassifierYesRule(),
		pingRule(),
	}})
	feed.Push(harness.ObservedText(601, inboxGroupID, true, "ErrorCode 99 了", true))
	inst.WaitChatJSONL(t, inboxGroupID, 2, eventTimeout)
	forceAdviceTick(ctx, t, inst)

	progress := inst.Bot.WaitDelivered(t, inst.ChatID, "有新進展", adviceTimeout)
	want := "建議 A-" + formatTodoID(float64(id)) + " 有新進展：" + summary
	if progress.Text() != want {
		t.Fatalf("progress = %q want %q", progress.Text(), want)
	}
}

// Feature: inbox-proactive-advice — topic group holds unassigned inbound
func Test_Inbox_Advice_TopicGroupHoldsInbound(t *testing.T) {
	verifies(t, "inbox-proactive-advice", "Bounded analysis of captured text")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(700, inboxGroupID, true, "@alice 請安排 Archer 會議", true),
	)
	_ = waitAdviceNotice(t, inst)
	before := inst.CountAdviceNotices(inst.ChatID)

	// Follow-up inbound while open suggestion exists: no new home notice.
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.GroupReevalUpdateRule(701, int64(readNumber(t, listAdvice(ctx, t, inst)[0], "id")), "Archer 跟進"),
		harness.AdviceSuggestRule(),
		harness.ClassifierYesRule(),
		pingRule(),
	}})
	feed.Push(harness.ObservedText(701, inboxGroupID, true, "再約 Archer 嘍", true))
	inst.WaitChatJSONL(t, inboxGroupID, 2, eventTimeout)
	forceAdviceTick(ctx, t, inst)
	time.Sleep(3 * time.Second)
	if inst.CountAdviceNotices(inst.ChatID) != before {
		t.Fatalf("topic group created a new advice notice: before=%d after=%d", before, inst.CountAdviceNotices(inst.ChatID))
	}
}

// Feature: inbox-proactive-advice — Telegram add-to-todo button + auth
func Test_Inbox_Advice_TelegramTodoButton(t *testing.T) {
	verifies(t, "inbox-proactive-advice", "Add to todos from the Telegram Advice notification")
	verifies(t, "inbox-proactive-advice", "Telegram button callbacks are authorized")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(800, inboxGroupID, true, "@alice 請建立待辦", true),
	)
	notice := waitAdviceNotice(t, inst)
	data := findCallbackPrefix(t, inst, "advice:add:")
	advice := listAdvice(ctx, t, inst)
	id := int64(readNumber(t, advice[0], "id"))

	// Non-allowed user is rejected.
	other := int64(9999)
	inst.Bot.PressButton(inst.ChatID, other, notice.ResultMessageID, data)
	harness.Eventually(t, eventTimeout, "unauthorized callback answer", func() bool {
		for _, req := range inst.Bot.ListRequests() {
			if req.Method == "answerCallbackQuery" && strings.Contains(formatAny(req.Params["text"]), "沒有權限") {
				return true
			}
		}
		return false
	})

	inst.Bot.PressButton(inst.ChatID, inst.UserID, notice.ResultMessageID, data)
	harness.Eventually(t, eventTimeout, "advice todo_ref set", func() bool {
		items := listAdvice(ctx, t, inst)
		for _, item := range items {
			if int64(readNumber(t, item, "id")) == id && item["todo_ref"] != nil && item["todo_ref"] != "" {
				return true
			}
		}
		return false
	})
}

// Feature: inbox-proactive-advice — Telegram 已處理／不需要 buttons
func Test_Inbox_Advice_TelegramDismissButton(t *testing.T) {
	verifies(t, "inbox-proactive-advice", "Add to todos from the Telegram Advice notification")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(801, inboxGroupID, true, "@alice 報價單我寄了", true),
	)
	notice := waitAdviceNotice(t, inst)
	id := int64(readNumber(t, listAdvice(ctx, t, inst)[0], "id"))
	if data := findCallbackPrefix(t, inst, "advice:not_needed:"); data != fmt.Sprintf("advice:not_needed:%d", id) {
		t.Fatalf("not needed callback = %q", data)
	}
	answered := func(text string) func() bool {
		return func() bool {
			for _, req := range inst.Bot.ListRequests() {
				if req.Method == "answerCallbackQuery" && formatAny(req.Params["text"]) == text {
					return true
				}
			}
			return false
		}
	}

	// spectra-scenario: inbox-proactive-advice / Mark as handled from Telegram
	inst.Bot.PressButton(inst.ChatID, inst.UserID, notice.ResultMessageID, findCallbackPrefix(t, inst, "advice:handled:"))
	harness.Eventually(t, eventTimeout, "handled answer", answered("已標為已處理"))
	inst.WaitAdviceAbsent(t, func() map[string]any { return getInbox(ctx, t, inst) }, id, eventTimeout)

	inst.Bot.PressButton(inst.ChatID, inst.UserID, notice.ResultMessageID, fmt.Sprintf("advice:not_needed:%d", id))
	harness.Eventually(t, eventTimeout, "already dismissed answer", answered("這則建議已略過"))
}

func findCallbackPrefix(t *testing.T, inst *harness.Instance, prefix string) string {
	t.Helper()
	for _, req := range inst.Bot.ListDelivered(inst.ChatID) {
		markup, _ := req.Params["reply_markup"].(map[string]any)
		if markup == nil {
			continue
		}
		rows, _ := markup["inline_keyboard"].([]any)
		for _, row := range rows {
			buttons, _ := row.([]any)
			for _, button := range buttons {
				obj, _ := button.(map[string]any)
				data, _ := obj["callback_data"].(string)
				if strings.HasPrefix(data, prefix) {
					return data
				}
			}
		}
	}
	t.Fatalf("no callback_data with prefix %q", prefix)
	return ""
}

func formatAny(value any) string {
	if value == nil {
		return ""
	}
	if s, ok := value.(string); ok {
		return s
	}
	return ""
}
