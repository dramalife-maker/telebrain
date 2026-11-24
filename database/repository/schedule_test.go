package repository

import (
	"context"
	"io"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/domain/schedule"

	"pkg/rdbms"
)

func newScheduleFixture(t *testing.T) (context.Context, *ScheduleRepository) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "schedule.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := db.WithContext(ctx).Exec(`INSERT INTO projects (id, name, path) VALUES (1, 'alpha', '/a')`).Error; err != nil {
		t.Fatal(err)
	}
	return ctx, NewScheduleRepository(db)
}

func at(text string) time.Time {
	parsed, err := time.Parse("2006-01-02 15:04", text)
	if err != nil {
		panic(err)
	}
	return parsed
}

func draftAt(title, next string) schedule.Draft {
	return schedule.Draft{Title: title, Kind: "static", Prompt: "內容 " + title, Cron: "0 9 * * *", IsRecurring: true, NextRun: at(next), Sphere: "personal", ChatID: 1001}
}

// Feature: 排程儲存
//
//	Scenario: 寫入的欄位完整讀回，時間以 +08:00 儲存而讀回同一瞬間（go-schedules: Schedule data and tool parity）
//	  Given 一筆 agent 排程（thread、專案、agent、model、一次性規則）
//	  When 寫入並讀回
//	  Then 欄位相同、狀態 active、沒有暫停與執行紀錄；資料庫裡的 next_run 是帶 +08:00 的台灣時間文字；不存在的 id 回 nil
func Test_ScheduleRepository_AddAndGet(t *testing.T) {
	ctx, repository := newScheduleFixture(t)
	thread, project, agent, model := int64(1348), int64(1), "fake", "opus"
	draft := schedule.Draft{Title: "晨會", Kind: "agent", Prompt: "整理待辦", Cron: "2026-08-03 09:00", NextRun: at("2026-08-03 01:00"), Sphere: "work", ChatID: -1002346896729, ThreadID: &thread, ProjectID: &project, AgentType: &agent, AgentModel: &model}

	id, err := repository.Add(ctx, draft, at("2026-08-01 00:00"))
	got, getErr := repository.Get(ctx, id)
	missing, missingErr := repository.Get(ctx, 999)

	var stored string
	if scanErr := repository.db.WithContext(ctx).Raw("SELECT next_run FROM schedules WHERE id = ?", id).Scan(&stored).Error; scanErr != nil {
		t.Fatal(scanErr)
	}
	if err != nil || getErr != nil || missingErr != nil || missing != nil || got == nil {
		t.Fatalf("add %v, get %v %v, missing %v %v", err, got, getErr, missing, missingErr)
	}
	if got.Title != "晨會" || got.Kind != "agent" || got.IsRecurring || got.Status != "active" || got.ChatID != -1002346896729 || *got.ThreadID != 1348 ||
		*got.ProjectID != 1 || *got.AgentType != "fake" || *got.AgentModel != "opus" || got.PausedAt != nil || got.LastRunAt != nil || got.LastResult != nil || !got.NextRun.Equal(at("2026-08-03 01:00")) {
		t.Fatalf("schedule = %+v", got)
	}
	if stored != "2026-08-03 09:00:00+08:00" {
		t.Fatalf("stored next_run = %q", stored)
	}
}

// Feature: 排程儲存
//
//	Scenario: 列表含專案名稱，進行中在前、已結束在後，下次執行由早到晚、未排定的最後（go-schedules: Schedule deletion and status filters）
//	  Given 下次執行為 3 日、1 日的進行中排程、一筆已結束與一筆未排定的進行中排程，其一綁專案 alpha
//	  When 列出
//	  Then 順序是 1 日、3 日、未排定、已結束；專案名稱帶出
func Test_ScheduleRepository_ListOrdersAndNamesTheProject(t *testing.T) {
	ctx, repository := newScheduleFixture(t)
	project, agent := int64(1), "fake"
	third := draftAt("third", "2026-08-03 01:00")
	third.Kind, third.ProjectID, third.AgentType = "agent", &project, &agent
	idThird, _ := repository.Add(ctx, third, at("2026-08-01 00:00"))
	_, _ = repository.Add(ctx, draftAt("first", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	idDone, _ := repository.Add(ctx, draftAt("done", "2026-08-02 01:00"), at("2026-08-01 00:00"))
	_, _ = repository.Cancel(ctx, idDone)
	idUnset, _ := repository.Add(ctx, draftAt("unset", "2026-08-02 01:00"), at("2026-08-01 00:00"))
	if err := repository.db.WithContext(ctx).Exec("UPDATE schedules SET next_run = NULL WHERE id = ?", idUnset).Error; err != nil {
		t.Fatal(err)
	}

	listed, err := repository.List(ctx)

	var titles []string
	for _, row := range listed {
		titles = append(titles, row.Title)
	}
	if err != nil || len(titles) != 4 || titles[0] != "first" || titles[1] != "third" || titles[2] != "unset" || titles[3] != "done" {
		t.Fatalf("titles %v, err %v", titles, err)
	}
	for _, row := range listed {
		if row.ID == idThird && (row.ProjectName == nil || *row.ProjectName != "alpha") {
			t.Fatalf("project name = %v", row.ProjectName)
		}
	}
}

// Feature: 排程儲存
//
//	Scenario: 部分更新只改帶值的欄位、可清掉選填欄位，只對進行中的排程生效（go-schedules: Schedule data and tool parity）
//	  Given 一筆 agent 排程（model、專案）與一筆已結束的排程
//	  When 改標題與規則、清掉 model 與專案、改已結束的排程、送出空更新
//	  Then 改到的欄位變了、其他不變；清掉的欄位為 NULL；已結束的不變且回 false；空更新回 false
func Test_ScheduleRepository_PartialUpdate(t *testing.T) {
	ctx, repository := newScheduleFixture(t)
	project, agent, model := int64(1), "fake", "opus"
	draft := draftAt("舊", "2026-08-03 01:00")
	draft.Kind, draft.ProjectID, draft.AgentType, draft.AgentModel = "agent", &project, &agent, &model
	id, _ := repository.Add(ctx, draft, at("2026-08-01 00:00"))
	doneID, _ := repository.Add(ctx, draftAt("結束", "2026-08-03 01:00"), at("2026-08-01 00:00"))
	_, _ = repository.Cancel(ctx, doneID)
	title, cron, recurring, next := "新", "30 9 * * 1", true, at("2026-08-03 01:30")

	changed, err := repository.Update(ctx, id, schedule.Update{Title: &title, Cron: &cron, IsRecurring: &recurring, NextRun: &next, AgentModel: schedule.Clear[string](), ProjectID: schedule.Clear[int64]()})
	got, _ := repository.Get(ctx, id)
	doneChanged, doneErr := repository.Update(ctx, doneID, schedule.Update{Title: &title})
	doneRow, _ := repository.Get(ctx, doneID)
	emptyChanged, emptyErr := repository.Update(ctx, id, schedule.Update{})

	if err != nil || !changed || got.Title != "新" || got.Cron != "30 9 * * 1" || !got.NextRun.Equal(next) || got.AgentModel != nil || got.ProjectID != nil || *got.AgentType != "fake" || got.Prompt != draft.Prompt {
		t.Fatalf("changed %v err %v, row %+v", changed, err, got)
	}
	if doneErr != nil || doneChanged || doneRow.Title != "結束" || emptyErr != nil || emptyChanged {
		t.Fatalf("done: %v %v %q, empty: %v %v", doneChanged, doneErr, doneRow.Title, emptyChanged, emptyErr)
	}
}

// Feature: 排程儲存
//
//	Scenario: 暫停與恢復是條件式更新，只對符合狀態的列生效；刪除與取消（go-schedules: Schedule pause and resume）
//	  Given 一筆進行中的排程
//	  When 暫停兩次、恢復兩次、取消、再暫停、刪除兩次
//	  Then 第一次暫停與第一次恢復成功、重複的回 false；恢復寫入新的下次執行並清掉 paused_at；取消後暫停與恢復都回 false；刪除第一次成功第二次回 false
func Test_ScheduleRepository_PauseResumeCancelDelete(t *testing.T) {
	ctx, repository := newScheduleFixture(t)
	id, _ := repository.Add(ctx, draftAt("a", "2026-08-03 01:00"), at("2026-08-01 00:00"))
	next := at("2026-08-04 01:00")

	paused, _ := repository.Pause(ctx, id, at("2026-08-02 00:00"))
	pausedAgain, _ := repository.Pause(ctx, id, at("2026-08-02 00:01"))
	held, _ := repository.Get(ctx, id)
	resumed, _ := repository.Resume(ctx, id, next)
	resumedAgain, _ := repository.Resume(ctx, id, next)
	freed, _ := repository.Get(ctx, id)
	cancelled, _ := repository.Cancel(ctx, id)
	cancelledAgain, _ := repository.Cancel(ctx, id)
	pausedDone, _ := repository.Pause(ctx, id, at("2026-08-02 00:00"))
	deleted, _ := repository.Delete(ctx, id)
	deletedAgain, _ := repository.Delete(ctx, id)

	if !paused || pausedAgain || held.PausedAt == nil || !held.PausedAt.Equal(at("2026-08-02 00:00")) {
		t.Fatalf("pause: %v %v %+v", paused, pausedAgain, held)
	}
	if !resumed || resumedAgain || freed.PausedAt != nil || !freed.NextRun.Equal(next) {
		t.Fatalf("resume: %v %v %+v", resumed, resumedAgain, freed)
	}
	if !cancelled || cancelledAgain || pausedDone || !deleted || deletedAgain {
		t.Fatalf("cancel %v %v, pause done %v, delete %v %v", cancelled, cancelledAgain, pausedDone, deleted, deletedAgain)
	}
}

// Feature: 到期排程與認領
//
//	Scenario: 到期查詢只回進行中、未暫停、下次執行不晚於現在的排程，依下次執行與 id 排序（go-schedules: A due schedule is claimed once）
//	  Given 到期的兩筆（同一時間）、未到期、暫停、已結束與未排定各一筆
//	  When 查詢到期
//	  Then 只回兩筆到期的，同一時間時 id 小的在前
func Test_ScheduleRepository_Due(t *testing.T) {
	ctx, repository := newScheduleFixture(t)
	later, _ := repository.Add(ctx, draftAt("later", "2026-08-02 01:00"), at("2026-08-01 00:00"))
	sameA, _ := repository.Add(ctx, draftAt("sameA", "2026-08-01 02:00"), at("2026-08-01 00:00"))
	sameB, _ := repository.Add(ctx, draftAt("sameB", "2026-08-01 02:00"), at("2026-08-01 00:00"))
	future, _ := repository.Add(ctx, draftAt("future", "2026-08-09 02:00"), at("2026-08-01 00:00"))
	heldID, _ := repository.Add(ctx, draftAt("held", "2026-08-01 02:00"), at("2026-08-01 00:00"))
	_, _ = repository.Pause(ctx, heldID, at("2026-08-01 00:00"))
	doneID, _ := repository.Add(ctx, draftAt("done", "2026-08-01 02:00"), at("2026-08-01 00:00"))
	_, _ = repository.Cancel(ctx, doneID)
	unsetID, _ := repository.Add(ctx, draftAt("unset", "2026-08-01 02:00"), at("2026-08-01 00:00"))
	_ = repository.db.WithContext(ctx).Exec("UPDATE schedules SET next_run = NULL WHERE id = ?", unsetID).Error
	_, _, _ = later, future, heldID

	due, err := repository.Due(ctx, at("2026-08-02 01:00"))

	var ids []int64
	for _, row := range due {
		ids = append(ids, row.ID)
	}
	if err != nil || len(ids) != 3 || ids[0] != sameA || ids[1] != sameB || ids[2] != later {
		t.Fatalf("due ids %v, err %v", ids, err)
	}
}

// Feature: 到期排程與認領
//
//	Scenario: 認領是條件式更新：週期排程推進下次執行、一次性排程轉 done，同一筆只有一個呼叫者認領得到（go-schedules: A due schedule is claimed once）
//	  Given 一筆週期排程與一筆一次性排程，下次執行都是 2026-08-01 01:00
//	  When 各以相同的預期下次執行認領兩次，再以過時的預期值認領
//	  Then 每筆只有第一次成功；週期的 next_run 被推進、一次性的 status 變 done；過時的預期值回 false；暫停中的不能被認領
func Test_ScheduleRepository_ClaimIsConditional(t *testing.T) {
	ctx, repository := newScheduleFixture(t)
	recurring, _ := repository.Add(ctx, draftAt("recurring", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	once := draftAt("once", "2026-08-01 01:00")
	once.IsRecurring, once.Cron = false, "2026-08-01 09:00"
	onceID, _ := repository.Add(ctx, once, at("2026-08-01 00:00"))
	heldID, _ := repository.Add(ctx, draftAt("held", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	_, _ = repository.Pause(ctx, heldID, at("2026-08-01 00:30"))
	expected, nextDay := at("2026-08-01 01:00"), at("2026-08-02 01:00")

	first, _ := repository.Claim(ctx, recurring, expected, schedule.Advance{NextRun: nextDay})
	second, _ := repository.Claim(ctx, recurring, expected, schedule.Advance{NextRun: nextDay})
	stale, _ := repository.Claim(ctx, recurring, at("2026-07-01 01:00"), schedule.Advance{NextRun: nextDay})
	onceFirst, _ := repository.Claim(ctx, onceID, expected, schedule.Advance{IsDone: true})
	onceSecond, _ := repository.Claim(ctx, onceID, expected, schedule.Advance{IsDone: true})
	held, _ := repository.Claim(ctx, heldID, expected, schedule.Advance{NextRun: nextDay})
	recurringRow, _ := repository.Get(ctx, recurring)
	onceRow, _ := repository.Get(ctx, onceID)

	if !first || second || stale || !onceFirst || onceSecond || held {
		t.Fatalf("claims: %v %v %v / %v %v / held %v", first, second, stale, onceFirst, onceSecond, held)
	}
	if !recurringRow.NextRun.Equal(nextDay) || recurringRow.Status != "active" || onceRow.Status != "done" || !onceRow.NextRun.Equal(expected) {
		t.Fatalf("recurring %+v, once %+v", recurringRow, onceRow)
	}
}

// Feature: 到期排程與認領
//
//	Scenario: 十個呼叫者同時認領同一筆到期排程，只有一個成功（go-schedules: A due schedule is claimed once）
//	  Given 一筆到期的週期排程
//	  When 10 個 goroutine 同時以相同的預期下次執行認領
//	  Then 恰好一個回 true，其餘 false，沒有錯誤
func Test_ScheduleRepository_ConcurrentClaimsGrantOne(t *testing.T) {
	ctx, repository := newScheduleFixture(t)
	id, _ := repository.Add(ctx, draftAt("a", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	const callers = 10
	granted := make([]bool, callers)
	errs := make([]error, callers)
	var group sync.WaitGroup
	for caller := range callers {
		group.Add(1)
		go func() {
			defer group.Done()
			granted[caller], errs[caller] = repository.Claim(ctx, id, at("2026-08-01 01:00"), schedule.Advance{NextRun: at("2026-08-02 01:00")})
		}()
	}
	group.Wait()

	wins := 0
	for caller := range callers {
		if errs[caller] != nil {
			t.Fatalf("caller %d: %v", caller, errs[caller])
		}
		if granted[caller] {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("%d callers claimed the schedule", wins)
	}
}

// Feature: 排程執行結果
//
//	Scenario: 記錄最近一次執行的時間、結果與失敗原因，成功時清掉原因（go-schedules: Schedule run outcome is recorded）
//	  Given 一筆排程
//	  When 記錄 failed 與原因，再記錄 ok 沒有原因
//	  Then 先是 failed 與原因，後是 ok 且原因為 NULL，時間為最近一次
func Test_ScheduleRepository_RecordRun(t *testing.T) {
	ctx, repository := newScheduleFixture(t)
	id, _ := repository.Add(ctx, draftAt("a", "2026-08-01 01:00"), at("2026-08-01 00:00"))
	reason := "boom"

	failErr := repository.RecordRun(ctx, id, at("2026-08-01 02:00"), "failed", &reason)
	failed, _ := repository.Get(ctx, id)
	okErr := repository.RecordRun(ctx, id, at("2026-08-01 03:00"), "ok", nil)
	ok, _ := repository.Get(ctx, id)

	if failErr != nil || okErr != nil || *failed.LastResult != "failed" || *failed.LastError != "boom" || !failed.LastRunAt.Equal(at("2026-08-01 02:00")) {
		t.Fatalf("failed row %+v (%v %v)", failed, failErr, okErr)
	}
	if *ok.LastResult != "ok" || ok.LastError != nil || !ok.LastRunAt.Equal(at("2026-08-01 03:00")) {
		t.Fatalf("ok row %+v", ok)
	}
}
