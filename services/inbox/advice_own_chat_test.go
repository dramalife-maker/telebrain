package inbox_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
)

const otherChatID = int64(-100200)

// suggestion records a delivered advice of a chat, in topic 9, that an analysis could be told about.
func (fixture *adviceFixture) suggestion(t *testing.T, chatID, message int64, title string, dismissed bool) int64 {
	t.Helper()
	ctx := t.Context()
	id, created, err := fixture.repository.CreateBatch(ctx, domain.NewAdviceBatch{
		SourceChatID: chatID, SourceThreadKey: "9", ChatTitle: &title, InputSnapshot: "snapshot", HomeChatID: homeChatID,
		Sources: []domain.SourceRef{{ChatID: chatID, ThreadKey: "9", MessageID: message}}, SnapshotMaxMessageID: message,
	}, fixture.now)
	if err != nil || !created {
		t.Fatalf("create: %v %v", created, err)
	}
	result := fmt.Sprintf(`{"decision":"suggest","summary":"%s的摘要","facts":[],"questions":[],"next_step":"回覆","reply_draft":"好嗎？"}`, title)
	for _, step := range []func() (bool, error){
		func() (bool, error) {
			return fixture.repository.ReserveAnalysis(ctx, id, fixture.now, 3, 10*time.Minute)
		},
		func() (bool, error) { return fixture.repository.RecordSuccess(ctx, id, result, fixture.now) },
		func() (bool, error) {
			return fixture.repository.ReserveDelivery(ctx, id, fixture.now, 3, 10*time.Minute)
		},
		func() (bool, error) {
			return fixture.repository.RecordDeliverySuccess(ctx, id, 800+message, nil, fixture.now)
		},
	} {
		if ok, err := step(); err != nil || !ok {
			t.Fatalf("deliver: %v %v", ok, err)
		}
	}
	if dismissed {
		if err := fixture.repository.Dismiss(ctx, id, nil, fixture.now); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

// ownChatFixture has two whitelisted chats, each with one open and one dismissed suggestion; allowed says whether the
// chat the new messages come from allows automatic asking (the other one always does).
func ownChatFixture(t *testing.T, allowed bool) (fixture *adviceFixture, own, others []int64) {
	t.Helper()
	fixture = newAdviceFixture(t)
	fixture.config.Inbox.GroupWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: adviceChatID, AllowAutoAsk: allowed}, {ChatID: otherChatID, AllowAutoAsk: true}}
	own = []int64{fixture.suggestion(t, adviceChatID, 1, "本群未結", false), fixture.suggestion(t, adviceChatID, 2, "本群略過", true)}
	others = []int64{fixture.suggestion(t, otherChatID, 3, "他群未結", false), fixture.suggestion(t, otherChatID, 4, "他群略過", true)}
	return fixture, own, others
}

// Feature: 自動送出的草稿只看自己的聊天
//
//	Scenario: 允許自動詢問的聊天，分析只看得到同一聊天的建議；其他聊天照舊列全部（advice-auto-ask: Drafts that may be sent automatically see only their own chat）
//	  Given 本聊天與另一聊天各一則未結、一則剛略過的建議
//	  When 本聊天的新訊息被分析，本聊天分別允許與不允許自動詢問（全域開關是關的）
//	  Then 允許時 prompt 只有本聊天兩則，沒有另一聊天的編號、名稱與摘要；不允許時四則都在
//
// spectra-scenario: advice-auto-ask / Other chats' suggestions are left out
// spectra-scenario: advice-auto-ask / Chats without automatic asking are unchanged
func Test_AdviceRunner_AnAutoAskChatIsAnalyzedWithItsOwnSuggestionsOnly(t *testing.T) {
	for _, allowed := range []bool{true, false} {
		fixture, own, others := ownChatFixture(t, allowed)
		fixture.capture(t, domain.In, 500, 30, "請確認活動名單範圍")

		fixture.tick(t)

		if len(fixture.script.prompts) != 1 {
			t.Fatalf("allowed %v: %d prompts", allowed, len(fixture.script.prompts))
		}
		prompt := fixture.script.prompts[0]
		for _, id := range own {
			if !strings.Contains(prompt, fmt.Sprintf("- id %d |", id)) {
				t.Fatalf("allowed %v: the prompt lacks the own suggestion %d:\n%s", allowed, id, prompt)
			}
		}
		for _, id := range others {
			if strings.Contains(prompt, fmt.Sprintf("- id %d |", id)) == allowed {
				t.Fatalf("allowed %v: other suggestion %d:\n%s", allowed, id, prompt)
			}
		}
		if strings.Contains(prompt, "他群") == allowed {
			t.Fatalf("allowed %v: text of the other chat:\n%s", allowed, prompt)
		}
	}
}

// Feature: 自動送出的草稿只看自己的聊天
//
//	Scenario: 允許自動詢問的聊天，分析不能把訊息判成另一聊天建議的重複
//	  Given 另一聊天一則未結建議
//	  When 本聊天的分析回 duplicate 指向它
//	  Then 這次分析記為失敗
//
// spectra-scenario: advice-auto-ask / Other chats' suggestions are left out
func Test_AdviceRunner_AnAutoAskChatCannotDuplicateAnotherChat(t *testing.T) {
	fixture, _, others := ownChatFixture(t, true)
	fixture.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) {
		return fmt.Sprintf(`{"decision":"duplicate","summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null,"duplicate_of":%d}`, others[0]), nil
	}
	fixture.capture(t, domain.In, 500, 30, "請確認活動名單範圍")

	fixture.tick(t)

	analyzed := statusOf(t, fixture, others[len(others)-1]+1)
	if analyzed.LastError == nil || analyzed.Status != domain.AdvicePendingAnalysis {
		t.Fatalf("status %v, error %v", analyzed.Status, analyzed.LastError)
	}
}

// Feature: 自動送出的草稿只看自己的聊天
//
//	Scenario: 重新評估（單則與整組）的輸入本來就只含本聊天
//	  Given 另一聊天有未結建議與訊息，本聊天一則已送出的建議
//	  When 本聊天有新訊息而重新評估
//	  Then 輸入沒有另一聊天的任何文字
//
// spectra-scenario: advice-auto-ask / Other chats' suggestions are left out
func Test_AdviceRunner_ReevaluationOfAnAutoAskChatReadsItsOwnChatOnly(t *testing.T) {
	for _, single := range []bool{false, true} {
		fixture, _, _ := ownChatFixture(t, true)
		fixture.capture(t, domain.In, 500, 30, "請確認活動名單範圍")
		fixture.tick(t)
		advice := fixture.active(t)
		id := advice[len(advice)-1].ID
		foreign := domain.Record{MessageID: 601, ChatID: otherChatID, Direction: domain.In, From: str("carol"), Date: fixture.now.Format(time.RFC3339), Text: str("他群的訊息")}
		if _, err := fixture.store.Append(foreign); err != nil {
			t.Fatal(err)
		}
		fixture.now = fixture.now.Add(time.Hour)
		fixture.capture(t, domain.In, 502, 1, "補充一下")
		var inputs []string
		fixture.script.group = func(_ context.Context, input string, _ bool) (string, error) {
			inputs = append(inputs, input)
			return fmt.Sprintf(`{"assignments":[{"message_id":502,"advice_id":%d}],"suggestions":[]}`, id), nil
		}
		fixture.script.reevaluat = func(_ context.Context, input string, _ bool) (string, error) {
			inputs = append(inputs, input)
			return `{"decision":"unchanged"}`, nil
		}
		if single {
			fixture.capture(t, domain.Out, 503, 1, "收到")
			fixture.age(t, id)
		}

		fixture.tick(t)

		if len(inputs) != 1 || !strings.Contains(inputs[0], "補充一下") || strings.Contains(inputs[0], "他群") {
			t.Fatalf("single %v: inputs %q", single, inputs)
		}
	}
}

// Feature: 自動送出的草稿只看自己的聊天
//
//	Scenario: 沒限縮的分析裡，模型寫的標記不會存下來，建議不符自動詢問資格
//	  Given 不允許自動詢問的聊天，分析輸出帶 own_chat_draft
//	  When 分析並送達後，把該聊天視為已允許來判斷資格
//	  Then result_json 沒有標記，判斷結果是草稿看過其他聊天
//
// spectra-scenario: advice-auto-ask / Draft written before the restriction is not sent
func Test_AdviceRunner_AModelCannotMarkItsOwnDraft(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) {
		return `{"decision":"suggest","title":"t","summary":"s","facts":[],"questions":["q"],"next_step":"n","reply_draft":"好嗎？","own_chat_draft":"yes"}`, nil
	}

	delivered := fixture.delivered(t)

	facts, err := fixture.repository.ListAutoAskFacts(t.Context())
	if err != nil || len(facts) != 1 || delivered.ResultJSON == nil || strings.Contains(*delivered.ResultJSON, domain.OwnChatDraftKey) {
		t.Fatalf("facts %d, err %v, result %v", len(facts), err, delivered.ResultJSON)
	}
	verdict := domain.AutoAskVerdict(domain.AutoAskCase{FeatureOn: true, ChatAllowed: true, Now: fixture.now.Add(15 * time.Minute), Facts: facts[0]})
	if verdict != domain.AutoAskSawOtherChats {
		t.Fatalf("verdict %q", verdict)
	}
}
