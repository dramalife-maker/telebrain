package inbox_test

import (
	"net/http"
	"testing"

	"telebrain/database/repository"
	domain "telebrain/domain/inbox"
)

// Feature: 自動詢問的畫面資料
//
//	Scenario: 清單的每則建議帶自動送出次數，討論串列出助理代問與未自動送出的原因
//	  Given 一則建議有一筆自動送出、一筆失敗的自動、一筆被拒絕的自動（含數字）與一筆手動送出
//	  When GET 清單與討論串
//	  Then auto_ask_count 為 1；討論串的 outbound 有 origin auto 的送出、「未送出：問題含數字」的拒絕，與手動的
//
// spectra-scenario: advice-auto-ask / Card shows the automatic count
func Test_AutoAskCount_AndTheAutomaticEntriesOfTheThread(t *testing.T) {
	f := newFixture(t)
	outbound := repository.NewInboxAdviceOutboundRepository(f.db)
	f.thread.WithSend(onSwitch(false), outbound, recordsFake{})
	id := f.sentAdvice(t)
	ask := func(text string) domain.NewOutbound {
		return domain.NewOutbound{AdviceID: id, Origin: domain.OutboundAuto, Kind: domain.OutboundQuestion, Text: text, ChatID: -100777}
	}
	sent, _, _ := outbound.Begin(t.Context(), ask("（助理代問）數量多少？"), f.now)
	_ = outbound.MarkSent(t.Context(), sent, 7001)
	failed, _, _ := outbound.Begin(t.Context(), ask("（助理代問）交期呢？"), f.now)
	_ = outbound.MarkFailed(t.Context(), failed, "send_failed")
	_ = outbound.Reject(t.Context(), ask("電話 0912"), "digits", f.now)
	manual, _, _ := outbound.Begin(t.Context(), domain.NewOutbound{AdviceID: id, Origin: domain.OutboundManual, Kind: domain.OutboundDraft, Text: "手動", ChatID: -100777}, f.now)
	_ = outbound.MarkSent(t.Context(), manual, 7002)

	_, list := f.call(t, http.MethodGet, "/api/inbox")
	_, thread := f.call(t, http.MethodGet, "/api/inbox/advice/"+itoa(id)+"/thread")

	advice, _ := list["advice"].([]any)
	item, _ := advice[0].(map[string]any)
	entries, _ := thread["outbound"].([]any)
	if item["auto_ask_count"] != float64(1) || len(entries) != 4 {
		t.Fatalf("count %v, entries %v", item["auto_ask_count"], entries)
	}
	rejected, _ := entries[2].(map[string]any)
	if rejected["origin"] != "auto" || rejected["status"] != "rejected" || rejected["error"] != "問題含數字" {
		t.Fatalf("rejected entry %v", rejected)
	}
}
