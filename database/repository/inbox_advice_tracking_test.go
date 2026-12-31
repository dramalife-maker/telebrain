package repository

import (
	"errors"
	"slices"
	"testing"
	"time"

	"telebrain/application/inbox/command"
	"telebrain/domain/inbox"
)

// track makes the advice tracked through StartTracking with the remind time; it fails the test on an error.
func (fixture decisionFixture) track(t *testing.T, id int64, remindAt time.Time) {
	t.Helper()
	tracking := inbox.AdviceTracking{WaitingOn: "王小明", WaitingFor: "報價單"}.Started(adviceNow, []int64{5501})
	if err := fixture.advice.StartTracking(fixture.ctx, id, tracking, remindAt, adviceNow); err != nil {
		t.Fatalf("start tracking %d: %v", id, err)
	}
}

// remindOf is the next tracking reminder of the advice, nil without one.
func (fixture decisionFixture) remindOf(t *testing.T, id int64) *time.Time {
	t.Helper()
	return statusOf(fixture.ctx, t, fixture.advice, id).TrackNextRemindAt
}

func idsOf(batches []inbox.AdviceBatch) []int64 {
	ids := make([]int64, 0, len(batches))
	for _, batch := range batches {
		ids = append(ids, batch.ID)
	}
	return ids
}

// Feature: 追蹤中的建議
//
//	Scenario: 開始追蹤寫入 kind、tracking 與下次提醒，記一筆改分類；已追蹤、已略過、不存在的被拒
//	  Given 一張待辦分類的已送出建議、一張已略過的建議
//	  When 開始追蹤兩次，再對已略過的與不存在的開始追蹤
//	  Then 第一次成功：kind 為 track、tracking 與提醒照寫、owner_acted_at 為現在，只有一筆 {"from":"action","to":"track"}；其餘依序 ErrAdviceInvalidState、ErrAdviceInvalidState、ErrAdviceNotFound
//
// spectra-scenario: inbox-tracking / Tracking Advice kind
func Test_InboxAdviceRepository_StartTracking(t *testing.T) {
	fixture := newDecisionFixture(t)
	id, dismissed := fixture.sent(t, 1, decisionResult), fixture.sent(t, 2, decisionResult)
	if err := fixture.advice.Dismiss(fixture.ctx, dismissed, nil, adviceNow); err != nil {
		t.Fatal(err)
	}
	tracking := inbox.AdviceTracking{WaitingOn: "王小明", WaitingFor: "報價單", DueDate: "2026-11-27"}.Started(adviceNow, []int64{5501})
	remind := adviceNow.Add(inbox.TrackRemindInterval)

	first := fixture.advice.StartTracking(fixture.ctx, id, tracking, remind, adviceNow)
	again := fixture.advice.StartTracking(fixture.ctx, id, tracking, remind.Add(time.Hour), adviceNow)
	ended := fixture.advice.StartTracking(fixture.ctx, dismissed, tracking, remind, adviceNow)
	missing := fixture.advice.StartTracking(fixture.ctx, 999, tracking, remind, adviceNow)

	if first != nil || !errors.Is(again, inbox.ErrAdviceInvalidState) || !errors.Is(ended, inbox.ErrAdviceInvalidState) || !errors.Is(missing, inbox.ErrAdviceNotFound) {
		t.Fatalf("errors %v / %v / %v / %v", first, again, ended, missing)
	}
	batch := statusOf(fixture.ctx, t, fixture.advice, id)
	stored := inbox.StoredTracking(batch.ResultJSON)
	if inbox.StoredKind(batch.ResultJSON) != inbox.KindTrack || stored == nil || stored.WaitingOn != "王小明" || stored.WaitingFor != "報價單" || stored.DueDate != "2026-11-27" ||
		stored.Since != "2026-11-22T12:00:00+08:00" || !slices.Equal(stored.CounterpartIDs, []int64{5501}) {
		t.Fatalf("result %s", *batch.ResultJSON)
	}
	if batch.TrackNextRemindAt == nil || !batch.TrackNextRemindAt.Equal(remind) || batch.OwnerActedAt == nil || !batch.OwnerActedAt.Equal(adviceNow) {
		t.Fatalf("remind %v, owner acted %v", batch.TrackNextRemindAt, batch.OwnerActedAt)
	}
	if records := fixture.records(t); !slices.Equal(records, []string{line(dismissed, "dismiss", "-"), line(id, "kind", `{"from":"action","to":"track"}`)}) {
		t.Fatalf("records %v", records)
	}
}

// Feature: 追蹤中的建議
//
//	Scenario: 儲存追蹤只寫追蹤中的開啟建議；沒給提醒時間時提醒不變；SetTrackRemind 同樣只改追蹤中的
//	  Given 一張追蹤中的建議與一張待辦建議
//	  When 不帶提醒存追蹤、帶提醒存追蹤、對待辦建議存追蹤與設提醒，再略過追蹤中的建議後存追蹤
//	  Then 前兩次寫入，提醒依序不變、改成新的；待辦建議回 false 且不變；略過後沒有下一次提醒且回 false
func Test_InboxAdviceRepository_SaveTrackingAndRemind(t *testing.T) {
	fixture := newDecisionFixture(t)
	tracked, action := fixture.sent(t, 1, decisionResult), fixture.sent(t, 2, decisionResult)
	remind := adviceNow.Add(inbox.TrackRemindInterval)
	fixture.track(t, tracked, remind)
	edited := inbox.AdviceTracking{WaitingOn: "陳經理", WaitingFor: "設計圖", DueDate: "2026-11-30", Since: "2026-11-22T12:00:00+08:00", Seen: []string{"5501:9"}}
	later := adviceNow.Add(72 * time.Hour)

	kept, keptErr := fixture.advice.SaveTracking(fixture.ctx, tracked, edited, nil, adviceNow)
	keptRemind := fixture.remindOf(t, tracked)
	moved, movedErr := fixture.advice.SaveTracking(fixture.ctx, tracked, edited, &later, adviceNow)
	movedRemind := fixture.remindOf(t, tracked)
	onAction, onActionErr := fixture.advice.SaveTracking(fixture.ctx, action, edited, &later, adviceNow)
	remindAction, remindActionErr := fixture.advice.SetTrackRemind(fixture.ctx, action, later, adviceNow)
	if err := fixture.advice.Dismiss(fixture.ctx, tracked, nil, adviceNow); err != nil {
		t.Fatal(err)
	}
	afterDismiss, afterDismissErr := fixture.advice.SaveTracking(fixture.ctx, tracked, edited, nil, adviceNow)

	if !kept || keptErr != nil || keptRemind == nil || !keptRemind.Equal(remind) || !moved || movedErr != nil || movedRemind == nil || !movedRemind.Equal(later) {
		t.Fatalf("kept %v %v (%v), moved %v %v (%v)", kept, keptErr, keptRemind, moved, movedErr, movedRemind)
	}
	if fixture.remindOf(t, tracked) != nil {
		t.Fatalf("dismissed advice keeps the reminder %v", fixture.remindOf(t, tracked))
	}
	if onAction || onActionErr != nil || remindAction || remindActionErr != nil || fixture.remindOf(t, action) != nil || inbox.StoredTracking(statusOf(fixture.ctx, t, fixture.advice, action).ResultJSON) != nil {
		t.Fatalf("action: save %v %v, remind %v %v", onAction, onActionErr, remindAction, remindActionErr)
	}
	if afterDismiss || afterDismissErr != nil {
		t.Fatalf("after dismiss %v %v", afterDismiss, afterDismissErr)
	}
	stored := inbox.StoredTracking(statusOf(fixture.ctx, t, fixture.advice, tracked).ResultJSON)
	if stored == nil || stored.WaitingOn != "陳經理" || stored.DueDate != "2026-11-30" || len(stored.Seen) != 0 || !slices.Equal(stored.CounterpartIDs, []int64{5501}) {
		t.Fatalf("stored %+v", stored)
	}
}

// Feature: 追蹤提醒
//
//	Scenario: 到期提醒只列開啟且追蹤中、提醒時間已到的建議，依提醒時間排序並受上限限制；結案、改分類、加入待辦後不再列出
//	  Given 提醒在 2 小時前、1 小時前、剛好現在、1 小時後的追蹤中建議；已略過的、已結案的、改回待辦的、加入待辦的追蹤建議；提醒欄有值但不是追蹤的待辦建議
//	  When 以上限 2 與 10 讀到期提醒
//	  Then 上限 2 是最早的兩則；上限 10 是那三則已到期的，依提醒時間排序；其他都不列
//
// spectra-scenario: inbox-tracking / Closed tracking is not reminded
func Test_InboxAdviceRepository_DueTrackReminders(t *testing.T) {
	fixture := newDecisionFixture(t)
	latest, earliest, exact, ahead := fixture.sent(t, 1, decisionResult), fixture.sent(t, 2, decisionResult), fixture.sent(t, 3, decisionResult), fixture.sent(t, 4, decisionResult)
	fixture.track(t, latest, adviceNow.Add(-time.Hour))
	fixture.track(t, earliest, adviceNow.Add(-2*time.Hour))
	fixture.track(t, exact, adviceNow)
	fixture.track(t, ahead, adviceNow.Add(time.Hour))
	dismissed, resolved, switched, linked, untracked := fixture.sent(t, 5, decisionResult), fixture.sent(t, 6, decisionResult), fixture.sent(t, 7, decisionResult), fixture.sent(t, 8, decisionResult), fixture.sent(t, 9, decisionResult)
	for _, id := range []int64{dismissed, resolved, switched, linked} {
		fixture.track(t, id, adviceNow.Add(-3*time.Hour))
	}
	if err := fixture.advice.Dismiss(fixture.ctx, dismissed, nil, adviceNow); err != nil {
		t.Fatal(err)
	}
	if ok, err := fixture.advice.CommitReevalResolved(fixture.ctx, resolved, inbox.StateOf(statusOf(fixture.ctx, t, fixture.advice, resolved).ResultJSON), adviceNow, 0, nil); err != nil || !ok {
		t.Fatalf("resolve %v %v", ok, err)
	}
	if err := fixture.advice.SetKind(fixture.ctx, switched, inbox.KindAction, adviceNow); err != nil {
		t.Fatal(err)
	}
	_, ref := realTodo(fixture.ctx, t, fixture.db)
	if ok, err := fixture.advice.SetTodoRef(fixture.ctx, linked, ref, "", adviceNow); err != nil || !ok {
		t.Fatalf("link %v %v", ok, err)
	}
	if err := fixture.db.Exec(`UPDATE inbox_advice_batches SET track_next_remind_at = ? WHERE id = ?`, stamp(adviceNow.Add(-3*time.Hour)), untracked).Error; err != nil {
		t.Fatal(err)
	}

	limited, limitedErr := fixture.advice.DueTrackReminders(fixture.ctx, adviceNow, 2)
	all, allErr := fixture.advice.DueTrackReminders(fixture.ctx, adviceNow, 10)

	if limitedErr != nil || allErr != nil || !slices.Equal(idsOf(limited), []int64{earliest, latest}) || !slices.Equal(idsOf(all), []int64{earliest, latest, exact}) {
		t.Fatalf("limited %v %v, all %v %v", idsOf(limited), limitedErr, idsOf(all), allErr)
	}
}

// Feature: 追蹤中的建議
//
//	Scenario: 加入待辦讓追蹤中的建議成為待辦，存下的追蹤保留不讀
//	  Given 一張追蹤中的建議
//	  When 連結一筆待辦
//	  Then kind 為 action；tracking 仍在 result_json
func Test_InboxAdviceRepository_LinkingATodoEndsTracking(t *testing.T) {
	fixture := newDecisionFixture(t)
	id := fixture.sent(t, 1, decisionResult)
	fixture.track(t, id, adviceNow)
	_, ref := realTodo(fixture.ctx, t, fixture.db)

	linked, err := fixture.advice.SetTodoRef(fixture.ctx, id, ref, "", adviceNow)

	batch := statusOf(fixture.ctx, t, fixture.advice, id)
	if err != nil || !linked || inbox.StoredKind(batch.ResultJSON) != inbox.KindAction || inbox.StoredTracking(batch.ResultJSON) == nil {
		t.Fatalf("linked %v %v, result %s", linked, err, *batch.ResultJSON)
	}
}

// Feature: 追蹤中的建議
//
//	Scenario: 同主題群組包含送出超過 24 小時、仍開啟的追蹤建議；同主題的舊待辦建議不包含
//	  Given 同一主題兩張建議，都在三天前送出，一張追蹤中
//	  When 讀同主題群組
//	  Then 只有追蹤中的那張
func Test_InboxAdviceRepository_TopicGroupKeepsTrackedAdvice(t *testing.T) {
	fixture := newDecisionFixture(t)
	tracked, action := fixture.sent(t, 1, decisionResult), fixture.sent(t, 2, decisionResult)
	fixture.track(t, tracked, adviceNow)

	group, err := fixture.advice.ListTopicGroup(fixture.ctx, -100, "42", adviceNow.AddDate(0, 0, 3))
	fresh, freshErr := fixture.advice.ListTopicGroup(fixture.ctx, -100, "42", adviceNow.Add(time.Hour))

	if err != nil || !slices.Equal(idsOf(group), []int64{tracked}) || freshErr != nil || len(fresh) != 2 || !slices.Contains(idsOf(fresh), action) {
		t.Fatalf("group %v %v, fresh %v %v", idsOf(group), err, idsOf(fresh), freshErr)
	}
}

// Feature: 主動建議清理
//
//	Scenario: 清理保留開啟的追蹤建議；已略過的追蹤建議與開啟的待辦建議照常清理
//	  Given 三張最後更新在 40 天前的已送出建議：開啟的追蹤、已略過的追蹤、開啟的待辦
//	  When 以 30 天前為截止時間清理
//	  Then 只留下開啟的追蹤建議
func Test_InboxAdviceRepository_PruneKeepsOpenTrackedAdvice(t *testing.T) {
	fixture := newDecisionFixture(t)
	open, dismissed, action := fixture.sent(t, 1, decisionResult), fixture.sent(t, 2, decisionResult), fixture.sent(t, 3, decisionResult)
	fixture.track(t, open, adviceNow)
	fixture.track(t, dismissed, adviceNow)
	if err := fixture.advice.Dismiss(fixture.ctx, dismissed, nil, adviceNow); err != nil {
		t.Fatal(err)
	}
	old := adviceNow.AddDate(0, 0, -40)
	for _, id := range []int64{open, dismissed, action} {
		ageBatch(fixture.ctx, t, fixture.advice, id, old, old)
	}

	removed, err := fixture.advice.Prune(fixture.ctx, adviceNow.AddDate(0, 0, -30))

	kept := []int64{}
	for _, id := range []int64{open, dismissed, action} {
		if batches, _, _ := keptOf(fixture.ctx, t, fixture.advice, id); batches == 1 {
			kept = append(kept, id)
		}
	}
	if err != nil || removed != 2 || !slices.Equal(kept, []int64{open}) {
		t.Fatalf("removed %d (%v), kept %v", removed, err, kept)
	}
}

// Feature: 追蹤提醒
//
//	Scenario: 復原已略過的追蹤建議時下次提醒是復原時間加 48 小時；復原待辦建議不設提醒
//	  Given 一張追蹤中的建議與一張待辦建議，都已略過
//	  When 一小時後復原兩張
//	  Then 追蹤建議的提醒為復原時間加 48 小時；待辦建議沒有提醒
func Test_InboxAdviceRepository_RestoreRemindsTrackedAdvice(t *testing.T) {
	fixture := newDecisionFixture(t)
	tracked, action := fixture.sent(t, 1, decisionResult), fixture.sent(t, 2, decisionResult)
	fixture.track(t, tracked, adviceNow)
	for _, id := range []int64{tracked, action} {
		if err := fixture.advice.Dismiss(fixture.ctx, id, nil, adviceNow); err != nil {
			t.Fatal(err)
		}
	}
	restoredAt := adviceNow.Add(time.Hour)

	trackedErr := fixture.advice.Restore(fixture.ctx, tracked, restoredAt)
	actionErr := fixture.advice.Restore(fixture.ctx, action, restoredAt)

	remind := fixture.remindOf(t, tracked)
	if trackedErr != nil || actionErr != nil || remind == nil || !remind.Equal(restoredAt.Add(48*time.Hour)) || fixture.remindOf(t, action) != nil {
		t.Fatalf("errors %v %v, remind %v / %v", trackedErr, actionErr, remind, fixture.remindOf(t, action))
	}
}

// trackingCommands are the commands that change the kind and the tracking of an advice, over records of messages 1
// (from 李小華, user 4401) and 2 (from 王小明, user 5501).
type trackingCommands struct {
	decisionFixture
	setKind *command.SetAdviceKind
	save    *command.SaveAdviceTracking
}

func newTrackingCommands(t *testing.T) trackingCommands {
	t.Helper()
	fixture := newDecisionFixture(t)
	records := recordsFake{records: map[int64]inbox.Record{
		1: {MessageID: 1, ChatID: -100, Direction: inbox.In, From: textOf("李小華"), FromID: 4401},
		2: {MessageID: 2, ChatID: -100, Direction: inbox.In, From: textOf("王小明"), FromID: 5501},
	}}
	return trackingCommands{
		decisionFixture: fixture,
		setKind:         command.NewSetAdviceKind(fixture.advice, records, noNotices{}, adviceClock),
		save:            command.NewSaveAdviceTracking(fixture.advice, adviceClock),
	}
}

// sentOwning stores a delivered advice with the result that owns the messages.
func (fixture trackingCommands) sentOwning(t *testing.T, result string, messages ...int64) int64 {
	t.Helper()
	id, created, err := fixture.advice.CreateBatch(fixture.ctx, newBatch(messages...), adviceNow)
	if err != nil || !created {
		t.Fatalf("create %v %v", created, err)
	}
	for _, step := range []func() (bool, error){
		func() (bool, error) {
			return fixture.advice.ReserveAnalysis(fixture.ctx, id, adviceNow, 3, 10*time.Minute)
		},
		func() (bool, error) { return fixture.advice.RecordSuccess(fixture.ctx, id, result, adviceNow) },
		func() (bool, error) {
			return fixture.advice.ReserveDelivery(fixture.ctx, id, adviceNow, 3, 10*time.Minute)
		},
		func() (bool, error) {
			return fixture.advice.RecordDeliverySuccess(fixture.ctx, id, 900+id, nil, adviceNow)
		},
	} {
		if ok, err := step(); err != nil || !ok {
			t.Fatalf("prepare advice: %v %v", ok, err)
		}
	}
	return id
}

// Feature: 手動切換成追蹤
//
//	Scenario: 手動改成追蹤時等最新對方訊息的寄件者、等標題、沒有期限，提醒在 48 小時後；已在追蹤的不變
//	  Given 一張持有訊息 1（李小華）與 2（王小明）、標題「確認範圍」的待辦建議
//	  When 改成追蹤，改追蹤內容，再改成追蹤一次
//	  Then 第一次：waiting_on 王小明、waiting_for 確認範圍、沒有期限、since 為現在、對方 id 為 [5501, 4401]、提醒在現在加 48 小時；第二次不改內容與提醒，也不多記改分類
func Test_SetAdviceKind_TrackFillsTheTracking(t *testing.T) {
	fixture := newTrackingCommands(t)
	id := fixture.sentOwning(t, decisionResult, 1, 2)

	first := fixture.setKind.Handle(fixture.ctx, id, inbox.KindTrack)
	started := statusOf(fixture.ctx, t, fixture.advice, id)
	_, saveErr := fixture.save.Handle(fixture.ctx, id, command.AdviceTrackingInput{WaitingOn: "王小明", WaitingFor: "修正後報價"})
	again := fixture.setKind.Handle(fixture.ctx, id, inbox.KindTrack)

	stored := inbox.StoredTracking(started.ResultJSON)
	if first != nil || inbox.StoredKind(started.ResultJSON) != inbox.KindTrack || stored == nil || stored.WaitingOn != "王小明" || stored.WaitingFor != "確認範圍" || stored.DueDate != "" ||
		stored.Since != "2026-11-22T12:00:00+08:00" || !slices.Equal(stored.CounterpartIDs, []int64{5501, 4401}) {
		t.Fatalf("first %v, result %s", first, *started.ResultJSON)
	}
	if started.TrackNextRemindAt == nil || !started.TrackNextRemindAt.Equal(adviceNow.Add(48*time.Hour)) {
		t.Fatalf("remind %v", started.TrackNextRemindAt)
	}
	after := statusOf(fixture.ctx, t, fixture.advice, id)
	if saveErr != nil || again != nil || inbox.StoredTracking(after.ResultJSON).WaitingFor != "修正後報價" || !after.TrackNextRemindAt.Equal(*started.TrackNextRemindAt) ||
		!slices.Equal(fixture.records(t), []string{line(id, "kind", `{"from":"action","to":"track"}`)}) {
		t.Fatalf("save %v, again %v, result %s, records %v", saveErr, again, *after.ResultJSON, fixture.records(t))
	}
}

// Feature: 手動切換成追蹤
//
//	Scenario: 曾經追蹤過的建議改回追蹤時沿用存下的追蹤，開始時間重設；已略過的回 ErrAdviceInvalidState；未知分類回 ErrAdviceKind
//	  Given 一張追蹤過、改回待辦的建議（存著等陳經理的設計圖）與一張已略過的建議
//	  When 一天後改成追蹤；對已略過的改成追蹤；送未知分類
//	  Then 追蹤沿用等陳經理的設計圖、since 為一天後；已略過的回 ErrAdviceInvalidState；未知分類回 ErrAdviceKind
func Test_SetAdviceKind_TrackReusesAStoredTracking(t *testing.T) {
	fixture := newTrackingCommands(t)
	earlier, dismissed := fixture.sentOwning(t, decisionResult, 1), fixture.sentOwning(t, decisionResult, 2)
	if err := fixture.setKind.Handle(fixture.ctx, earlier, inbox.KindTrack); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.save.Handle(fixture.ctx, earlier, command.AdviceTrackingInput{WaitingOn: "陳經理", WaitingFor: "設計圖"}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.setKind.Handle(fixture.ctx, earlier, inbox.KindAction); err != nil {
		t.Fatal(err)
	}
	if err := fixture.advice.Dismiss(fixture.ctx, dismissed, nil, adviceNow); err != nil {
		t.Fatal(err)
	}
	later := adviceNow.AddDate(0, 0, 1)
	setKind := command.NewSetAdviceKind(fixture.advice, recordsFake{}, noNotices{}, func() time.Time { return later })

	reused := setKind.Handle(fixture.ctx, earlier, inbox.KindTrack)
	ended := setKind.Handle(fixture.ctx, dismissed, inbox.KindTrack)
	unknown := setKind.Handle(fixture.ctx, earlier, inbox.AdviceKind("todo"))

	batch := statusOf(fixture.ctx, t, fixture.advice, earlier)
	stored := inbox.StoredTracking(batch.ResultJSON)
	if reused != nil || inbox.StoredKind(batch.ResultJSON) != inbox.KindTrack || stored.WaitingOn != "陳經理" || stored.WaitingFor != "設計圖" || stored.Since != "2026-11-23T12:00:00+08:00" ||
		!batch.TrackNextRemindAt.Equal(later.Add(48*time.Hour)) {
		t.Fatalf("reused %v, result %s, remind %v", reused, *batch.ResultJSON, batch.TrackNextRemindAt)
	}
	if !errors.Is(ended, inbox.ErrAdviceInvalidState) || !errors.Is(unknown, inbox.ErrAdviceKind) {
		t.Fatalf("ended %v, unknown %v", ended, unknown)
	}
}

// Feature: 修改追蹤內容
//
//	Scenario: 不合規則的追蹤回 ErrAdviceTracking；不在追蹤的建議回 ErrAdviceInvalidState；不存在回 ErrAdviceNotFound；都不改內容
//	  Given 一張追蹤中的建議與一張待辦建議
//	  When 存空的等誰、41 字的等誰、壞日期；對待辦建議存；對不存在的建議存
//	  Then 依序三個 ErrAdviceTracking、ErrAdviceInvalidState、ErrAdviceNotFound；追蹤中的建議內容不變
func Test_SaveAdviceTracking_Refusals(t *testing.T) {
	fixture := newTrackingCommands(t)
	tracked, action := fixture.sentOwning(t, decisionResult, 1), fixture.sentOwning(t, decisionResult, 2)
	if err := fixture.setKind.Handle(fixture.ctx, tracked, inbox.KindTrack); err != nil {
		t.Fatal(err)
	}
	before := *statusOf(fixture.ctx, t, fixture.advice, tracked).ResultJSON
	refusals := []command.AdviceTrackingInput{
		{WaitingOn: " ", WaitingFor: "報價單"},
		{WaitingOn: "一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十一", WaitingFor: "報價單"},
		{WaitingOn: "王小明", WaitingFor: "報價單", DueDate: "12/23"},
	}

	for _, input := range refusals {
		if _, err := fixture.save.Handle(fixture.ctx, tracked, input); !errors.Is(err, inbox.ErrAdviceTracking) {
			t.Fatalf("%+v: %v", input, err)
		}
	}
	_, onAction := fixture.save.Handle(fixture.ctx, action, command.AdviceTrackingInput{WaitingOn: "a", WaitingFor: "b"})
	_, missing := fixture.save.Handle(fixture.ctx, 999, command.AdviceTrackingInput{WaitingOn: "a", WaitingFor: "b"})

	if !errors.Is(onAction, inbox.ErrAdviceInvalidState) || !errors.Is(missing, inbox.ErrAdviceNotFound) || *statusOf(fixture.ctx, t, fixture.advice, tracked).ResultJSON != before {
		t.Fatalf("action %v, missing %v", onAction, missing)
	}
}

// Feature: 修改追蹤內容
//
//	Scenario: 改成還沒到的期限時提醒移到期限隔天 09:00；期限沒變或已過時提醒不動；系統欄位保留
//	  Given 現在 11/22 12:00 開始追蹤、沒有期限的建議（提醒 11/24 12:00）
//	  When 存期限 2026-11-27；再只改等什麼；再改成已過的 2026-11-20
//	  Then 第一次回傳的追蹤帶期限、提醒為 11/28 09:00；第二次提醒不變；第三次提醒不變；since 與對方 id 一直保留
//
// spectra-scenario: inbox-tracking / Owner sets a deadline
func Test_SaveAdviceTracking_MovesTheReminderToTheDayAfterTheDueDate(t *testing.T) {
	fixture := newTrackingCommands(t)
	id := fixture.sentOwning(t, decisionResult, 2)
	if err := fixture.setKind.Handle(fixture.ctx, id, inbox.KindTrack); err != nil {
		t.Fatal(err)
	}
	dueRemind := time.Date(2026, 11, 28, 9, 0, 0, 0, adviceNow.Location())

	saved, err := fixture.save.Handle(fixture.ctx, id, command.AdviceTrackingInput{WaitingOn: " 王小明 ", WaitingFor: "報價單", DueDate: "2026-11-27"})
	afterDue := fixture.remindOf(t, id)
	_, renameErr := fixture.save.Handle(fixture.ctx, id, command.AdviceTrackingInput{WaitingOn: "王小明", WaitingFor: "正式報價單", DueDate: "2026-11-27"})
	afterRename := fixture.remindOf(t, id)
	_, pastErr := fixture.save.Handle(fixture.ctx, id, command.AdviceTrackingInput{WaitingOn: "王小明", WaitingFor: "正式報價單", DueDate: "2026-11-20"})

	if err != nil || saved.WaitingOn != "王小明" || saved.DueDate != "2026-11-27" || afterDue == nil || !afterDue.Equal(dueRemind) {
		t.Fatalf("saved %+v %v, remind %v", saved, err, afterDue)
	}
	if renameErr != nil || pastErr != nil || !afterRename.Equal(dueRemind) || !fixture.remindOf(t, id).Equal(dueRemind) {
		t.Fatalf("rename %v (%v), past %v (%v)", renameErr, afterRename, pastErr, fixture.remindOf(t, id))
	}
	stored := inbox.StoredTracking(statusOf(fixture.ctx, t, fixture.advice, id).ResultJSON)
	if stored.Since != "2026-11-22T12:00:00+08:00" || !slices.Equal(stored.CounterpartIDs, []int64{5501}) || stored.DueDate != "2026-11-20" {
		t.Fatalf("stored %+v", stored)
	}
}

// Feature: 討論提議改成追蹤
//
//	Scenario: 採用帶 kind track 的提議時建議開始追蹤，通知以追蹤內容改寫
//	  Given 一張持有王小明訊息的待辦建議，討論提議改摘要並改成追蹤
//	  When 採用
//	  Then kind 為 track、等王小明、提醒在 48 小時後、摘要更新；通知改寫一次，內容是追蹤並帶追蹤欄位
func Test_AdoptAdviceDraft_ProposedTrackStartsTracking(t *testing.T) {
	fixture := newTrackingCommands(t)
	id := fixture.sentOwning(t, decisionResult, 2)
	track := inbox.KindTrack
	if err := command.NewProposeAdvice(fixture.advice, adviceClock).Handle(fixture.ctx, command.ProposeAdviceInput{AdviceID: id, Summary: textOf("等王小明回報價"), Kind: &track}); err != nil {
		t.Fatal(err)
	}
	notices := &noticesFake{}
	records := recordsFake{records: map[int64]inbox.Record{2: {MessageID: 2, ChatID: -100, Direction: inbox.In, From: textOf("王小明"), FromID: 5501}}}

	err := command.NewAdoptAdviceDraft(fixture.advice, records, notices, adviceClock).Handle(fixture.ctx, id)

	batch := statusOf(fixture.ctx, t, fixture.advice, id)
	stored := inbox.StoredTracking(batch.ResultJSON)
	if err != nil || inbox.StoredKind(batch.ResultJSON) != inbox.KindTrack || stored == nil || stored.WaitingOn != "王小明" || batch.TrackNextRemindAt == nil ||
		!batch.TrackNextRemindAt.Equal(adviceNow.Add(48*time.Hour)) || batch.ProposalJSON != nil {
		t.Fatalf("adopt %v, result %s, remind %v", err, *batch.ResultJSON, batch.TrackNextRemindAt)
	}
	if len(notices.rewritten) != 1 || notices.rewritten[0].Kind != inbox.KindTrack || notices.rewritten[0].Summary != "等王小明回報價" || notices.rewritten[0].Tracking == nil {
		t.Fatalf("rewritten %+v", notices.rewritten)
	}
}
