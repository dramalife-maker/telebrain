package repository

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/studio"
)

var studioNow = time.Date(2026, 12, 18, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))

func newStudioRepository(t *testing.T) (context.Context, *StudioRepository) {
	t.Helper()
	ctx, db, _ := adviceDatabase(t)
	return ctx, NewStudioRepository(db)
}

func (repository *StudioRepository) mustStudio(ctx context.Context, t *testing.T, name string) studio.Studio {
	t.Helper()
	created, err := repository.CreateStudio(ctx, studio.Draft{Name: name}, studioNow)
	if err != nil {
		t.Fatalf("create studio %q: %v", name, err)
	}
	return created
}

func (repository *StudioRepository) mustOpen(ctx context.Context, t *testing.T, session studio.NewSession) studio.Session {
	t.Helper()
	opened, err := repository.OpenSession(ctx, session, studio.Limits{Sessions: 100, WorkersPerStudio: 100}, studioNow)
	if err != nil {
		t.Fatalf("open %+v: %v", session, err)
	}
	return opened
}

func window(studioID int64) studio.NewSession {
	return studio.NewSession{StudioID: studioID, Role: studio.RoleWindow, TaskText: "整理 TODO", Model: "opus", Effort: "high"}
}

func worker(studioID, parent int64) studio.NewSession {
	return studio.NewSession{StudioID: studioID, Role: studio.RoleWorker, ParentID: &parent, TaskText: "列出 TODO"}
}

// Feature: 工作室
//
//	Scenario: 建立工作室存下清理後的欄位；名稱不分大小寫重複被拒，不合格的名稱與用途被拒
//	  Given 一個工作室「整理 Ops」
//	  When 建立「  整理 OPS 」、「Éa」後再建「éA」、空白名稱、41 字名稱、201 字用途
//	  Then 第一個回 ErrNameTaken；「Éa」與「éA」也算同名；其餘回 ErrName 或 ErrPurpose；清單只有成功的那些，由舊到新
//
// spectra-scenario: studios / Duplicate name is refused
func Test_StudioRepository_CreateStudio_NamesAreUniqueIgnoringCase(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	first, err := repository.CreateStudio(ctx, studio.Draft{Name: "整理 Ops", Purpose: " 整理專案 TODO ", WindowModel: "opus", WindowEffort: "high"}, studioNow)
	if err != nil || first.ID != 1 || first.Status != studio.StatusActive || first.Purpose != "整理專案 TODO" || first.WindowModel != "opus" || !first.CreatedAt.Equal(studioNow) {
		t.Fatalf("first studio %+v, %v", first, err)
	}
	if _, err := repository.CreateStudio(ctx, studio.Draft{Name: "Éa"}, studioNow); err != nil {
		t.Fatal(err)
	}

	for _, refused := range []struct {
		draft studio.Draft
		want  error
	}{
		{studio.Draft{Name: "  整理 OPS "}, studio.ErrNameTaken},
		{studio.Draft{Name: "éA"}, studio.ErrNameTaken},
		{studio.Draft{Name: " "}, studio.ErrName},
		{studio.Draft{Name: strings.Repeat("名", 41)}, studio.ErrName},
		{studio.Draft{Name: "新的", Purpose: strings.Repeat("用", 201)}, studio.ErrPurpose},
	} {
		if _, err := repository.CreateStudio(ctx, refused.draft, studioNow); !errors.Is(err, refused.want) {
			t.Errorf("CreateStudio(%+v) = %v, want %v", refused.draft, err, refused.want)
		}
	}
	studios, err := repository.Studios(ctx)
	if err != nil || len(studios) != 2 || studios[0].Name != "整理 Ops" || studios[1].Name != "Éa" {
		t.Fatalf("studios %+v, %v", studios, err)
	}
	if _, err := repository.Studio(ctx, 99); !errors.Is(err, studio.ErrNotFound) {
		t.Errorf("a studio that is not there: %v", err)
	}
}

// Feature: 指派任務
//
//	Scenario: 開窗口存任務原文與標題、模型與強度，狀態是執行中；已有執行中的窗口就回 ErrWindowRunning，同時兩次只成功一次；窗口結束後可以再開
//	  Given 工作室 W-1 與 W-2
//	  When 對 W-1 開窗口，再開一次；對 W-2 同時開兩個窗口；W-1 的窗口結束後再開
//	  Then 第一次成功，session 帶標題「整理 TODO」、模型 opus、強度 high；第二次 ErrWindowRunning；W-2 兩個同時開的恰好一個成功；結束後再開成功
//
// spectra-scenario: studios / Assignment starts a window
// spectra-scenario: studios / Second assignment while a window runs
func Test_StudioRepository_OpenSession_OneRunningWindowPerStudio(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	first, second := repository.mustStudio(ctx, t, "一"), repository.mustStudio(ctx, t, "二")

	opened := repository.mustOpen(ctx, t, window(first.ID))
	_, again := repository.OpenSession(ctx, window(first.ID), studio.DefaultLimits, studioNow)

	if opened.Role != studio.RoleWindow || opened.Status != studio.SessionRunning || opened.Task != "整理 TODO" || opened.TaskText != "整理 TODO" || opened.Model != "opus" ||
		opened.Effort != "high" || opened.ParentID != nil || opened.EndedAt != nil || !opened.StartedAt.Equal(studioNow) || !opened.LastEventAt.Equal(studioNow) || !opened.Running() {
		t.Fatalf("opened %+v", opened)
	}
	if !errors.Is(again, studio.ErrWindowRunning) {
		t.Fatalf("second window: %v", again)
	}

	results := make(chan error, 2)
	var start sync.WaitGroup
	start.Add(1)
	for range 2 {
		go func() {
			start.Wait()
			_, err := repository.OpenSession(ctx, window(second.ID), studio.DefaultLimits, studioNow)
			results <- err
		}()
	}
	start.Done()
	first1, first2 := <-results, <-results
	if succeeded := btoi(first1 == nil) + btoi(first2 == nil); succeeded != 1 || (first1 != nil && !errors.Is(first1, studio.ErrWindowRunning)) || (first2 != nil && !errors.Is(first2, studio.ErrWindowRunning)) {
		t.Fatalf("simultaneous windows: %v, %v", first1, first2)
	}

	if changed, err := repository.SetStatus(ctx, opened.ID, studio.SessionDone, studioNow.Add(time.Minute)); err != nil || !changed {
		t.Fatalf("end the window: %v %v", changed, err)
	}
	if _, err := repository.OpenSession(ctx, window(first.ID), studio.DefaultLimits, studioNow); err != nil {
		t.Fatalf("a window after the first ended: %v", err)
	}
	if _, err := repository.OpenSession(ctx, window(99), studio.DefaultLimits, studioNow); !errors.Is(err, studio.ErrNotFound) {
		t.Errorf("a window of no studio: %v", err)
	}
	if _, err := repository.OpenSession(ctx, studio.NewSession{StudioID: first.ID, Role: studio.RoleWindow, TaskText: " "}, studio.DefaultLimits, studioNow); !errors.Is(err, studio.ErrTask) {
		t.Errorf("a blank task: %v", err)
	}
}

func btoi(value bool) int {
	if value {
		return 1
	}
	return 0
}

// Feature: 上限
//
//	Scenario: 全部執行中的 session 最多 3 個、每個工作室的 worker 最多 2 個；結束的不算；worker 要有同一個工作室的執行中窗口
//	  Given 三個工作室各有一個執行中的窗口（上限 3 個 session），另一個工作室上限 8 個 session、2 個 worker
//	  When 再開第四個窗口；對有窗口的工作室開三個 worker；worker 的窗口已結束或在別的工作室
//	  Then 第四個窗口 ErrSessionLimit；第三個 worker ErrWorkerLimit，前兩個成功；結束一個 worker 後可再開；窗口已結束或別的工作室的窗口回 ErrWindowEnded
//
// spectra-scenario: studios / Fourth session is refused
func Test_StudioRepository_OpenSession_Limits(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	for _, name := range []string{"一", "二", "三"} {
		repository.mustOpen(ctx, t, window(repository.mustStudio(ctx, t, name).ID))
	}
	fourth := repository.mustStudio(ctx, t, "四")
	if _, err := repository.OpenSession(ctx, window(fourth.ID), studio.Limits{Sessions: 3, WorkersPerStudio: 2}, studioNow); !errors.Is(err, studio.ErrSessionLimit) {
		t.Fatalf("the fourth session: %v", err)
	}

	limits := studio.Limits{Sessions: 8, WorkersPerStudio: 2}
	parent := repository.mustOpen(ctx, t, window(fourth.ID))
	one, errOne := repository.OpenSession(ctx, worker(fourth.ID, parent.ID), limits, studioNow)
	_, errTwo := repository.OpenSession(ctx, worker(fourth.ID, parent.ID), limits, studioNow)
	_, errThree := repository.OpenSession(ctx, worker(fourth.ID, parent.ID), limits, studioNow)
	if errOne != nil || errTwo != nil || !errors.Is(errThree, studio.ErrWorkerLimit) || one.ParentID == nil || *one.ParentID != parent.ID || one.Role != studio.RoleWorker {
		t.Fatalf("workers: %v %v %v, first %+v", errOne, errTwo, errThree, one)
	}
	if _, err := repository.SetStatus(ctx, one.ID, studio.SessionStopped, studioNow); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.OpenSession(ctx, worker(fourth.ID, parent.ID), studio.Limits{Sessions: 8, WorkersPerStudio: 2}, studioNow); err != nil {
		t.Errorf("a worker after one ended: %v", err)
	}

	other := repository.mustStudio(ctx, t, "五")
	if _, err := repository.OpenSession(ctx, worker(other.ID, parent.ID), studio.Limits{Sessions: 10, WorkersPerStudio: 10}, studioNow); !errors.Is(err, studio.ErrWindowEnded) {
		t.Errorf("a worker of a window of another studio: %v", err)
	}
	if _, err := repository.SetStatus(ctx, parent.ID, studio.SessionFailed, studioNow); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.OpenSession(ctx, worker(fourth.ID, parent.ID), studio.Limits{Sessions: 10, WorkersPerStudio: 10}, studioNow); !errors.Is(err, studio.ErrWindowEnded) {
		t.Errorf("a worker of an ended window: %v", err)
	}
}

// Feature: session 狀態
//
//	Scenario: 狀態在執行中之間轉換；轉到結束的狀態會寫結束時間，結束後不能再改；不認得的狀態被拒
//	  Given 一個執行中的窗口
//	  When 設為 blocked、設為 done、再設為 running、對不存在的 session 設狀態、設為不認得的狀態
//	  Then blocked 仍執行中；done 之後有結束時間且不再執行中；之後的設定回 false；不認得的狀態回錯誤；agent session id 可記錄
func Test_StudioRepository_SetStatus_EndsOnce(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	opened := repository.mustOpen(ctx, t, window(repository.mustStudio(ctx, t, "一").ID))

	blocked, _ := repository.SetStatus(ctx, opened.ID, studio.SessionBlocked, studioNow.Add(time.Minute))
	afterBlocked, _ := repository.Session(ctx, opened.ID)
	done, _ := repository.SetStatus(ctx, opened.ID, studio.SessionDone, studioNow.Add(2*time.Minute))
	afterDone, _ := repository.Session(ctx, opened.ID)
	again, againErr := repository.SetStatus(ctx, opened.ID, studio.SessionRunning, studioNow.Add(3*time.Minute))
	endedAgain, endedAgainErr := repository.SetStatus(ctx, opened.ID, studio.SessionFailed, studioNow.Add(4*time.Minute))
	missing, missingErr := repository.SetStatus(ctx, 99, studio.SessionDone, studioNow)
	_, badErr := repository.SetStatus(ctx, opened.ID, "paused", studioNow)
	acpErr := repository.SetAgentSession(ctx, opened.ID, "acp-1")
	final, _ := repository.Session(ctx, opened.ID)

	if !blocked || afterBlocked.Status != studio.SessionBlocked || !afterBlocked.Running() || !done || afterDone.Status != studio.SessionDone || afterDone.Running() ||
		!afterDone.EndedAt.Equal(studioNow.Add(2*time.Minute)) || again || againErr != nil || endedAgain || endedAgainErr != nil || missing || missingErr != nil || badErr == nil || acpErr != nil ||
		final.ACPSessionID == nil || *final.ACPSessionID != "acp-1" || final.Status != studio.SessionDone {
		t.Fatalf("blocked %v %+v, done %v %+v, again %v %v, missing %v %v, bad %v, acp %v %+v", blocked, afterBlocked, done, afterDone, again, againErr, missing, missingErr, badErr, acpErr, final)
	}
	running, err := repository.RunningSessions(ctx)
	all, allErr := repository.Sessions(ctx, afterDone.StudioID)
	if err != nil || len(running) != 0 || allErr != nil || len(all) != 1 {
		t.Fatalf("running %+v %v, all %+v %v", running, err, all, allErr)
	}
}

// Feature: 工作室事件
//
//	Scenario: 事件存進資料庫並更新 session 的最後事件時間；不合格的事件被拒；回報、未讀決定、已讀與通知送達各自的查詢
//	  Given 一個工作室與窗口
//	  When 寫 assigned、一筆需要決定並要通知的回報、一筆不需要決定的回報、一筆不合格的事件
//	  Then 事件依序可讀、最後事件時間是最後一筆的時間；不合格的被拒且沒寫入；回報新到舊；未讀決定 1，標已讀後 0；未送達的通知只有那一筆，標送達後沒有；已讀、送達只會成功一次
//
// spectra-scenario: studios / Worker events reach the window by push
func Test_StudioRepository_Events(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	studioRow := repository.mustStudio(ctx, t, "一")
	opened := repository.mustOpen(ctx, t, window(studioRow.ID))
	report := `{"conclusion":"完成"}`
	event := func(kind studio.EventKind, minutes int, change func(*studio.Event)) studio.Event {
		made := studio.Event{StudioID: studioRow.ID, SessionID: opened.ID, Kind: kind, Summary: "摘要", CreatedAt: studioNow.Add(time.Duration(minutes) * time.Minute)}
		change(&made)
		return made
	}
	assigned, err := repository.AppendEvent(ctx, event(studio.EventAssigned, 1, func(*studio.Event) {}))
	needing, needErr := repository.AppendEvent(ctx, event(studio.EventReport, 2, func(e *studio.Event) { e.ReportJSON, e.NeedsDecision, e.Notify = &report, true, true }))
	plain, plainErr := repository.AppendEvent(ctx, event(studio.EventReport, 3, func(e *studio.Event) { e.ReportJSON = &report }))
	_, badErr := repository.AppendEvent(ctx, event(studio.EventProgress, 4, func(e *studio.Event) { e.NeedsDecision = true }))
	_, otherErr := repository.AppendEvent(ctx, studio.Event{StudioID: studioRow.ID + 1, SessionID: opened.ID, Kind: studio.EventProgress, Summary: "x", CreatedAt: studioNow})
	if err != nil || needErr != nil || plainErr != nil || badErr == nil || otherErr == nil || assigned.ID == 0 || needing.ID <= assigned.ID || plain.ID <= needing.ID {
		t.Fatalf("append: %v %v %v, bad %v, other studio %v", err, needErr, plainErr, badErr, otherErr)
	}

	events, _ := repository.Events(ctx, opened.ID)
	after, _ := repository.Session(ctx, opened.ID)
	reports, _ := repository.Reports(ctx, studioRow.ID, 10)
	limited, _ := repository.Reports(ctx, studioRow.ID, 1)
	unread, _ := repository.UnreadDecisions(ctx, studioRow.ID)
	if len(events) != 3 || events[0].Kind != studio.EventAssigned || events[2].ID != plain.ID || !after.LastEventAt.Equal(studioNow.Add(3*time.Minute)) ||
		len(reports) != 2 || reports[0].ID != plain.ID || len(limited) != 1 || limited[0].ID != plain.ID || unread != 1 || !events[1].NeedsDecision || !events[1].Notify || events[1].ReportJSON == nil {
		t.Fatalf("events %+v, session %+v, reports %+v, unread %d", events, after, reports, unread)
	}

	read, _ := repository.MarkRead(ctx, needing.ID, studioNow.Add(time.Hour))
	readAgain, _ := repository.MarkRead(ctx, needing.ID, studioNow.Add(2*time.Hour))
	readProgress, readProgressErr := repository.MarkRead(ctx, assigned.ID, studioNow)
	unreadAfter, _ := repository.UnreadDecisions(ctx, studioRow.ID)
	if !read || readAgain || readProgress || readProgressErr != nil || unreadAfter != 0 {
		t.Fatalf("read %v %v %v, unread after %d", read, readAgain, readProgress, unreadAfter)
	}

	pending, _ := repository.Undelivered(ctx)
	delivered, _ := repository.MarkDelivered(ctx, needing.ID, studioNow.Add(time.Hour))
	deliveredAgain, _ := repository.MarkDelivered(ctx, needing.ID, studioNow.Add(2*time.Hour))
	deliveredPlain, deliveredPlainErr := repository.MarkDelivered(ctx, plain.ID, studioNow)
	pendingAfter, _ := repository.Undelivered(ctx)
	if len(pending) != 1 || pending[0].ID != needing.ID || !delivered || deliveredAgain || deliveredPlain || deliveredPlainErr != nil || len(pendingAfter) != 0 {
		t.Fatalf("pending %+v, delivered %v %v %v, after %+v", pending, delivered, deliveredAgain, deliveredPlain, pendingAfter)
	}
}

// Feature: 工作室事件
//
//	Scenario: 比 session 最後事件時間更早的事件不會把它往回移
//	  Given 最後事件在第 5 分鐘的窗口
//	  When 寫一筆第 1 分鐘的事件
//	  Then 最後事件時間仍是第 5 分鐘
func Test_StudioRepository_AppendEvent_NeverMovesTheLastEventBack(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	studioRow := repository.mustStudio(ctx, t, "一")
	opened := repository.mustOpen(ctx, t, window(studioRow.ID))
	for _, minutes := range []int{5, 1} {
		if _, err := repository.AppendEvent(ctx, studio.Event{StudioID: studioRow.ID, SessionID: opened.ID, Kind: studio.EventProgress, Summary: "x", CreatedAt: studioNow.Add(time.Duration(minutes) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}

	after, err := repository.Session(ctx, opened.ID)

	if err != nil || !after.LastEventAt.Equal(studioNow.Add(5*time.Minute)) {
		t.Fatalf("last event %v, %v", after.LastEventAt, err)
	}
}

// Feature: 重啟
//
//	Scenario: 啟動時沒結束的 session 都標 failed 並寫 interrupted「程式重啟」，只有窗口的那筆要通知；已結束的不動；再跑一次沒有變化
//	  Given 一個執行中的窗口與 worker、一個已結束的窗口
//	  When 標記被打斷的 session 兩次
//	  Then 第一次回 2；兩個都 failed、各一個 interrupted 事件、只有窗口的 notify；已結束的沒有新事件；第二次回 0 且沒有新事件
//
// spectra-scenario: studios / Window interrupted by a restart
func Test_StudioRepository_InterruptRunning(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	studioRow, other := repository.mustStudio(ctx, t, "一"), repository.mustStudio(ctx, t, "二")
	parent := repository.mustOpen(ctx, t, window(studioRow.ID))
	child := repository.mustOpen(ctx, t, worker(studioRow.ID, parent.ID))
	finished := repository.mustOpen(ctx, t, window(other.ID))
	if _, err := repository.SetStatus(ctx, finished.ID, studio.SessionDone, studioNow); err != nil {
		t.Fatal(err)
	}
	later := studioNow.Add(time.Hour)

	first, firstErr := repository.InterruptRunning(ctx, later)
	second, secondErr := repository.InterruptRunning(ctx, later.Add(time.Minute))

	if firstErr != nil || secondErr != nil || first != 2 || second != 0 {
		t.Fatalf("interrupted %d %v, then %d %v", first, firstErr, second, secondErr)
	}
	for id, notify := range map[int64]bool{parent.ID: true, child.ID: false} {
		row, _ := repository.Session(ctx, id)
		events, _ := repository.Events(ctx, id)
		if row.Status != studio.SessionFailed || row.Running() || !row.EndedAt.Equal(later) || len(events) != 1 || events[0].Kind != studio.EventInterrupted || events[0].Summary != "程式重啟" || events[0].Notify != notify {
			t.Errorf("session %d: %+v, events %+v", id, row, events)
		}
	}
	if events, _ := repository.Events(ctx, finished.ID); len(events) != 0 {
		t.Errorf("the ended window got events %+v", events)
	}
	if pending, _ := repository.Undelivered(ctx); len(pending) != 1 || pending[0].SessionID != parent.ID {
		t.Errorf("undelivered %+v", pending)
	}
}

// Feature: 清理
//
//	Scenario: 刪 90 天前的事件與結束超過 90 天的 session；窗口有 worker 指著時留下；沒結束的不刪
//	  Given 91 天前結束的 worker 與它的窗口、10 天前結束的窗口、執行中的窗口與它執行中的 worker、91 天前結束但 worker 只結束 10 天的窗口，各有事件
//	  When 清理 90 天前
//	  Then 91 天前的事件、worker 與窗口刪掉；其餘留著；回傳刪掉的事件與 session 數
//
// spectra-scenario: studios / Old events are removed
func Test_StudioRepository_Prune(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	studioRow := repository.mustStudio(ctx, t, "一")
	old, recent := studioNow.AddDate(0, 0, -91), studioNow.AddDate(0, 0, -10)
	oldWindow := repository.mustOpen(ctx, t, window(studioRow.ID))
	oldWorker := repository.mustOpen(ctx, t, worker(studioRow.ID, oldWindow.ID))
	for _, id := range []int64{oldWorker.ID, oldWindow.ID} {
		repository.mustEvent(ctx, t, studioRow.ID, id, old)
		if _, err := repository.SetStatus(ctx, id, studio.SessionDone, old); err != nil {
			t.Fatal(err)
		}
	}
	recentWindow := repository.mustOpen(ctx, t, window(studioRow.ID))
	repository.mustEvent(ctx, t, studioRow.ID, recentWindow.ID, recent)
	if _, err := repository.SetStatus(ctx, recentWindow.ID, studio.SessionDone, recent); err != nil {
		t.Fatal(err)
	}
	running := repository.mustOpen(ctx, t, window(studioRow.ID))
	repository.mustEvent(ctx, t, studioRow.ID, running.ID, old)
	runningWorker := repository.mustOpen(ctx, t, worker(studioRow.ID, running.ID))
	other := repository.mustStudio(ctx, t, "二")
	held := repository.mustOpen(ctx, t, window(other.ID))
	youngWorker := repository.mustOpen(ctx, t, worker(other.ID, held.ID))
	for id, at := range map[int64]time.Time{youngWorker.ID: recent, held.ID: old} {
		if _, err := repository.SetStatus(ctx, id, studio.SessionDone, at); err != nil {
			t.Fatal(err)
		}
	}

	events, sessions, err := repository.Prune(ctx, studioNow.AddDate(0, 0, -90))

	var ids []int64
	for _, studioID := range []int64{studioRow.ID, other.ID} {
		left, _ := repository.Sessions(ctx, studioID)
		for _, row := range left {
			ids = append(ids, row.ID)
		}
	}
	want := []int64{recentWindow.ID, running.ID, runningWorker.ID, held.ID, youngWorker.ID}
	if err != nil || events != 3 || sessions != 2 || !slices.Equal(ids, want) {
		t.Fatalf("pruned %d events, %d sessions, %v; left %v, want %v", events, sessions, err, ids, want)
	}
	if kept, _ := repository.Events(ctx, recentWindow.ID); len(kept) != 1 {
		t.Errorf("the recent events: %+v", kept)
	}
}

// Feature: 工作室
//
//	Scenario: 結束 session 時狀態與最後一筆事件在同一次寫入：沒結束的兩個都寫，已結束的什麼都不寫，事件不合格時 session 照舊
//	  Given 一個執行中的窗口
//	  When 用 failed 與事件結束它，再結束一次，再結束另一個窗口但事件不合格
//	  Then 第一次寫狀態與事件並回 true；第二次回 false 且沒有第二筆事件；不合格的事件回錯誤、窗口仍在執行
//
// spectra-scenario: studios / Stop a worker
func Test_StudioRepository_EndSession_WritesTheStatusAndTheEventTogether(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	row := repository.mustStudio(ctx, t, "一")
	first := repository.mustOpen(ctx, t, window(row.ID))
	event := studio.Event{StudioID: row.ID, SessionID: first.ID, Kind: studio.EventFailed, Summary: "逾時", Notify: true, CreatedAt: studioNow}

	ended, err := repository.EndSession(ctx, first.ID, studio.SessionFailed, &event, studioNow)
	again, againErr := repository.EndSession(ctx, first.ID, studio.SessionStopped, &event, studioNow)

	stored, _ := repository.Session(ctx, first.ID)
	events, _ := repository.Events(ctx, first.ID)
	if err != nil || !ended || againErr != nil || again || stored.Status != studio.SessionFailed || stored.Running() || len(events) != 1 || events[0].Kind != studio.EventFailed || !events[0].Notify {
		t.Fatalf("ended %v %v, again %v %v, session %+v, events %+v", ended, err, again, againErr, stored, events)
	}

	second := repository.mustOpen(ctx, t, window(row.ID))
	broken := studio.Event{StudioID: row.ID, SessionID: second.ID, Kind: studio.EventFailed, Summary: "", CreatedAt: studioNow}
	refused, refusedErr := repository.EndSession(ctx, second.ID, studio.SessionFailed, &broken, studioNow)
	notEnded, notEndedErr := repository.EndSession(ctx, second.ID, studio.SessionRunning, nil, studioNow)
	left, _ := repository.Session(ctx, second.ID)
	if refusedErr == nil || refused || notEndedErr == nil || notEnded || !left.Running() {
		t.Fatalf("refused %v %v, not ended %v %v, session %+v", refused, refusedErr, notEnded, notEndedErr, left)
	}
	none, noneErr := repository.EndSession(ctx, second.ID, studio.SessionDone, nil, studioNow)
	if noneErr != nil || !none {
		t.Errorf("ending without an event: %v %v", none, noneErr)
	}
}

// mustProject stores a project row and returns its id.
func (repository *StudioRepository) mustProject(ctx context.Context, t *testing.T, name string) int64 {
	t.Helper()
	if err := repository.db.WithContext(ctx).Exec(`INSERT INTO projects (name, path, description, enabled, writable) VALUES (?, ?, '', 1, 1)`, name, `C:\`+name).Error; err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := repository.db.WithContext(ctx).Raw(`SELECT id FROM projects WHERE name = ?`, name).Scan(&id).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

// Feature: 工作室
//
//	Scenario: 工作室存下 AI Provider 與專案；專案清單不重複、由小到大；沒有 Provider 的工作室 provider 是空的；不存在的專案被拒且什麼都不存
//	  Given 兩個專案
//	  When 建立帶 Provider 5 與專案（亂序、重複）的工作室、建立沒有 Provider 的工作室、建立帶不存在專案的工作室
//	  Then 讀回 Provider 5 與去重排序的專案；另一個 provider 為 nil、專案是空清單；不存在的專案回 ErrProjectNotFound 且沒有那個工作室
//
// spectra-scenario: studios / Adding a writable project allows commands
func Test_StudioRepository_CreateStudio_KeepsTheProviderAndTheProjects(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	first, second := repository.mustProject(ctx, t, "a"), repository.mustProject(ctx, t, "b")

	created, err := repository.CreateStudio(ctx, studio.Draft{Name: "整理", ProviderID: 5, ProjectIDs: []int64{second, first, second}}, studioNow)
	bare, bareErr := repository.CreateStudio(ctx, studio.Draft{Name: "空的"}, studioNow)
	_, missing := repository.CreateStudio(ctx, studio.Draft{Name: "壞的", ProviderID: 5, ProjectIDs: []int64{first, 999}}, studioNow)

	read, _ := repository.Studio(ctx, created.ID)
	readBare, _ := repository.Studio(ctx, bare.ID)
	all, _ := repository.Studios(ctx)
	if err != nil || bareErr != nil || created.ProviderID == nil || *created.ProviderID != 5 || !slices.Equal(created.ProjectIDs, []int64{first, second}) ||
		read.ProviderID == nil || *read.ProviderID != 5 || !slices.Equal(read.ProjectIDs, []int64{first, second}) {
		t.Fatalf("created %+v %v, read %+v", created, err, read)
	}
	if readBare.ProviderID != nil || readBare.ProjectIDs == nil || len(readBare.ProjectIDs) != 0 {
		t.Errorf("a studio with none: %+v", readBare)
	}
	if !errors.Is(missing, studio.ErrProjectNotFound) || len(all) != 2 || !slices.Equal(all[0].ProjectIDs, []int64{first, second}) || len(all[1].ProjectIDs) != 0 {
		t.Errorf("missing project %v, studios %+v", missing, all)
	}
}

// Feature: 工作室
//
//	Scenario: 編輯換掉用途、Provider、窗口模型、強度與整份專案清單，名稱不變；不存在的工作室與專案被拒且原樣保留
//	  Given 一個帶 Provider 與專案的工作室
//	  When 編輯成另一個 Provider 與另一個專案、改成沒有 Provider 與專案、編輯不存在的工作室、編輯成不存在的專案、用途超過 200 字
//	  Then 每次讀回的是新值；後三者回 ErrNotFound、ErrProjectNotFound、ErrPurpose，工作室仍是上一次成功的樣子
//
// spectra-scenario: studios / Adding a writable project allows commands
func Test_StudioRepository_UpdateStudio_ReplacesTheEditableFields(t *testing.T) {
	ctx, repository := newStudioRepository(t)
	first, second := repository.mustProject(ctx, t, "a"), repository.mustProject(ctx, t, "b")
	created, err := repository.CreateStudio(ctx, studio.Draft{Name: "整理", Purpose: "舊用途", ProviderID: 1, WindowModel: "opus", ProjectIDs: []int64{first}}, studioNow)
	if err != nil {
		t.Fatal(err)
	}
	later := studioNow.Add(time.Hour)

	changed, err := repository.UpdateStudio(ctx, created.ID, studio.Edit{Purpose: " 新用途 ", ProviderID: 5, WindowModel: "sonnet", WindowEffort: "high", ProjectIDs: []int64{second}}, later)
	cleared, clearedErr := repository.UpdateStudio(ctx, created.ID, studio.Edit{}, later)
	changedAgain, _ := repository.UpdateStudio(ctx, created.ID, studio.Edit{Purpose: "又一次", ProviderID: 5, ProjectIDs: []int64{first, second}}, later)
	_, notFound := repository.UpdateStudio(ctx, 99, studio.Edit{ProviderID: 5}, later)
	_, noProject := repository.UpdateStudio(ctx, created.ID, studio.Edit{Purpose: "不該存", ProviderID: 5, ProjectIDs: []int64{999}}, later)
	_, longPurpose := repository.UpdateStudio(ctx, created.ID, studio.Edit{Purpose: strings.Repeat("用", 201)}, later)

	if err != nil || changed.Name != "整理" || changed.Purpose != "新用途" || *changed.ProviderID != 5 || changed.WindowModel != "sonnet" || changed.WindowEffort != "high" ||
		!slices.Equal(changed.ProjectIDs, []int64{second}) || !changed.UpdatedAt.Equal(later) || !changed.CreatedAt.Equal(studioNow) {
		t.Fatalf("changed %+v, %v", changed, err)
	}
	if clearedErr != nil || cleared.ProviderID != nil || len(cleared.ProjectIDs) != 0 || cleared.WindowModel != "" {
		t.Errorf("cleared %+v, %v", cleared, clearedErr)
	}
	kept, _ := repository.Studio(ctx, created.ID)
	if !errors.Is(notFound, studio.ErrNotFound) || !errors.Is(noProject, studio.ErrProjectNotFound) || !errors.Is(longPurpose, studio.ErrPurpose) ||
		kept.Purpose != changedAgain.Purpose || !slices.Equal(kept.ProjectIDs, []int64{first, second}) {
		t.Errorf("not found %v, no project %v, long purpose %v, kept %+v", notFound, noProject, longPurpose, kept)
	}
}

// mustEvent stores a progress event at the time.
func (repository *StudioRepository) mustEvent(ctx context.Context, t *testing.T, studioID, sessionID int64, at time.Time) {
	t.Helper()
	if _, err := repository.AppendEvent(ctx, studio.Event{StudioID: studioID, SessionID: sessionID, Kind: studio.EventProgress, Summary: "x", CreatedAt: at}); err != nil {
		t.Fatal(err)
	}
}
