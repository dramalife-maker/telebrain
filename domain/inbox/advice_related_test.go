package inbox_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"telebrain/domain/inbox"
)

func relatedBatch(id, chat int64, thread, summary string) inbox.AdviceBatch {
	result := fmt.Sprintf(`{"decision":"suggest","summary":%q}`, summary)
	return inbox.AdviceBatch{ID: id, SourceChatID: chat, SourceThreadKey: thread, ResultJSON: &result, Status: inbox.AdviceSent}
}

// Feature: 相關卡片
//
//	Scenario: 同話題加 2、只同聊天加 1、摘要每個相同二元組加 1，取 2 分以上依分數與編號
//	  Given 目標摘要「部署時間」與同話題、同聊天不同話題、他群相近摘要、他群無關、目標自己的卡片
//	  When 取相關 3 張與 10 張
//	  Then 依分數高到低、同分編號大者先；原因與狀態正確；1 分與 0 分不列
//
// spectra-scenario: inbox-http-api / Related lists the same-tag memory and the same-chat Advice
// spectra-scenario: inbox-http-api / Unrelated items are not listed
func Test_RelatedCards_ScoresReasonsAndStatus(t *testing.T) {
	done := time.Now()
	target := relatedBatch(212, 1, "7", "部署時間")
	sameTopic := relatedBatch(188, 1, "7", "週會紀錄")
	sameTopic.ResolvedAt = &done
	sameChatSimilar := relatedBatch(190, 1, "8", "改部署時間") // 1 + 3
	sameChatSimilar.TodoIDs = []int64{12}
	otherChatSimilar := relatedBatch(195, 2, "", "部署時間改了") // 3
	others := []inbox.AdviceBatch{
		target, sameTopic, sameChatSimilar, otherChatSimilar,
		relatedBatch(200, 1, "9", "午餐"),   // 1
		relatedBatch(201, 2, "7", "停車公告"), // 0
		relatedBatch(202, 2, "", "部署"),    // 1
	}
	described := func(cards []inbox.RelatedCard) []string {
		result := []string{}
		for _, card := range cards {
			result = append(result, fmt.Sprintf("%d %s %s %s", card.ID, card.Summary, card.Status, card.Reason))
		}
		return result
	}

	all := described(inbox.RelatedCards(target, others, 10))
	top := described(inbox.RelatedCards(target, others, 2))

	want := []string{
		"190 改部署時間 已轉待辦 同群組、內容相近",
		"195 部署時間改了 待處理 內容相近",
		"188 週會紀錄 已處理 同話題",
	}
	if !slices.Equal(all, want) || !slices.Equal(top, want[:2]) {
		t.Fatalf("all = %q, top = %q", all, top)
	}
}

// Feature: 建議連著的待辦
//
//	Scenario: 一筆顯示「T-12」，多筆顯示「T-12 等 2 筆」，沒有則為空
//
// spectra-scenario: entity-id-prefix / Several todos for one advice
func Test_TodoLabel(t *testing.T) {
	got := []string{inbox.TodoLabel(nil), inbox.TodoLabel([]int64{12}), inbox.TodoLabel([]int64{12, 15}), inbox.TodoLabel([]int64{3, 4, 9})}

	if !slices.Equal(got, []string{"", "T-12", "T-12 等 2 筆", "T-3 等 3 筆"}) {
		t.Fatalf("labels %q", got)
	}
}
