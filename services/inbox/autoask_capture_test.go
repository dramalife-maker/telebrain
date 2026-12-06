package inbox_test

import (
	"testing"
	"time"

	"telebrain/application/userclient/unit_test/fake"
	domain "telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
	"telebrain/services/inbox"
)

func outgoing(messageID int64, text string) userclient.Observed {
	return userclient.Observed{MessageID: messageID, ChatID: adviceChatID, IsGroup: true, Outgoing: true, Text: str(text), Date: "2026-11-22T14:00:00+08:00"}
}

// Feature: 自動代發不算擁有者發言
//
//	Scenario: 擷取擁有者帳號的訊息時，自動代發的不存、手動的與別的照存；更新比送出回傳先到也認得（決定性的順序）
//	  Given 一筆 pending 的自動代發（還沒有訊息 id）、一筆 pending 的手動代發，與一個群組擷取
//	  When 先收到自動代發文字的更新（回傳還沒到），再標成 sent，再收到同一則（已知 id）與擁有者自己的一句、手動代發文字的更新
//	  Then 自動代發的兩次更新都不存；擁有者自己的一句與手動代發的存下來
//
// spectra-scenario: advice-auto-ask / Update arriving before the send returns is still recognised
func Test_Capture_AutomaticSendsAreNotTheOwnerSpeaking(t *testing.T) {
	ctx := t.Context()
	fixture := newAdviceFixture(t)
	capture := &inbox.Capture{
		Settings: inboxSettings(nil), Sessions: fake.Sessions{}, SessionPath: "x", FeedOverride: true, Store: fixture.store, Auto: fixture.outbound,
	}
	capture.Settings.(*fake.Settings).Result.Config.Inbox.GroupWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: adviceChatID}}
	id := sentBatchOf(t, fixture)
	autoText := "（助理代問）想確認一下，數量大約多少呢？"
	pending, _, err := fixture.outbound.Begin(ctx, domain.NewOutbound{AdviceID: id, Origin: domain.OutboundAuto, Kind: domain.OutboundQuestion, Text: autoText, ChatID: adviceChatID}, fixture.now)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := fixture.outbound.Begin(ctx, domain.NewOutbound{AdviceID: id, Origin: domain.OutboundManual, Kind: domain.OutboundQuestion, Text: "手動送的一句", ChatID: adviceChatID, IdempotencyKey: "k1"}, fixture.now); err != nil {
		t.Fatal(err)
	}

	capture.Observe(ctx, outgoing(5000, autoText))
	afterEarlyUpdate := capturedTexts(t, fixture)
	if err := fixture.outbound.MarkSent(ctx, pending, 5000); err != nil {
		t.Fatal(err)
	}
	capture.Observe(ctx, outgoing(5000, autoText))
	capture.Observe(ctx, outgoing(5001, "我自己回的一句"))
	capture.Observe(ctx, outgoing(5002, "手動送的一句"))

	stored := capturedTexts(t, fixture)
	if len(afterEarlyUpdate) != 1 || len(stored) != 3 || stored[1] != "我自己回的一句" || stored[2] != "手動送的一句" {
		t.Fatalf("after the early update %v, finally %v", afterEarlyUpdate, stored)
	}
}

// sentBatchOf is the id of the advice the fixture delivers for one counterpart message.
func sentBatchOf(t *testing.T, fixture *adviceFixture) int64 {
	t.Helper()
	fixture.capture(t, domain.In, 1, 30, "請幫我報價")
	fixture.tick(t)
	return fixture.active(t)[0].ID
}

func capturedTexts(t *testing.T, fixture *adviceFixture) []string {
	t.Helper()
	records, err := fixture.store.Read(adviceChatID)
	if err != nil {
		t.Fatal(err)
	}
	texts := make([]string, 0, len(records))
	for _, record := range records {
		if record.Text != nil {
			texts = append(texts, *record.Text)
		}
	}
	return texts
}

// Feature: 自動代發不算擁有者發言
//
//	Scenario: 自動代發的更新先到時，建議不會因此被重新評估或擁有者介入擋住
//	  Given 內容 15 分鐘前的建議，與一筆 pending 的自動代發，更新比回傳先到
//	  When 擷取該更新後 tick（重新評估與自動詢問）
//	  Then 重新評估沒有被呼叫（呼叫會讓 tick 回錯誤）；自動詢問仍然可以送
//
// spectra-scenario: advice-auto-ask / Update arriving before the send returns is still recognised
func Test_Capture_AnAutomaticSendDoesNotStartAReevaluationOrBlockAsking(t *testing.T) {
	fixture := newAutoFixture(t)
	fixture.runner.AutoAsk = fixture.asker
	capture := &inbox.Capture{Settings: inboxSettings(nil), Sessions: fake.Sessions{}, SessionPath: "x", FeedOverride: true, Store: fixture.store, Auto: fixture.outbound}
	capture.Settings.(*fake.Settings).Result.Config.Inbox.GroupWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: adviceChatID}}
	autoText := "（助理代問）想確認一下，數量大約多少呢？"
	if _, _, err := fixture.outbound.Begin(t.Context(), domain.NewOutbound{AdviceID: fixture.id, Origin: domain.OutboundAuto, Kind: domain.OutboundQuestion, Text: autoText, ChatID: adviceChatID}, fixture.now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	update := outgoing(5000, autoText)
	update.Date = fixture.now.Add(-time.Minute).Format(time.RFC3339)

	capture.Observe(t.Context(), update)
	fixture.tick(t)

	if len(fixture.sender.sent()) != 1 {
		t.Fatalf("sent %v", fixture.sender.sent())
	}
}
