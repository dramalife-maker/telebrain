package inbox_test

import (
	"encoding/json"
	"testing"
	"time"

	"telebrain/domain/inbox"
	"telebrain/domain/untrusted/untrustedtest"
)

// injectedRecords are an inbound and an outbound record above watermark 10 of chat 1, with the text, the sender, the
// chat and topic names and the alias they were addressed by all set to payload.
func injectedRecords(payload string) []inbox.Record {
	thread := "5"
	record := func(id int64, direction inbox.Direction) inbox.Record {
		return inbox.Record{
			MessageID: id, ChatID: 1, ThreadID: &thread, Direction: direction, From: &payload, Date: "2026-12-07 09:00:00",
			ChatTitle: &payload, ThreadTitle: &payload, Text: &payload, Group: true,
			ToOwner: &inbox.ToOwner{Kind: inbox.AddressedByAlias, Alias: payload},
		}
	}
	return []inbox.Record{record(11, inbox.In), record(12, inbox.Out), record(13, inbox.In)}
}

// injectedResult is an analysis result whose every text an agent wrote is payload.
func injectedResult(payload string) string {
	result, _ := json.Marshal(inbox.AdviceAnalysisResult{
		Decision: "suggest", Title: payload, Summary: payload, Facts: []string{payload}, Questions: []string{payload},
		NextStep: payload, ReplyDraft: &payload, Memo: &inbox.AdviceMemo{Title: payload, Content: payload, Tag: payload},
		Tracking: &inbox.AdviceTracking{WaitingOn: payload, WaitingFor: payload},
	})
	return string(result)
}

// Feature: 收件匣 prompt 擋得住偽造的標記
//
//	Scenario: 別人的訊息、寄件人、聊天名稱、模型寫的分析結果都放進 Payload，組出來的分析、重新評估、群組評估、內容摘要、
//	          習慣學習、催促草稿 prompt 與討論參考都沒有可被當真的偽造標記
//	  Given 文字、寄件人、聊天與話題名稱、點名的別名都是 untrustedtest.Payload 的紀錄；每個欄位都是 Payload 的分析結果、
//	        提議、回答與快照
//	  When 經由正式的組裝函式組出每一個 prompt
//	  Then 沒有偽造的標籤，真區塊裡沒有角括號，區塊外沒有一行以偽造的標頭開頭
//
// 擁有者自己用帳號送出的話（DiscussionNote 的 SentByOwner）照設計以擁有者的話放在區塊外，不在這張表裡；擁有者的名字與別名
// 是擁有者自己設定的。
func Test_InboxPrompts_KeepForgedMarkersOut(t *testing.T) {
	payload := untrustedtest.Payload
	records := injectedRecords(payload)
	anchors := []*inbox.Record{&records[0], &records[2]}
	snapshot, _, _ := inbox.SnapshotFromAnchorRecords(anchors)
	result := injectedResult(payload)
	watermark := int64(10)
	sentAt := time.Date(2026, 12, 7, 1, 0, 0, 0, time.UTC)
	reason := inbox.DismissNotNeeded
	answers, _ := json.Marshal(map[string]string{payload: payload})
	proposal, _ := json.Marshal(map[string]string{"reply_draft": payload})
	batch := inbox.AdviceBatch{
		ID: 3, SourceChatID: 1, SourceThreadKey: "5", SourceChatTitle: &payload, SourceThreadTitle: &payload,
		InputSnapshot: snapshot, ResultJSON: &result, ReevalWatermark: &watermark, SentAt: &sentAt,
		AnswersJSON: new(string(answers)), ProposalJSON: new(string(proposal)), PhotoPaths: []string{"C:/inbox/photo.jpg"},
	}
	suggestions := []inbox.OpenSuggestion{{ID: 4, SourceChatTitle: &payload, SourceThreadTitle: &payload, Summary: payload, Reason: &reason}}
	owner := inbox.PromptOwner{Name: "Power", Aliases: []string{"P"}}
	habits := inbox.PromptHabits([]inbox.Habit{{MemoryID: 1, Text: payload}}, 1)
	detail, _ := json.Marshal(map[string]string{"draft": payload, "sent": payload, "question": payload, "answer": payload})
	adviceID := int64(3)
	decision := inbox.OwnerDecision{
		AdviceID: &adviceID, SourceChatID: 1, SourceChatTitle: &payload, Action: inbox.DecisionSend, Detail: new(string(detail)),
		CreatedAt: sentAt, AdviceTitle: payload, Kind: inbox.KindAction,
	}
	answerDecision := decision
	answerDecision.Action = inbox.DecisionAnswer
	triggers := []*inbox.Record{&records[1], &records[2]}

	prompts := map[string]string{
		"BuildAdvicePrompt":             inbox.WithOwnerHabits(inbox.WithOwner(inbox.BuildAdvicePrompt(snapshot, suggestions, suggestions), owner, "2026-12-07", true), habits),
		"BuildReevalPrompt":             inbox.WithOwnerHabits(inbox.WithOwner(inbox.BuildReevalPrompt(batch.BuildReevalInput(records, true), inbox.ReevalWithReply, "2026-12-07"), owner, "", false), habits),
		"BuildReevalPrompt counterpart": inbox.BuildReevalPrompt(batch.BuildCounterpartReevalInput(records), inbox.ReevalTracked, "2026-12-07"),
		"BuildGroupReevalPrompt": inbox.BuildGroupReevalPrompt(inbox.BuildGroupReevalInput([]inbox.AdviceBatch{batch}, triggers),
			map[int64]inbox.ReevalLevel{3: inbox.ReevalWithReply}, "2026-12-07"),
		"BuildTopicSummaryPrompt": inbox.BuildTopicSummaryPrompt(records),
		"BuildHabitPrompt": inbox.BuildHabitPrompt(inbox.HabitInput{
			Decisions: []inbox.OwnerDecision{decision, answerDecision}, Adopted: []inbox.Habit{{MemoryID: 1, Text: payload}}, Rejected: []string{payload},
		}),
		"BuildNudgePrompt": inbox.BuildNudgePrompt(batch.BuildReevalInput(records, true)),
		"DiscussionNote":   inbox.DiscussionNote(batch),
	}
	for name, prompt := range prompts {
		untrustedtest.AssertNoForgery(t, name, prompt)
	}
}
