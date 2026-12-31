package inbox_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/application/userclient/unit_test/fake"
	"telebrain/database/repository"
	domain "telebrain/domain/inbox"
	"telebrain/domain/reminder"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/inbox"
	reminders "telebrain/services/reminder"
	"telebrain/services/telegram"
)

const (
	// counterpartID is the Telegram user a tracked advice waits on, who also has a whitelisted direct chat of that id.
	counterpartID = int64(5501)
	trackedResult = `{"decision":"suggest","kind":"action","title":"等王小明報價","summary":"王小明答應給報價","facts":[],"questions":["報價？"],"next_step":"等報價","reply_draft":null}`
	resolvedJSON  = `{"decision":"resolved","summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}`
	unchangedJSON = `{"decision":"unchanged","summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}`
)

// tracked stores a delivered advice of the whitelisted group that owns message and makes it tracked at startedAt,
// waiting on counterpartID for 報價單 with the due date, with its next reminder at remind.
func (fixture *adviceFixture) tracked(t *testing.T, message int64, due string, startedAt, remind time.Time) int64 {
	t.Helper()
	ctx := t.Context()
	id, created, err := fixture.repository.CreateBatch(ctx, domain.NewAdviceBatch{
		SourceChatID: adviceChatID, InputSnapshot: "snapshot", HomeChatID: homeChatID,
		Sources: []domain.SourceRef{{ChatID: adviceChatID, MessageID: message}}, SnapshotMaxMessageID: message,
	}, startedAt)
	if err != nil || !created {
		t.Fatalf("create %v %v", created, err)
	}
	for _, step := range []func() (bool, error){
		func() (bool, error) { return fixture.repository.ReserveAnalysis(ctx, id, startedAt, 3, 10*time.Minute) },
		func() (bool, error) { return fixture.repository.RecordSuccess(ctx, id, trackedResult, startedAt) },
		func() (bool, error) { return fixture.repository.ReserveDelivery(ctx, id, startedAt, 3, 10*time.Minute) },
		func() (bool, error) {
			return fixture.repository.RecordDeliverySuccess(ctx, id, 800+message, nil, startedAt)
		},
	} {
		if ok, err := step(); err != nil || !ok {
			t.Fatalf("prepare advice: %v %v", ok, err)
		}
	}
	tracking := domain.AdviceTracking{WaitingOn: "王小明", WaitingFor: "報價單", DueDate: due}.Started(startedAt, []int64{counterpartID})
	if err := fixture.repository.StartTracking(ctx, id, tracking, remind, startedAt); err != nil {
		t.Fatal(err)
	}
	return id
}

func (fixture *adviceFixture) batch(t *testing.T, id int64) domain.AdviceBatch {
	t.Helper()
	batch, err := fixture.repository.Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return batch
}

// remindAt is the next tracking reminder of the advice; the test fails without one.
func (fixture *adviceFixture) remindAt(t *testing.T, id int64) time.Time {
	t.Helper()
	remind := fixture.batch(t, id).TrackNextRemindAt
	if remind == nil {
		t.Fatalf("advice %d has no next reminder", id)
	}
	return *remind
}

// isTrackingKeyboard reports whether keyboard is the one row 催, 再等, 結案 of the advice.
func isTrackingKeyboard(keyboard telegram.InlineKeyboardMarkup, id int64) bool {
	rows := keyboard.InlineKeyboard
	return len(rows) == 1 && len(rows[0]) == 3 &&
		rows[0][0].Text == "催" && rows[0][0].CallbackData == fmt.Sprintf("track:nudge:%d", id) &&
		rows[0][1].Text == "再等" && rows[0][1].CallbackData == fmt.Sprintf("track:wait:%d", id) &&
		rows[0][2].Text == "結案" && rows[0][2].CallbackData == fmt.Sprintf("track:close:%d", id)
}

// Feature: 追蹤提醒
//
//	Scenario: 每個 tick 最多送 3 則到期的追蹤提醒，送出後下次提醒是送出時間加 48 小時；剩下的下一個 tick 再送
//	  Given 四則提醒已到期的追蹤建議（提醒時間由早到晚）
//	  When tick，再 tick 一次
//	  Then 第一次送出最早的三則，每則帶「⏰ 追蹤提醒 A-<id>」、等誰與等什麼和催／再等／結案按鈕，送到主場；它們的下次提醒是現在加 48 小時；第二次只送第四則
//
// spectra-scenario: inbox-tracking / Reminder every two days without a deadline
func Test_AdviceRunner_RemindsAtMostThreeTrackedAdvicePerTick(t *testing.T) {
	fixture := newAdviceFixture(t)
	var ids []int64
	for index := range 4 {
		ids = append(ids, fixture.tracked(t, int64(600+index), "", fixture.now.Add(-72*time.Hour), fixture.now.Add(time.Duration(index-4)*time.Hour)))
	}

	fixture.tick(t)
	first := fixture.chat.notices()
	fixture.tick(t)
	second := fixture.chat.notices()[len(first):]

	if len(first) != 3 || len(second) != 1 {
		t.Fatalf("first tick %d notices, second %d", len(first), len(second))
	}
	for index, notice := range append(first, second...) {
		id := ids[index]
		if notice.chatID != homeChatID || !strings.HasPrefix(notice.text, fmt.Sprintf("⏰ 追蹤提醒 A-%d 等王小明報價\n你在等 王小明：報價單\n已等 3 天", id)) ||
			!isTrackingKeyboard(notice.keyboard, id) {
			t.Fatalf("notice %d = %+v", index, notice)
		}
		if remind := fixture.remindAt(t, id); !remind.Equal(fixture.now.Add(48 * time.Hour)) {
			t.Fatalf("advice %d remind %s", id, remind)
		}
	}
}

// Feature: 追蹤提醒
//
//	Scenario: 沒有期限時開始後 48 小時提醒，之後每次送出後再隔 48 小時；提醒時間沒到不送
//	  Given 12/14 10:00 開始追蹤、沒有期限的建議 320（提醒 12/16 10:00）
//	  When 12/16 09:00 tick，再於 12/16 10:05 tick
//	  Then 09:00 不送；10:05 送出含「已等 2 天」的提醒，下次提醒是 12/18 10:05
//
// spectra-scenario: inbox-tracking / Reminder every two days without a deadline
func Test_AdviceRunner_TrackingReminderWithoutADeadline(t *testing.T) {
	fixture := newAdviceFixture(t)
	started := at("2026-12-14 10:00:00")
	tracking := domain.AdviceTracking{WaitingOn: "王小明", WaitingFor: "報價單"}
	id := fixture.tracked(t, 600, "", started, tracking.FirstRemind(started))

	fixture.now = at("2026-12-16 09:00:00")
	fixture.tick(t)
	early := len(fixture.chat.notices())
	fixture.now = at("2026-12-16 10:05:00")
	fixture.tick(t)

	notices := fixture.chat.notices()
	if early != 0 || len(notices) != 1 || !strings.HasSuffix(notices[0].text, "\n已等 2 天") || !fixture.remindAt(t, id).Equal(at("2026-12-18 10:05:00")) {
		t.Fatalf("early %d, notices %+v, remind %s", early, notices, fixture.remindAt(t, id))
	}
}

// Feature: 追蹤提醒
//
//	Scenario: 期限過後的提醒說期限已過，之後每 48 小時再提醒
//	  Given 期限 2026-12-19 的追蹤建議（提醒 12/20 09:00）
//	  When 12/20 09:00 tick
//	  Then 送出含「期限 12/19 已過」的提醒；下次提醒是 12/22 09:00
//
// spectra-scenario: inbox-tracking / Deadline reminder repeats
func Test_AdviceRunner_TrackingReminderAfterTheDeadline(t *testing.T) {
	fixture := newAdviceFixture(t)
	started := at("2026-12-15 10:00:00")
	tracking := domain.AdviceTracking{WaitingOn: "王小明", WaitingFor: "報價單", DueDate: "2026-12-19"}
	id := fixture.tracked(t, 600, "2026-12-19", started, tracking.FirstRemind(started))

	fixture.now = at("2026-12-20 09:00:00")
	fixture.tick(t)

	notices := fixture.chat.notices()
	if len(notices) != 1 || !strings.HasSuffix(notices[0].text, "\n期限 12/19 已過") || !fixture.remindAt(t, id).Equal(at("2026-12-22 09:00:00")) {
		t.Fatalf("notices %+v, remind %s", notices, fixture.remindAt(t, id))
	}
}

// Feature: 追蹤提醒
//
//	Scenario: 提醒時段外不送，時段開始後送出並記下 advice 對象
//	  Given 提醒時段 08:00–21:00，追蹤提醒在 23:00 到期
//	  When 23:30 tick，隔天 08:00 tick
//	  Then 23:30 沒送、提醒時間不變；08:00 送出一則，下次提醒是 08:00 加 48 小時，並記下 advice:<id>
//
// spectra-scenario: inbox-tracking / Reminder waits for the active hours
func Test_AdviceRunner_TrackingReminderWaitsForTheReminderHours(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.runner.Reminders = reminders.NewDelivery(repository.NewReminderNoticeRepository(fixture.db))
	due := at("2026-11-22 23:00:00")
	id := fixture.tracked(t, 600, "", at("2026-11-20 23:00:00"), due)

	fixture.now = at("2026-11-22 23:30:00")
	fixture.tick(t)
	night, nightRemind := len(fixture.chat.notices()), fixture.remindAt(t, id)
	fixture.now = at("2026-11-23 08:00:00")
	fixture.tick(t)

	if night != 0 || !nightRemind.Equal(due) || len(fixture.chat.notices()) != 1 || !fixture.remindAt(t, id).Equal(at("2026-11-25 08:00:00")) {
		t.Fatalf("night %d (%s), notices %d, remind %s", night, nightRemind, len(fixture.chat.notices()), fixture.remindAt(t, id))
	}
	if records := reminderRecords(t, fixture.db); !slices.Contains(records, "advice "+reminder.AdviceSubject(id)) {
		t.Fatalf("records %v", records)
	}
}

// Feature: 追蹤提醒
//
//	Scenario: 送出失敗時下次提醒延 1 小時，到時再送
//	  Given 到期的追蹤建議，主場送訊息失敗
//	  When tick，恢復後立刻 tick，1 小時後再 tick
//	  Then 失敗後提醒在 1 小時後；立刻的 tick 不送；1 小時後送出一則
func Test_AdviceRunner_FailedTrackingReminderIsTriedAnHourLater(t *testing.T) {
	fixture := newAdviceFixture(t)
	due := fixture.now.Add(-time.Minute)
	id := fixture.tracked(t, 600, "", fixture.now.Add(-48*time.Hour), due)
	fixture.chat.failure = fmt.Errorf("telegram unavailable")

	fixture.tick(t)
	failedRemind := fixture.remindAt(t, id)
	failedAt := fixture.now
	fixture.chat.failure = nil
	fixture.tick(t)
	early := len(fixture.chat.notices())
	fixture.now = fixture.now.Add(time.Hour)
	fixture.tick(t)

	if !failedRemind.Equal(failedAt.Add(time.Hour)) || early != 0 || len(fixture.chat.notices()) != 1 || !fixture.remindAt(t, id).Equal(fixture.now.Add(48*time.Hour)) {
		t.Fatalf("failed remind %s, early %d, notices %d, remind %s", failedRemind, early, len(fixture.chat.notices()), fixture.remindAt(t, id))
	}
}

// directChat whitelists the direct chat of counterpartID and makes every analysis a skip.
func (fixture *adviceFixture) directChat() {
	fixture.config.Inbox.DMWhitelist = []settingsdomain.InboxWhitelistEntry{{ChatID: counterpartID}, {ChatID: 6601}}
	fixture.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) { return skipJSON, nil }
}

// directMessage stores an inbound message of a direct chat dated minutesAgo before the fixture clock.
func (fixture *adviceFixture) directMessage(t *testing.T, chatID, fromID, id int64, minutesAgo int, text string) {
	t.Helper()
	date := fixture.now.Add(-time.Duration(minutesAgo) * time.Minute).Format(time.RFC3339)
	record := domain.Record{MessageID: id, ChatID: chatID, Direction: domain.In, From: str("王小明"), FromID: fromID, Date: date, Text: str(text)}
	if _, err := fixture.store.Append(record); err != nil {
		t.Fatal(err)
	}
}

// Feature: 對方在別的聊天回覆
//
//	Scenario: 等待的對方在私訊回覆、重新評估回 resolved 時追蹤結案，私訊訊息不成為建議的來源
//	  Given 群組來的追蹤建議，等使用者 5501；5501 在白名單私訊送來報價單
//	  When tick，重新評估回 resolved
//	  Then 重新評估跑一次、等級是追蹤、輸入帶「別處訊息」標題與那則私訊；建議已結案且主場通知改成已結束；建議只持有原本的群組訊息；私訊訊息記為已檢查
//
// spectra-scenario: inbox-tracking / Reply in a direct chat closes tracking from a group
// spectra-scenario: inbox-tracking / The awaited answer arrives
func Test_AdviceRunner_CounterpartReplyElsewhereResolvesTracking(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.directChat()
	id := fixture.tracked(t, 600, "", fixture.now.Add(-2*time.Hour), fixture.now.Add(48*time.Hour))
	fixture.directMessage(t, counterpartID, counterpartID, 71, 1, "報價單如附件，請參考")
	var inputs []string
	fixture.script.reevaluat = func(_ context.Context, input string, _ bool) (string, error) {
		inputs = append(inputs, input)
		return resolvedJSON, nil
	}

	fixture.tick(t)

	_, _, singled := fixture.script.counts()
	if singled != 1 || fixture.script.level != domain.ReevalTracked || len(inputs) != 1 ||
		!strings.Contains(inputs[0], domain.CounterpartMessagesHeading+"\n") || !strings.Contains(inputs[0], "(ID: 71, inbound): 報價單如附件，請參考") {
		t.Fatalf("singled %d, level %v, inputs %q", singled, fixture.script.level, inputs)
	}
	batch := fixture.batch(t, id)
	owned, err := fixture.repository.OwnedInbound(t.Context(), id)
	if batch.ResolvedAt == nil || err != nil || len(owned) != 1 || owned[0].MessageID != 600 {
		t.Fatalf("batch %+v, owned %+v %v", batch, owned, err)
	}
	if len(fixture.chat.edits) != 1 || !strings.Contains(fixture.chat.edits[0].text, "已結束") || fixture.chat.edits[0].id != 1400 {
		t.Fatalf("edits %+v", fixture.chat.edits)
	}
	if tracking := domain.StoredTracking(batch.ResultJSON); tracking == nil || !slices.Equal(tracking.Seen, []string{domain.SeenKey(counterpartID, 71)}) {
		t.Fatalf("tracking %+v", tracking)
	}
}

// Feature: 對方在別的聊天回覆
//
//	Scenario: 檢查過的訊息不再重新評估；別人、追蹤開始前的訊息不算
//	  Given 追蹤建議等 5501；5501 在追蹤開始後與開始前各一則私訊，6601 在另一個私訊一則
//	  When tick（重新評估回 unchanged），再 tick 兩次
//	  Then 只重新評估一次，輸入只帶追蹤開始後那則；那則記為已檢查；建議仍開啟
//
// spectra-scenario: inbox-tracking / Records seen once are not checked again
func Test_AdviceRunner_CounterpartRecordsAreCheckedOnce(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.directChat()
	id := fixture.tracked(t, 600, "", fixture.now.Add(-2*time.Hour), fixture.now.Add(48*time.Hour))
	fixture.directMessage(t, counterpartID, counterpartID, 70, 180, "追蹤開始前的話")
	fixture.directMessage(t, counterpartID, counterpartID, 71, 5, "我週五前給你")
	fixture.directMessage(t, 6601, 6601, 90, 4, "別人的訊息")
	var inputs []string
	fixture.script.reevaluat = func(_ context.Context, input string, _ bool) (string, error) {
		inputs = append(inputs, input)
		return unchangedJSON, nil
	}

	fixture.tick(t)
	fixture.now = fixture.now.Add(10 * time.Minute)
	fixture.tick(t)
	fixture.now = fixture.now.Add(10 * time.Minute)
	fixture.tick(t)

	_, _, singled := fixture.script.counts()
	if singled != 1 || len(inputs) != 1 || !strings.Contains(inputs[0], "我週五前給你") || strings.Contains(inputs[0], "追蹤開始前的話") || strings.Contains(inputs[0], "別人的訊息") {
		t.Fatalf("singled %d, inputs %q", singled, inputs)
	}
	batch := fixture.batch(t, id)
	if tracking := domain.StoredTracking(batch.ResultJSON); !batch.Open() || tracking == nil || !slices.Equal(tracking.Seen, []string{domain.SeenKey(counterpartID, 71)}) {
		t.Fatalf("batch %+v", batch)
	}
}

// Feature: 追蹤中的建議重新評估
//
//	Scenario: 追蹤建議所在話題有對方新訊息時以追蹤等級重新評估，對方回覆就能結案
//	  Given 群組來的追蹤建議，之後對方在同一話題送來報價單
//	  When tick，群組重新評估回 resolved
//	  Then 該建議的等級是追蹤；建議已結案
//
// spectra-scenario: inbox-tracking / The awaited answer arrives
func Test_AdviceRunner_TrackedAdviceIsReevaluatedAtTheTrackedLevel(t *testing.T) {
	fixture := newAdviceFixture(t)
	id := fixture.tracked(t, 600, "", fixture.now.Add(-2*time.Hour), fixture.now.Add(48*time.Hour))
	fixture.capture(t, domain.In, 610, 1, "報價單如附件")
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		return fmt.Sprintf(`{"assignments":[{"message_id":610,"advice_id":%d}],"suggestions":[{"advice_id":%d,"decision":"resolved","summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}]}`, id, id), nil
	}

	fixture.tick(t)

	_, grouped, _ := fixture.script.counts()
	if grouped != 1 || fixture.script.levels[0][id] != domain.ReevalTracked || fixture.batch(t, id).ResolvedAt == nil {
		t.Fatalf("grouped %d, levels %v, batch %+v", grouped, fixture.script.levels, fixture.batch(t, id))
	}
}

// trackingButtons are the buttons of the fixture over its runner and repositories, with a send command whose user client
// records what it sends.
func (fixture *adviceFixture) trackingButtons() (*inbox.Buttons, *autoSender) {
	sender := &autoSender{}
	clock := func() time.Time { return fixture.now }
	config := settingsdomain.NewFirstRunConfig()
	config.Chat.AdminID = 42
	return &inbox.Buttons{
		AdviceMemo: command.NewSaveAdviceMemo(fixture.repository, &todofake.Publisher{}, silentMemoryNotice{}, clock),
		Settings:   &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}},
		Advice:     fixture.repository, AdviceDismiss: command.NewDismissAdvice(fixture.repository, repository.NewInboxCandidateRepository(fixture.db), clock),
		AdviceAccept: &adviceAcceptFake{},
		Tracking:     fixture.runner, TrackingSend: command.NewSendAdviceOutbound(fixture.repository, fixture.outbound, sender, clock),
	}, sender
}

// Feature: 追蹤提醒的按鈕
//
//	Scenario: 再等把下次提醒設為按下時間加 48 小時並清掉按鈕；結案以「已處理」略過並不再提醒
//	  Given 兩則追蹤建議
//	  When 11/22 14:00 對第一則按再等、對第二則按結案
//	  Then 再等回「好，11/24 再提醒你」、提醒為 11/24 14:00；結案回「已結案」、建議被略過且原因是 handled；兩次都清掉按鈕
//
// spectra-scenario: inbox-tracking / Wait two more days
// spectra-scenario: inbox-tracking / Close from the reminder
func Test_Buttons_TrackingWaitAndClose(t *testing.T) {
	fixture := newAdviceFixture(t)
	waiting := fixture.tracked(t, 600, "", fixture.now.Add(-48*time.Hour), fixture.now)
	closing := fixture.tracked(t, 601, "", fixture.now.Add(-48*time.Hour), fixture.now)
	buttons, _ := fixture.trackingButtons()
	bot := &botFake{}

	buttons.Handle(t.Context(), bot, buttonAllowlist, pressQuery(fmt.Sprintf("track:wait:%d", waiting), 42))
	buttons.Handle(t.Context(), bot, buttonAllowlist, pressQuery(fmt.Sprintf("track:close:%d", closing), 42))

	if !slices.Equal(bot.answers, []string{"好，11/24 再提醒你", "已結案"}) || len(bot.keyboards) != 2 || len(bot.keyboards[0].InlineKeyboard) != 0 || len(bot.keyboards[1].InlineKeyboard) != 0 {
		t.Fatalf("answers %v, keyboards %+v", bot.answers, bot.keyboards)
	}
	if !fixture.remindAt(t, waiting).Equal(at("2026-11-24 14:00:00")) || fixture.batch(t, closing).DismissedAt == nil {
		t.Fatalf("remind %s, closed %+v", fixture.remindAt(t, waiting), fixture.batch(t, closing))
	}
	var detail string
	if err := fixture.db.Raw(`SELECT detail FROM inbox_owner_decisions WHERE advice_id = ? AND action = 'dismiss'`, closing).Scan(&detail).Error; err != nil || detail != `{"reason":"handled"}` {
		t.Fatalf("dismiss detail %q %v", detail, err)
	}
	due, err := fixture.repository.DueTrackReminders(t.Context(), fixture.now.AddDate(0, 0, 30), 10)
	if err != nil || len(due) != 1 || due[0].ID != waiting {
		t.Fatalf("due %+v %v", due, err)
	}
}

// Feature: 追蹤提醒的按鈕
//
//	Scenario: 不再是開啟追蹤的建議，按催、再等、結案都回「這則追蹤已結束」且不改任何東西；不存在的建議也一樣
//	  Given 一則待辦建議與一則已結案的追蹤建議
//	  When 對它們按再等、結案、催，對不存在的建議按催
//	  Then 每次都回「這則追蹤已結束」；建議沒有被略過、沒有提醒、沒有擬草稿
//
// spectra-scenario: inbox-tracking / Close from the reminder
func Test_Buttons_TrackingPressOnAnEndedTracking(t *testing.T) {
	fixture := newAdviceFixture(t)
	action := fixture.delivered(t)
	ended := fixture.tracked(t, 600, "", fixture.now.Add(-48*time.Hour), fixture.now)
	if ok, err := fixture.repository.CommitReevalResolved(t.Context(), ended, domain.StateOf(fixture.batch(t, ended).ResultJSON), fixture.now, 0, nil); err != nil || !ok {
		t.Fatalf("resolve %v %v", ok, err)
	}
	fixture.script.nudge = func(context.Context, string) (string, error) {
		t.Error("a nudge was drafted")
		return `{"nudge":"請問？"}`, nil
	}
	buttons, _ := fixture.trackingButtons()
	bot := &botFake{}
	notices := len(fixture.chat.notices())

	for _, data := range []string{
		fmt.Sprintf("track:wait:%d", action.ID), fmt.Sprintf("track:close:%d", action.ID), fmt.Sprintf("track:nudge:%d", action.ID),
		fmt.Sprintf("track:wait:%d", ended), fmt.Sprintf("track:close:%d", ended), "track:nudge:999",
	} {
		buttons.Handle(t.Context(), bot, buttonAllowlist, pressQuery(data, 42))
	}

	for _, answer := range bot.answers {
		if answer != "這則追蹤已結束" {
			t.Fatalf("answers %v", bot.answers)
		}
	}
	after := fixture.batch(t, action.ID)
	if len(bot.answers) != 6 || after.DismissedAt != nil || after.TrackNextRemindAt != nil || fixture.batch(t, ended).DismissedAt != nil || len(fixture.chat.notices()) != notices {
		t.Fatalf("answers %v, action %+v, notices %d", bot.answers, after, len(fixture.chat.notices()))
	}
}

// draftIDOf is the draft id of the 送出 button of a nudge draft notice; empty without one.
func draftIDOf(notice sentNotice, id int64) string {
	rows := notice.keyboard.InlineKeyboard
	if len(rows) != 1 || len(rows[0]) != 2 || rows[0][0].Text != "送出" || rows[0][1].Text != "取消" {
		return ""
	}
	draft, found := strings.CutPrefix(rows[0][0].CallbackData, fmt.Sprintf("track:send:%d:", id))
	if !found || rows[0][1].CallbackData != fmt.Sprintf("track:cancel:%d:%s", id, draft) {
		return ""
	}
	return draft
}

// Feature: 催促草稿
//
//	Scenario: 按催後擁有者按送出，草稿以手動送出回覆最新的對方訊息，下次提醒是送出時間加 48 小時；過期或不認得的草稿不送
//	  Given 一則追蹤建議（持有訊息 600），擬稿回「請問報價單進度如何？」
//	  When 按催；31 分鐘後按送出；再按催，10 分鐘後按送出；再按一次同一個送出；按一個不認得的草稿
//	  Then 草稿訊息帶「（助理代問）請問報價單進度如何？」與送出／取消；過期的回「草稿已過期，請再按一次「催」」且沒送；第二次送出一則「（助理代問）…」回覆 600、回「已送出」、提醒為送出時間加 48 小時；同一草稿與不認得的都回過期且沒再送
//
// spectra-scenario: inbox-tracking / Nudge from Telegram
// spectra-scenario: inbox-tracking / Expired held draft
func Test_Buttons_TrackingNudgeIsSentOnlyFromAHeldDraft(t *testing.T) {
	fixture := newAdviceFixture(t)
	id := fixture.tracked(t, 600, "", fixture.now.Add(-48*time.Hour), fixture.now)
	fixture.script.nudge = func(context.Context, string) (string, error) {
		return `{"nudge":"請問報價單進度如何？"}`, nil
	}
	buttons, sender := fixture.trackingButtons()
	bot := &botFake{}
	press := func(data string) { buttons.Handle(t.Context(), bot, buttonAllowlist, pressQuery(data, 42)) }

	press(fmt.Sprintf("track:nudge:%d", id))
	expired := fixture.chat.notices()[0]
	fixture.now = fixture.now.Add(31 * time.Minute)
	press(fmt.Sprintf("track:send:%d:%s", id, draftIDOf(expired, id)))
	afterExpired := len(sender.sent())
	press(fmt.Sprintf("track:nudge:%d", id))
	held := fixture.chat.notices()[1]
	fixture.now = fixture.now.Add(10 * time.Minute)
	press(fmt.Sprintf("track:send:%d:%s", id, draftIDOf(held, id)))
	sentAt := fixture.now
	fixture.now = fixture.now.Add(time.Minute)
	press(fmt.Sprintf("track:send:%d:%s", id, draftIDOf(held, id)))
	press(fmt.Sprintf("track:send:%d:unknown", id))

	if !strings.Contains(expired.text, "（助理代問）請問報價單進度如何？") || draftIDOf(expired, id) == "" || draftIDOf(held, id) == "" || expired.chatID != homeChatID {
		t.Fatalf("offered %+v / %+v", expired, held)
	}
	sent := sender.sent()
	if afterExpired != 0 || len(sent) != 1 || sent[0].text != "（助理代問）請問報價單進度如何？" || sent[0].replyTo != 600 || sent[0].chatID != adviceChatID {
		t.Fatalf("sent after expiry %d, sent %+v", afterExpired, sent)
	}
	want := []string{"正在擬催促訊息", "草稿已過期，請再按一次「催」", "正在擬催促訊息", "已送出", "草稿已過期，請再按一次「催」", "草稿已過期，請再按一次「催」"}
	if !slices.Equal(bot.answers, want) {
		t.Fatalf("answers %v", bot.answers)
	}
	if remind := fixture.remindAt(t, id); !remind.Equal(sentAt.Add(48 * time.Hour)) {
		t.Fatalf("remind %s, want %s", remind, sentAt.Add(48*time.Hour))
	}
}

// Feature: 催促草稿
//
//	Scenario: 沒通過自動草稿檢查的草稿不給送出按鈕，說要到主控台修改；取消丟掉草稿
//	  Given 一則追蹤建議，擬稿先回含網址的草稿，再回正常草稿
//	  When 按催；再按催後按取消，再按那個草稿的送出
//	  Then 第一則草稿訊息沒有按鈕、帶草稿與「請到主控台修改後再送出」；取消回「已取消」；之後的送出回過期且沒有送
//
// spectra-scenario: inbox-tracking / Draft with a link is not offered
func Test_Buttons_TrackingNudgeRefusedOrCanceled(t *testing.T) {
	fixture := newAdviceFixture(t)
	id := fixture.tracked(t, 600, "", fixture.now.Add(-48*time.Hour), fixture.now)
	drafts := []string{`{"nudge":"報價單放在 https://files.example.com 了嗎？"}`, `{"nudge":"請問報價單進度如何？"}`}
	fixture.script.nudge = func(context.Context, string) (string, error) {
		draft := drafts[0]
		drafts = drafts[1:]
		return draft, nil
	}
	buttons, sender := fixture.trackingButtons()
	bot := &botFake{}
	press := func(data string) { buttons.Handle(t.Context(), bot, buttonAllowlist, pressQuery(data, 42)) }

	press(fmt.Sprintf("track:nudge:%d", id))
	press(fmt.Sprintf("track:nudge:%d", id))
	offered := fixture.chat.notices()
	draft := draftIDOf(offered[1], id)
	press(fmt.Sprintf("track:cancel:%d:%s", id, draft))
	press(fmt.Sprintf("track:send:%d:%s", id, draft))

	refused := offered[0]
	if len(refused.keyboard.InlineKeyboard) != 0 || !strings.Contains(refused.text, "（助理代問）報價單放在 https://files.example.com 了嗎？") ||
		!strings.Contains(refused.text, "請到主控台修改後再送出") || draft == "" {
		t.Fatalf("offered %+v", offered)
	}
	if len(sender.sent()) != 0 || bot.answers[2] != "已取消" || bot.answers[3] != "草稿已過期，請再按一次「催」" {
		t.Fatalf("sent %+v, answers %v", sender.sent(), bot.answers)
	}
}

// Feature: 追蹤提醒的按鈕
//
//	Scenario: callback_data 的格式：track:nudge|wait|close:<id> 與 track:send|cancel:<id>:<草稿>
//	  Given 各種 callback_data
//	  When 解析
//	  Then 合法的解出動作、建議與草稿；其餘回 false
func Test_ParseTrackingData_Table(t *testing.T) {
	tests := []struct {
		data string
		want inbox.TrackingPress
		ok   bool
	}{
		{data: "track:nudge:320", want: inbox.TrackingPress{Action: "nudge", AdviceID: 320}, ok: true},
		{data: "track:wait:320", want: inbox.TrackingPress{Action: "wait", AdviceID: 320}, ok: true},
		{data: "track:close:320", want: inbox.TrackingPress{Action: "close", AdviceID: 320}, ok: true},
		{data: "track:send:320:a1b2c3", want: inbox.TrackingPress{Action: "send", AdviceID: 320, DraftID: "a1b2c3"}, ok: true},
		{data: "track:cancel:320:a1b2c3", want: inbox.TrackingPress{Action: "cancel", AdviceID: 320, DraftID: "a1b2c3"}, ok: true},
		{data: "track:wait:320:extra"},
		{data: "track:send:320"},
		{data: "track:send:320:"},
		{data: "track:wait:0"},
		{data: "track:wait:-3"},
		{data: "track:wait:x"},
		{data: "track:snooze:320"},
		{data: "track:"},
		{data: "advice:add:320"},
	}
	for _, testCase := range tests {
		got, ok := inbox.ParseTrackingData(testCase.data)
		if ok != testCase.ok || (ok && got != testCase.want) {
			t.Errorf("%q: got %+v %v", testCase.data, got, ok)
		}
	}
}

// captureFrom stores an inbound message of the whitelisted chat from the Telegram user fromID, dated minutesAgo before the
// fixture clock.
func (fixture *adviceFixture) captureFrom(t *testing.T, fromID, id int64, minutesAgo int, text string) {
	t.Helper()
	date := fixture.now.Add(-time.Duration(minutesAgo) * time.Minute).Format(time.RFC3339)
	record := domain.Record{MessageID: id, ChatID: adviceChatID, Direction: domain.In, From: str("王小明"), FromID: fromID, Date: date, ChatTitle: str("工作群"), Text: str(text)}
	if _, err := fixture.store.Append(record); err != nil {
		t.Fatal(err)
	}
}

// Feature: 追蹤建議的通知
//
//	Scenario: 分析回追蹤時存成追蹤，since 是送出時間、對方 id 取自持有的對方訊息；通知以【追蹤】開頭並列等誰、等什麼與期限；提醒在期限隔天 09:00
//	  Given 使用者 5501 在白名單群組答應 12/19 前給報價，分析回 kind track、等王小明、報價單、期限 2026-12-19
//	  When tick
//	  Then 主場通知以「【追蹤】」開頭並含「等誰：王小明」「等什麼：報價單」「期限：12/19（六）」；建議為 track，since 為現在、對方 id 為 [5501]；下次提醒是 12/20 09:00
//
// spectra-scenario: inbox-tracking / Promise with a deadline becomes tracking
// spectra-scenario: inbox-proactive-advice / Tracking Advice is labelled in Telegram
func Test_AdviceRunner_AnalysisStartsTracking(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.now = at("2026-12-16 10:00:00")
	fixture.captureFrom(t, counterpartID, 500, 5, "@alice 我確認一下，19 號前給你報價")
	fixture.script.analyze = func(context.Context, string, []domain.OpenSuggestion) (string, error) {
		return `{"decision":"suggest","kind":"track","memo":null,"tracking":{"waiting_on":"王小明","waiting_for":"報價單","due_date":"2026-12-19"},"duplicate_of":null,` +
			`"title":"等王小明報價","summary":"王小明答應 12/19 前提供報價。","facts":[],"questions":[],"next_step":"","reply_draft":null}`, nil
	}

	fixture.tick(t)

	notices := fixture.chat.notices()
	if len(notices) != 1 || !strings.HasPrefix(notices[0].text, "<b>【追蹤】") || !strings.Contains(notices[0].text, "等誰：王小明\n等什麼：報價單\n期限：12/19（六）") {
		t.Fatalf("notices %+v", notices)
	}
	batch := fixture.active(t)[0]
	tracking := domain.StoredTracking(batch.ResultJSON)
	if domain.StoredKind(batch.ResultJSON) != domain.KindTrack || tracking == nil || tracking.Since != "2026-12-16T10:00:00+08:00" || !slices.Equal(tracking.CounterpartIDs, []int64{counterpartID}) {
		t.Fatalf("result %s", *batch.ResultJSON)
	}
	if batch.TrackNextRemindAt == nil || !batch.TrackNextRemindAt.Equal(at("2026-12-20 09:00:00")) {
		t.Fatalf("remind %v", batch.TrackNextRemindAt)
	}
}

// Feature: 追蹤中的建議重新評估
//
//	Scenario: 擁有者回覆後事情改等對方時，重新評估回 track 讓建議成為追蹤，since 是決定的時間，提醒在 48 小時後
//	  Given 使用者 5501 請擁有者確認交期的待辦建議，之後擁有者反問設計圖哪天會好
//	  When tick，群組重新評估回 track、等陳經理的設計圖完成日
//	  Then 建議為 track 且仍開啟，等陳經理、設計圖完成日、沒有期限，since 是現在、對方 id 為 [5501]；下次提醒是現在加 48 小時
//
// spectra-scenario: inbox-tracking / Owner asks back and waits
func Test_AdviceRunner_OwnerReplyTurnsAdviceIntoTracking(t *testing.T) {
	fixture := newAdviceFixture(t)
	fixture.captureFrom(t, counterpartID, 500, 30, "@alice 交期可以確認嗎？")
	fixture.tick(t)
	advice := fixture.active(t)[0]
	fixture.now = fixture.now.Add(5 * time.Minute)
	fixture.capture(t, domain.Out, 520, 1, "交期要看你們什麼時候給圖，圖哪天會好？")
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		return fmt.Sprintf(`{"assignments":[],"suggestions":[{"advice_id":%d,"decision":"track","summary":"等陳經理回設計圖完成日","facts":[],"questions":[],"next_step":"","reply_draft":null,`+
			`"tracking":{"waiting_on":"陳經理","waiting_for":"設計圖完成日","due_date":null}}]}`, advice.ID), nil
	}

	fixture.tick(t)

	batch := fixture.batch(t, advice.ID)
	tracking := domain.StoredTracking(batch.ResultJSON)
	if !batch.Open() || domain.StoredKind(batch.ResultJSON) != domain.KindTrack || tracking == nil || tracking.WaitingOn != "陳經理" || tracking.WaitingFor != "設計圖完成日" ||
		tracking.DueDate != "" || tracking.Since != "2026-11-22T14:05:00+08:00" || !slices.Equal(tracking.CounterpartIDs, []int64{counterpartID}) {
		t.Fatalf("result %s", *batch.ResultJSON)
	}
	if batch.TrackNextRemindAt == nil || !batch.TrackNextRemindAt.Equal(fixture.now.Add(48*time.Hour)) {
		t.Fatalf("remind %v", batch.TrackNextRemindAt)
	}
}

// Feature: 追蹤中的建議重新評估
//
//	Scenario: 對方的回覆需要擁有者處理時，重新評估回 update 帶 kind action，建議成為待辦、沒有下次提醒
//	  Given 追蹤中的建議，對方在同一話題反問擁有者
//	  When tick，群組重新評估回 update、kind action
//	  Then 建議為 action 且仍開啟、摘要更新、保留原本的追蹤內容、沒有下次提醒，也不在到期提醒裡
//
// spectra-scenario: inbox-tracking / Reply needs the owner
func Test_AdviceRunner_TrackedAdviceBecomesAnActionAgain(t *testing.T) {
	fixture := newAdviceFixture(t)
	id := fixture.tracked(t, 600, "", fixture.now.Add(-48*time.Hour), fixture.now.Add(-time.Minute))
	fixture.capture(t, domain.In, 610, 1, "報價前想先確認數量，你們要幾台？")
	fixture.script.group = func(context.Context, string, bool) (string, error) {
		return fmt.Sprintf(`{"assignments":[{"message_id":610,"advice_id":%d}],"suggestions":[{"advice_id":%d,"decision":"update","kind":"action","summary":"王小明問要幾台",`+
			`"facts":[],"questions":["要幾台？"],"next_step":"回覆數量","reply_draft":null}]}`, id, id), nil
	}

	fixture.tick(t)

	batch := fixture.batch(t, id)
	due, err := fixture.repository.DueTrackReminders(t.Context(), fixture.now.AddDate(0, 0, 30), 10)
	if !batch.Open() || domain.StoredKind(batch.ResultJSON) != domain.KindAction || domain.StoredTracking(batch.ResultJSON) == nil || batch.TrackNextRemindAt != nil || !strings.Contains(*batch.ResultJSON, "王小明問要幾台") ||
		err != nil || len(due) != 0 {
		t.Fatalf("batch %+v, result %s, due %+v %v", batch, *batch.ResultJSON, due, err)
	}
	for _, notice := range fixture.chat.notices() {
		if strings.HasPrefix(notice.text, "⏰ 追蹤提醒") {
			t.Fatalf("a tracking reminder was sent: %q", notice.text)
		}
	}
}
