package inbox_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
	"telebrain/domain/memory"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

// silentMemoryNotice tells no session.
type silentMemoryNotice struct{}

func (silentMemoryNotice) Added(context.Context, string, memory.Scope)   {}
func (silentMemoryNotice) Updated(context.Context, string, memory.Scope) {}

// informational delivers an informational advice with a memo.
func (fixture *adviceFixture) informational(t *testing.T) domain.AdviceBatch {
	t.Helper()
	fixture.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) { return fyiJSON, nil }
	return fixture.delivered(t)
}

// pressOn is a press of a button under the delivered notice of the advice.
func pressOn(advice domain.AdviceBatch, data string, user int64) telegram.CallbackQuery {
	query := pressQuery(data, user)
	query.Message.Chat.ID, query.Message.MessageID = advice.HomeChatID, *advice.SentMessageID
	return query
}

func (fixture *adviceFixture) memories(t *testing.T) []string {
	t.Helper()
	var contents []string
	if err := fixture.db.Raw("SELECT content FROM memories WHERE chat_id IS NULL ORDER BY id").Scan(&contents).Error; err != nil {
		t.Fatal(err)
	}
	return contents
}

// ownerAndColleague lets the owner (42) and a second user (7702) press buttons in the home chat.
var ownerAndColleague = telegram.NewAllowlist(settingsdomain.ChatConfig{Allowed: map[int64]settingsdomain.ChatAccess{homeChatID: {UserIDs: []int64{42, 7702}}}})

// Feature: 從建議通知記下來
//
//	Scenario: 只有擁有者能記；記下後存成全域記憶、建議離開清單，按鈕換成記憶編號，再按只回已記下
//	  Given 一則帶記憶草稿的知會建議，使用者 7702 在允許名單內但不是擁有者
//	  When 7702 按記下來、擁有者按記下來、擁有者按已記下
//	  Then 7702 被拒絕且沒有記憶、鍵盤不變；擁有者按後有一筆草稿內容的記憶、建議被略過、鍵盤只剩「已記下 M-1」；再按沒有新的記憶
//
// spectra-scenario: inbox-proactive-advice / Owner saves the memo
// spectra-scenario: inbox-proactive-advice / Another allowed user presses it
func Test_Buttons_MemoIsSavedForTheOwnerOnly(t *testing.T) {
	fixture := newAdviceFixture(t)
	advice := fixture.informational(t)
	buttons, _ := fixture.trackingButtons()
	bot := &botFake{}
	memo := fmt.Sprintf("advice:memo:%d", advice.ID)

	buttons.Handle(t.Context(), bot, ownerAndColleague, pressOn(advice, memo, 7702))
	if !slices.Equal(bot.answers, []string{"只有擁有者可以操作這個按鈕"}) || len(bot.keyboards) != 0 || len(fixture.memories(t)) != 0 {
		t.Fatalf("answers %v, keyboards %+v, memories %v", bot.answers, bot.keyboards, fixture.memories(t))
	}

	buttons.Handle(t.Context(), bot, ownerAndColleague, pressOn(advice, memo, 42))
	saved := fmt.Sprintf("advice:saved:%d", advice.ID)
	buttons.Handle(t.Context(), bot, ownerAndColleague, pressOn(advice, saved, 42))

	if !slices.Equal(bot.answers[1:], []string{"已記下 M-1", "已記下"}) || !slices.Equal(fixture.memories(t), []string{"2026-12-11 18:00 部署"}) || fixture.batch(t, advice.ID).DismissedAt == nil {
		t.Fatalf("answers %v, memories %v", bot.answers, fixture.memories(t))
	}
	if len(bot.keyboards) != 1 || !slices.Equal(keyboardData(bot.keyboards[0]), []string{saved}) || bot.keyboards[0].InlineKeyboard[0][0].Text != "已記下 M-1" {
		t.Fatalf("keyboards %+v", bot.keyboards)
	}
}

// Feature: 從建議通知記下來
//
//	Scenario: 不能記的情況：記憶已滿、建議沒有草稿、建議已略過
//	  Given 三則建議：全域記憶已達上限的知會、沒有草稿的一般建議、已略過的知會
//	  When 擁有者按記下來
//	  Then 依序跳出上限說明且鍵盤不變、建議仍開啟；回「這則沒有要記的內容」並換回加入待辦的鍵盤；回「這則建議已略過」並移除鍵盤；都沒有新記憶
//
// spectra-scenario: inbox-proactive-advice / Memories are full
func Test_Buttons_MemoRefusals(t *testing.T) {
	t.Run("full", func(t *testing.T) {
		fixture := newAdviceFixture(t)
		advice := fixture.informational(t)
		for index := range memory.MaxCount {
			if err := fixture.db.Exec("INSERT INTO memories (content, created_at) VALUES (?, ?)", fmt.Sprintf("m%d", index), "2026-11-22T06:00:00Z").Error; err != nil {
				t.Fatal(err)
			}
		}
		bot := pressMemo(t, fixture, advice)
		if !strings.Contains(bot.answers[0], "上限") || !bot.alerts[0] || len(bot.keyboards) != 0 || len(fixture.memories(t)) != memory.MaxCount || fixture.batch(t, advice.ID).DismissedAt != nil {
			t.Fatalf("answers %v, keyboards %+v", bot.answers, bot.keyboards)
		}
	})
	t.Run("no memo", func(t *testing.T) {
		fixture := newAdviceFixture(t)
		advice := fixture.delivered(t)
		bot := pressMemo(t, fixture, advice)
		if bot.answers[0] != "這則沒有要記的內容" || len(bot.keyboards) != 1 || keyboardData(bot.keyboards[0])[0] != fmt.Sprintf("advice:add:%d", advice.ID) || len(fixture.memories(t)) != 0 {
			t.Fatalf("answers %v, keyboards %+v", bot.answers, bot.keyboards)
		}
	})
	t.Run("dismissed", func(t *testing.T) {
		fixture := newAdviceFixture(t)
		advice := fixture.informational(t)
		if err := fixture.repository.Dismiss(t.Context(), advice.ID, nil, fixture.now); err != nil {
			t.Fatal(err)
		}
		bot := pressMemo(t, fixture, advice)
		if bot.answers[0] != "這則建議已略過" || len(bot.keyboards) != 1 || len(bot.keyboards[0].InlineKeyboard) != 0 || len(fixture.memories(t)) != 0 {
			t.Fatalf("answers %v, keyboards %+v", bot.answers, bot.keyboards)
		}
	})
}

func pressMemo(t *testing.T, fixture *adviceFixture, advice domain.AdviceBatch) *botFake {
	t.Helper()
	buttons, _ := fixture.trackingButtons()
	bot := &botFake{}
	buttons.Handle(t.Context(), bot, ownerAndColleague, pressOn(advice, fmt.Sprintf("advice:memo:%d", advice.ID), 42))
	if len(bot.answers) != 1 {
		t.Fatalf("answers %v", bot.answers)
	}
	return bot
}

// Feature: 建議通知跟著類型
//
//	Scenario: 擁有者切換類型後，已送出的通知換成新類型的文字與按鈕；編輯失敗不影響切換
//	  Given 一則已送出的一般建議
//	  When 改成知會、再改成追蹤，之後在編輯會失敗時改回一般；另對沒有通知訊息的建議改寫通知
//	  Then 兩次編輯依序是知會、追蹤的標題與按鈕；最後類型仍改回一般；沒有通知訊息的不編輯
//
// spectra-scenario: inbox-proactive-advice / Owner changes the kind in the console
func Test_AdviceRunner_NoticeFollowsTheKindTheOwnerSets(t *testing.T) {
	fixture := newAdviceFixture(t)
	advice := fixture.delivered(t)

	fixture.ownerSetsKind(t, advice.ID, domain.KindFYI)
	fixture.ownerSetsKind(t, advice.ID, domain.KindTrack)

	edits := fixture.chat.edits
	if len(edits) != 2 || edits[0].id != *advice.SentMessageID || !strings.HasPrefix(edits[0].text, "<b>【知會】") || !strings.HasPrefix(edits[1].text, "<b>【追蹤】") {
		t.Fatalf("edits %+v", edits)
	}
	if got, want := keyboardData(edits[0].keyboard)[0], fmt.Sprintf("advice:add:%d", advice.ID); got != want {
		t.Fatalf("fyi keyboard %q, want %q", got, want)
	}
	if got, want := keyboardData(edits[1].keyboard)[0], fmt.Sprintf("track:nudge:%[1]d track:close:%[1]d", advice.ID); got != want {
		t.Fatalf("track keyboard %q, want %q", got, want)
	}

	fixture.chat.editFailure = context.DeadlineExceeded
	fixture.ownerSetsKind(t, advice.ID, domain.KindAction)
	if kind := domain.StoredKind(fixture.batch(t, advice.ID).ResultJSON); kind != domain.KindAction {
		t.Fatalf("kind %q", kind)
	}

	undelivered, shown := advice, len(fixture.chat.edits)
	undelivered.SentMessageID = nil
	fixture.runner.RewriteNotice(t.Context(), undelivered, domain.AdviceAnalysisResult{Kind: domain.KindFYI})
	if len(fixture.chat.edits) != shown {
		t.Fatalf("an undelivered advice was edited: %+v", fixture.chat.edits[shown:])
	}
}

// Feature: 建議通知跟著類型
//
//	Scenario: 重新評估把一般建議改成追蹤，編輯後的文字與按鈕同為追蹤
//	  Given 一則已送出的一般建議，之後擁有者反問對方設計圖哪天會好
//	  When 群組重新評估回 track
//	  Then 編輯後的通知標題有【追蹤】，按鈕是催、結案與不需要
//
// spectra-scenario: inbox-proactive-advice / Re-evaluation turns an action into tracking
func Test_AdviceRunner_ReevaluationToTrackingChangesTheButtons(t *testing.T) {
	fixture := newAdviceFixture(t)
	advice := fixture.delivered(t)
	fixture.now = fixture.now.Add(5 * time.Minute)
	fixture.capture(t, domain.Out, 620, 1, "圖哪天會好？")
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		return fmt.Sprintf(`{"assignments":[],"suggestions":[{"advice_id":%d,"decision":"track","summary":"等陳經理回設計圖完成日","facts":[],"questions":[],"next_step":"","reply_draft":null,`+
			`"tracking":{"waiting_on":"陳經理","waiting_for":"設計圖完成日","due_date":null}}]}`, advice.ID), nil
	}

	fixture.tick(t)

	edits := fixture.chat.edits
	want := []string{fmt.Sprintf("track:nudge:%[1]d track:close:%[1]d", advice.ID), fmt.Sprintf("advice:not_needed:%d", advice.ID)}
	if len(edits) != 1 || !strings.HasPrefix(edits[0].text, "<b>【追蹤】") || !slices.Equal(keyboardData(edits[0].keyboard), want) {
		t.Fatalf("edits %+v", edits)
	}
}

// Feature: 追蹤建議通知的按鈕
//
//	Scenario: 從通知按催會擬草稿並保留通知的按鈕，按結案以已處理略過並移除按鈕
//	  Given 一則已送出的追蹤建議
//	  When 擁有者在它的通知上按催，再按結案
//	  Then 主場多一則帶送出、取消的催促草稿，按催時通知的鍵盤不變；結案後建議被略過、鍵盤清空
//
// spectra-scenario: inbox-tracking / Close from the notification
func Test_Buttons_TrackingFromTheNotice(t *testing.T) {
	fixture := newAdviceFixture(t)
	advice := fixture.batch(t, fixture.tracked(t, 600, "", fixture.now.Add(-time.Hour), fixture.now.Add(47*time.Hour)))
	fixture.script.nudge = func(context.Context, string) (string, error) { return `{"nudge":"請問報價好了嗎？"}`, nil }
	buttons, _ := fixture.trackingButtons()
	bot := &botFake{}

	buttons.Handle(t.Context(), bot, ownerAndColleague, pressOn(advice, fmt.Sprintf("track:nudge:%d", advice.ID), 42))
	offered := fixture.chat.notices()
	if len(offered) != 1 || !strings.Contains(offered[0].text, "請問報價好了嗎？") || len(bot.keyboards) != 0 {
		t.Fatalf("offered %+v, keyboards %+v", offered, bot.keyboards)
	}

	buttons.Handle(t.Context(), bot, ownerAndColleague, pressOn(advice, fmt.Sprintf("track:close:%d", advice.ID), 42))
	if fixture.batch(t, advice.ID).DismissedAt == nil || len(bot.keyboards) != 1 || len(bot.keyboards[0].InlineKeyboard) != 0 {
		t.Fatalf("answers %v, keyboards %+v", bot.answers, bot.keyboards)
	}
}
