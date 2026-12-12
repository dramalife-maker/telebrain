package heartbeat_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	domain "telebrain/domain/heartbeat"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/todo"

	"pkg/taipei"
)

// storeFake keeps notices and deliveries in memory.
type storeFake struct {
	notices    []domain.Notice
	deliveries []time.Time
	pruned     []time.Time
}

func (store *storeFake) Notices(context.Context) ([]domain.Notice, error) {
	return append([]domain.Notice(nil), store.notices...), nil
}

func (store *storeFake) CountDelivered(_ context.Context, day time.Time) (int, error) {
	count := 0
	for _, at := range store.deliveries {
		if taipei.In(at).Format("2006-01-02") == taipei.In(day).Format("2006-01-02") {
			count++
		}
	}
	return count, nil
}

func (store *storeFake) RecordDelivery(ctx context.Context, findings []domain.Finding, at time.Time) error {
	store.deliveries = append(store.deliveries, at)
	return store.RecordNotices(ctx, findings, at)
}

func (store *storeFake) RecordNotices(_ context.Context, findings []domain.Finding, at time.Time) error {
	for _, finding := range findings {
		replaced := false
		for index, notice := range store.notices {
			if notice.Subject == finding.Subject && notice.Kind == finding.Kind {
				store.notices[index].NotifiedAt, replaced = at, true
			}
		}
		if !replaced {
			store.notices = append(store.notices, domain.Notice{Subject: finding.Subject, Kind: finding.Kind, NotifiedAt: at})
		}
	}
	return nil
}

func (store *storeFake) Prune(_ context.Context, before time.Time) error {
	store.pruned = append(store.pruned, before)
	return nil
}

func (store *storeFake) has(subject string, kind domain.Kind) bool {
	for _, notice := range store.notices {
		if notice.Subject == subject && notice.Kind == kind {
			return true
		}
	}
	return false
}

type sourceFake struct {
	snapshot domain.Snapshot
	err      error
}

func (source *sourceFake) Snapshot(context.Context, time.Time) (domain.Snapshot, error) {
	return source.snapshot, source.err
}

type presetFixture struct {
	*fixture
	store  *storeFake
	source *sourceFake
	config settingsdomain.HeartbeatConfig
}

// newPresetFixture has the due and inbox checks on and the briefing off, the clock at 2026-11-22 15:30 Taiwan time and no checklist file.
func newPresetFixture(t *testing.T) *presetFixture {
	t.Helper()
	f := &presetFixture{fixture: newFixture(t), store: &storeFake{}, source: &sourceFake{}}
	f.now = time.Date(2026, 11, 22, 15, 30, 0, 0, taipei.Location)
	f.heartbeat.Notices, f.heartbeat.Source = f.store, f.source
	f.config = f.settings.Result.Config.Heartbeat
	f.config.CheckDue, f.config.CheckInbox, f.config.CheckBriefing = true, true, false
	return f
}

func (f *presetFixture) tick(t *testing.T, at time.Time) (domain.TickOutcome, domain.Outcome) {
	t.Helper()
	f.now = at
	return f.heartbeat.Tick(t.Context(), f.config, at)
}

func (f *presetFixture) dueIn(id int64, title string, within time.Duration) {
	due := f.now.Add(within)
	f.source.snapshot.Todos = append(f.source.snapshot.Todos, domain.TodoItem{ID: id, Title: title, Status: todo.StatusOpen, DueDate: due.Format("2006-01-02"), DueAt: &due, UpdatedAt: f.now.Add(-time.Hour)})
}

func (f *presetFixture) staleAdvice(id int64, chat string) {
	f.source.snapshot.Advice = append(f.source.snapshot.Advice, domain.AdviceItem{ID: id, ChatTitle: chat, Kind: "action", SentAt: f.now.Add(-5 * time.Hour)})
}

// Feature: 心跳預設檢查的 tick
//
//	Scenario: 沒有 HEARTBEAT.md 而且預設檢查沒有新發現時，不呼叫 agent
//	  Given 檢查開啟、資料裡沒有任何要提的事、沒有清單檔
//	  When tick
//	  Then 結果是 EmptyChecklist，執行器沒被呼叫
//
// spectra-scenario: heartbeat / Missing file and no preset findings skip the tick
func Test_Tick_MissingFileAndNoFindingsSkips(t *testing.T) {
	f := newPresetFixture(t)

	tick, _ := f.tick(t, f.now)

	if tick != domain.EmptyChecklist || len(f.runner.prompts) != 0 {
		t.Fatalf("tick %v, runner called %d times", tick, len(f.runner.prompts))
	}
}

// Feature: 心跳預設檢查的 tick
//
//	Scenario: 沒有 HEARTBEAT.md 但有預設發現時，照樣跑一輪，prompt 只有事實與語氣要求
//	  Given 一個 90 分鐘後到期的待辦、沒有清單檔
//	  When tick
//	  Then 結果是 Ran，執行器被呼叫一次，prompt 含該待辦的事實與語氣要求，不含清單說明
//
// spectra-scenario: heartbeat / Missing file with a preset finding still runs
func Test_Tick_PresetFindingRunsWithoutAChecklist(t *testing.T) {
	f := newPresetFixture(t)
	f.dueIn(42, "備 release note", 90*time.Minute)

	tick, _ := f.tick(t, f.now)

	if tick != domain.Ran || len(f.runner.prompts) != 1 {
		t.Fatalf("tick %v, prompts %q", tick, f.runner.prompts)
	}
	prompt := f.runner.prompts[0]
	if !strings.HasPrefix(prompt, "[heartbeat] ") || !strings.Contains(prompt, "備 release note") || !strings.Contains(prompt, domain.ToneInstruction) || strings.Contains(prompt, "HEARTBEAT.md 清單") {
		t.Fatalf("prompt:\n%s", prompt)
	}
}

// Feature: 心跳預設檢查的 tick
//
//	Scenario: 清單有內容時，全文帶進 prompt，與預設事實一起
//	  Given 清單「- check the deploy status」與一個快到期的待辦
//	  When tick
//	  Then prompt 同時含清單項目與待辦事實
//
// spectra-scenario: heartbeat / File with content is embedded in the prompt
func Test_Tick_ChecklistIsEmbeddedWithTheFacts(t *testing.T) {
	f := newPresetFixture(t)
	f.writeChecklist(t, "# Heartbeat\n- check the deploy status\n")
	f.dueIn(42, "備 release note", time.Hour)

	f.tick(t, f.now)

	if len(f.runner.prompts) != 1 || !strings.Contains(f.runner.prompts[0], "- check the deploy status") || !strings.Contains(f.runner.prompts[0], "備 release note") {
		t.Fatalf("prompts %q", f.runner.prompts)
	}
}

// Feature: 心跳預設檢查的 tick
//
//	Scenario: 同一件事提過（Delivered）之後，之後的 tick 不再提；升級成逾期時會提
//	  Given 17:00 到期的待辦，15:30 的 tick 送出了訊息
//	  When 16:00、16:30 tick，再 17:30 tick（待辦仍未完成）
//	  Then 16:00、16:30 不呼叫執行器；17:30 呼叫一次，prompt 說已逾期；兩個狀態各有一筆 notice
//
// spectra-scenario: heartbeat / Same finding is not repeated
// spectra-scenario: heartbeat / Escalation is reported
func Test_Tick_ReportsEachStateOnce(t *testing.T) {
	f := newPresetFixture(t)
	due := f.now.Add(90 * time.Minute)
	f.source.snapshot.Todos = []domain.TodoItem{{ID: 7, Title: "備 release note", Status: todo.StatusOpen, DueDate: due.Format("2006-01-02"), DueAt: &due, UpdatedAt: f.now}}
	f.runner.outcome = domain.Delivered

	f.tick(t, f.now)
	first := len(f.runner.prompts)
	f.tick(t, f.now.Add(30*time.Minute))
	f.tick(t, f.now.Add(30*time.Minute))
	repeated := len(f.runner.prompts)
	f.tick(t, due.Add(30*time.Minute))

	if first != 1 || repeated != 1 || len(f.runner.prompts) != 2 || !strings.Contains(f.runner.prompts[1], "原定") || !strings.Contains(f.runner.prompts[1], "還沒完成") {
		t.Fatalf("calls after the first %d, after the repeats %d, prompts %q", first, repeated, f.runner.prompts)
	}
	if !f.store.has("todo:7", domain.DueSoon) || !f.store.has("todo:7", domain.Overdue) {
		t.Fatalf("notices %+v", f.store.notices)
	}
}

// Feature: 心跳預設檢查的 tick
//
//	Scenario: 積壓的建議隔天的第一個 tick 再提一次，同一天之後不再提
//	  Given 昨天提過一張積壓的建議，今天仍未處理
//	  When 今天 09:00 與 10:00 tick
//	  Then 09:00 呼叫執行器一次，10:00 沒有再呼叫
//
// spectra-scenario: heartbeat / Stale Advice reminded once next day
func Test_Tick_StaleAdviceIsRemindedOncePerDay(t *testing.T) {
	f := newPresetFixture(t)
	f.staleAdvice(215, "業務群")
	f.runner.outcome = domain.Delivered
	f.tick(t, f.now)
	f.runner.prompts = nil

	f.tick(t, time.Date(2026, 11, 23, 9, 0, 0, 0, taipei.Location))
	morning := len(f.runner.prompts)
	f.tick(t, time.Date(2026, 11, 23, 10, 0, 0, 0, taipei.Location))

	if morning != 1 || len(f.runner.prompts) != 1 || !strings.Contains(f.runner.prompts[0], "A-215") {
		t.Fatalf("morning calls %d, prompts %q", morning, f.runner.prompts)
	}
}

// Feature: 心跳預設檢查的 tick
//
//	Scenario: 同一個 tick 的多個發現合成一輪，送出後全部記為已提
//	  Given 一個快到期的待辦與一張積壓的建議
//	  When tick，執行器回 Delivered
//	  Then 只呼叫一次，prompt 有兩個事實與語氣要求；兩個發現都有 notice，也記了一則訊息
//
// spectra-scenario: heartbeat / Two findings make one message
func Test_Tick_TwoFindingsMakeOneTurn(t *testing.T) {
	f := newPresetFixture(t)
	f.dueIn(42, "備 release note", time.Hour)
	f.staleAdvice(215, "業務群")
	f.runner.outcome = domain.Delivered

	_, turn := f.tick(t, f.now)

	if turn != domain.Delivered || len(f.runner.prompts) != 1 || !strings.Contains(f.runner.prompts[0], "備 release note") || !strings.Contains(f.runner.prompts[0], "A-215") || !strings.Contains(f.runner.prompts[0], domain.ToneInstruction) {
		t.Fatalf("turn %v, prompts %q", turn, f.runner.prompts)
	}
	if !f.store.has("todo:42", domain.DueSoon) || !f.store.has("advice:215", domain.InboxStale) || len(f.store.deliveries) != 1 {
		t.Fatalf("notices %+v, deliveries %v", f.store.notices, f.store.deliveries)
	}
}

// Feature: 心跳預設檢查的 tick
//
//	Scenario: 一天已送出 20 則就不再開心跳回合，發現留著不記
//	  Given 今天已有 20 則送出紀錄與一個快到期的待辦
//	  When tick
//	  Then 結果是 DailyCapReached，執行器沒被呼叫，沒有 notice；隔天同樣的發現照常跑
//
// spectra-scenario: heartbeat / Daily cap stops turns
func Test_Tick_DailyCapStopsTurns(t *testing.T) {
	f := newPresetFixture(t)
	f.dueIn(42, "備 release note", time.Hour)
	for range domain.DailyCap {
		f.store.deliveries = append(f.store.deliveries, f.now.Add(-time.Hour))
	}

	tick, _ := f.tick(t, f.now)
	capped := len(f.runner.prompts)
	nextDay, _ := f.tick(t, f.now.Add(24*time.Hour))

	if tick != domain.DailyCapReached || capped != 0 || len(f.store.notices) != 0 || nextDay != domain.Ran || len(f.runner.prompts) != 1 {
		t.Fatalf("tick %v, calls %d, notices %+v, next day %v", tick, capped, f.store.notices, nextDay)
	}
}

// Feature: 心跳預設檢查的 tick
//
//	Scenario: 回合沒有送出訊息（Silent、Failed、Busy）時不寫任何紀錄，下一個 tick 再試
//	  Given 一個快到期的待辦
//	  When 執行器依序回 Silent、Failed、Busy、Delivered 各 tick 一次
//	  Then 前三次之後沒有 notice 與送出紀錄；每次都呼叫執行器；Delivered 之後才有一筆 notice 與一則送出紀錄
//
// spectra-scenario: heartbeat / Heartbeat reports each finding once per state
func Test_Tick_OnlyADeliveredTurnIsRecorded(t *testing.T) {
	f := newPresetFixture(t)
	f.dueIn(42, "備 release note", time.Hour)

	for _, outcome := range []domain.Outcome{domain.Silent, domain.Failed, domain.Busy} {
		f.runner.outcome = outcome
		f.tick(t, f.now)
	}
	recordedBefore := len(f.store.notices) + len(f.store.deliveries)
	f.runner.outcome = domain.Delivered
	f.tick(t, f.now)

	if recordedBefore != 0 || len(f.runner.prompts) != 4 || len(f.store.notices) != 1 || len(f.store.deliveries) != 1 {
		t.Fatalf("recorded before %d, calls %d, notices %+v, deliveries %v", recordedBefore, len(f.runner.prompts), f.store.notices, f.store.deliveries)
	}
}

// Feature: 心跳預設檢查的 tick
//
//	Scenario: 一則最多列 10 件，沒列到的下個 tick 再提
//	  Given 12 張積壓的建議
//	  When 連續兩個 tick，執行器回 Delivered
//	  Then 第一次的 prompt 列 10 件並寫 10 筆 notice；第二次只列剩下 2 件
//
// spectra-scenario: heartbeat / Heartbeat merges findings and caps daily messages
func Test_Tick_ListsAtMostTenFindingsPerMessage(t *testing.T) {
	f := newPresetFixture(t)
	for id := int64(1); id <= 12; id++ {
		f.staleAdvice(id, fmt.Sprintf("群%d", id))
	}
	f.runner.outcome = domain.Delivered

	f.tick(t, f.now)
	afterFirst := len(f.store.notices)
	f.tick(t, f.now.Add(30*time.Minute))

	if afterFirst != 10 || len(f.store.notices) != 12 || len(f.runner.prompts) != 2 || strings.Count(f.runner.prompts[0], "\n- ") != 10 || strings.Count(f.runner.prompts[1], "\n- ") != 2 {
		t.Fatalf("notices after the first %d, then %d, prompts:\n%s", afterFirst, len(f.store.notices), strings.Join(f.runner.prompts, "\n=====\n"))
	}
}

// Feature: 心跳預設檢查的 tick
//
//	Scenario: 檢查關閉時不讀資料也不產生發現；資料讀不到時退回只看清單
//	  Given 資料裡有快到期的待辦；一次檢查全關，一次資料來源回錯誤並有清單
//	  When tick
//	  Then 檢查全關時結果是 EmptyChecklist；資料來源出錯時照清單跑一輪
func Test_Tick_ChecksOffOrUnreadableDataFallBackToTheChecklist(t *testing.T) {
	f := newPresetFixture(t)
	f.dueIn(42, "備 release note", time.Hour)
	f.config.CheckDue, f.config.CheckInbox = false, false

	off, _ := f.tick(t, f.now)
	f.config.CheckDue = true
	f.source.err = errors.New("database is locked")
	f.writeChecklist(t, "- check the deploy status\n")
	broken, _ := f.tick(t, f.now)

	if off != domain.EmptyChecklist || broken != domain.Ran || len(f.runner.prompts) != 1 || strings.Contains(f.runner.prompts[0], "備 release note") {
		t.Fatalf("off %v, broken %v, prompts %q", off, broken, f.runner.prompts)
	}
}

// Feature: 心跳預設檢查的 tick
//
//	Scenario: 每天第一次 tick 清理 30 天前的紀錄，同一天只清一次
//	  Given 預設檢查已接上
//	  When 同一天兩次 tick，再隔天 tick
//	  Then 清理各做一次（共兩次），截止時間是當時往前 30 天
func Test_Tick_PrunesOncePerDay(t *testing.T) {
	f := newPresetFixture(t)

	start := f.now
	f.tick(t, start)
	f.tick(t, start.Add(time.Hour))
	f.tick(t, start.Add(24*time.Hour))

	want := []time.Time{start.AddDate(0, 0, -30), start.Add(24*time.Hour).AddDate(0, 0, -30)}
	if len(f.store.pruned) != 2 || !f.store.pruned[0].Equal(want[0]) || !f.store.pruned[1].Equal(want[1]) {
		t.Fatalf("pruned %v, want %v", f.store.pruned, want)
	}
}

// Feature: 心跳每日簡報的 tick
//
//	Scenario: 只開簡報時，08:00 後第一個 tick 送簡報；送出後同一天不再送，隔天再送
//	  Given 只開 check_briefing、一個明天到期的待辦、沒有清單檔，執行器回 Delivered
//	  When 07:30、08:30、09:00 tick，再隔天 08:30 tick
//	  Then 07:30 不呼叫；08:30 呼叫一次，prompt 是簡報；09:00 不再呼叫；隔天 08:30 再呼叫一次
//
// spectra-scenario: heartbeat / Briefing once a day
func Test_Tick_BriefingIsSentOnceADay(t *testing.T) {
	f := newPresetFixture(t)
	f.config.CheckDue, f.config.CheckInbox, f.config.CheckBriefing = false, false, true
	f.runner.outcome = domain.Delivered
	morning := time.Date(2026, 11, 22, 7, 30, 0, 0, taipei.Location)
	f.now = morning
	f.dueIn(42, "備 release note", 26*time.Hour)

	f.tick(t, morning)
	early := len(f.runner.prompts)
	f.tick(t, morning.Add(time.Hour))
	f.tick(t, morning.Add(90*time.Minute))
	sameDay := len(f.runner.prompts)
	f.tick(t, morning.Add(25*time.Hour))

	if early != 0 || sameDay != 1 || len(f.runner.prompts) != 2 {
		t.Fatalf("before eight %d, same day %d, all %d", early, sameDay, len(f.runner.prompts))
	}
	if !strings.HasPrefix(f.runner.prompts[0], "[heartbeat] 這是每日簡報") || !strings.Contains(f.runner.prompts[0], "T-42「備 release note」") {
		t.Fatalf("prompt:\n%s", f.runner.prompts[0])
	}
	if !f.store.has("briefing:2026-11-22", domain.Briefing) || !f.store.has("briefing:2026-11-23", domain.Briefing) {
		t.Fatalf("notices %+v", f.store.notices)
	}
}

// Feature: 心跳每日簡報的 tick
//
//	Scenario: 簡報送出後，簡報列出的逾期待辦當天不再單獨提；只提一次的 due_soon 與 due_today 下一輪照常單獨提醒
//	  Given 開 check_due 與 check_briefing、一個昨天到期的待辦、一個今天到期的待辦、一個 90 分鐘後到期的待辦，執行器回 Delivered
//	  When 08:30、09:00、09:30 tick
//	  Then 08:30 送簡報；09:00 送一般提醒，有 due_soon 與 due_today 那兩件、沒有逾期那件；09:30 不呼叫
//
// spectra-scenario: heartbeat / Briefing records only what its facts list
func Test_Tick_BriefingCoversWhatItLists(t *testing.T) {
	f := newPresetFixture(t)
	f.config.CheckBriefing = true
	f.runner.outcome = domain.Delivered
	f.now = time.Date(2026, 11, 22, 8, 30, 0, 0, taipei.Location)
	f.dueIn(42, "備 release note", 90*time.Minute)
	f.source.snapshot.Todos = append(f.source.snapshot.Todos,
		domain.TodoItem{ID: 7, Title: "交 Q4 預算", Status: todo.StatusOpen, DueDate: "2026-11-21", UpdatedAt: f.now.Add(-time.Hour)},
		domain.TodoItem{ID: 8, Title: "簽合約", Status: todo.StatusOpen, DueDate: "2026-11-22", UpdatedAt: f.now.Add(-time.Hour)})

	f.tick(t, f.now)
	f.tick(t, f.now.Add(30*time.Minute))
	f.tick(t, f.now.Add(time.Hour))

	if len(f.runner.prompts) != 2 || !f.runner.briefings[0] || f.runner.briefings[1] || !strings.Contains(f.runner.prompts[0], "簽合約") {
		t.Fatalf("prompts %q", f.runner.prompts)
	}
	if !strings.Contains(f.runner.prompts[1], "備 release note") || !strings.Contains(f.runner.prompts[1], "簽合約") || strings.Contains(f.runner.prompts[1], "交 Q4 預算") {
		t.Fatalf("second prompt:\n%s", f.runner.prompts[1])
	}
}

// Feature: 心跳每日簡報的 tick
//
//	Scenario: 簡報跑了但沒送出（靜默或失敗）時，當天不再重做簡報，下一輪照常送一般提醒，沒送出的那輪不算進每日則數
//	  Given 開 check_due 與 check_briefing、一個 90 分鐘後到期的待辦；08:30 執行器回靜默（或失敗），之後回 Delivered
//	  When 08:30、09:00、09:30 tick
//	  Then 08:30 是簡報；09:00 是一般提醒並送出；09:30 不呼叫；簡報記為當天已試過；送出紀錄只有一筆
//
// spectra-scenario: heartbeat / Briefing is tried once a day
func Test_Tick_BriefingThatWasNotSentIsNotRetried(t *testing.T) {
	for _, first := range []domain.Outcome{domain.Silent, domain.Failed} {
		f := newPresetFixture(t)
		f.config.CheckBriefing = true
		f.now = time.Date(2026, 11, 22, 8, 30, 0, 0, taipei.Location)
		f.dueIn(42, "備 release note", 90*time.Minute)

		f.runner.outcome = first
		f.tick(t, f.now)
		f.runner.outcome = domain.Delivered
		f.tick(t, f.now.Add(30*time.Minute))
		f.tick(t, f.now.Add(time.Hour))

		if len(f.runner.prompts) != 2 || !f.runner.briefings[0] || f.runner.briefings[1] || !strings.Contains(f.runner.prompts[1], "備 release note") {
			t.Fatalf("first outcome %v, prompts %q", first, f.runner.prompts)
		}
		if !f.store.has("briefing:2026-11-22", domain.Briefing) || !f.store.has("todo:42", domain.DueSoon) || len(f.store.deliveries) != 1 {
			t.Fatalf("first outcome %v, notices %+v, deliveries %d", first, f.store.notices, len(f.store.deliveries))
		}
	}
}

// Feature: 心跳每日簡報的 tick
//
//	Scenario: 上一次心跳還在跑而沒開始的簡報，下一輪再做
//	  Given 只開 check_briefing、一個明天到期的待辦；08:30 執行器回 Busy，之後回 Delivered
//	  When 08:30、09:00 tick
//	  Then 兩次都是簡報 prompt；簡報只在 09:00 後記錄
//
// spectra-scenario: heartbeat / Briefing is tried once a day
func Test_Tick_BriefingThatDidNotStartIsTriedAgain(t *testing.T) {
	f := newPresetFixture(t)
	f.config.CheckDue, f.config.CheckInbox, f.config.CheckBriefing = false, false, true
	f.now = time.Date(2026, 11, 22, 8, 30, 0, 0, taipei.Location)
	f.dueIn(42, "備 release note", 26*time.Hour)

	f.runner.outcome = domain.Busy
	f.tick(t, f.now)
	recordedWhileBusy := f.store.has("briefing:2026-11-22", domain.Briefing)
	f.runner.outcome = domain.Delivered
	f.tick(t, f.now.Add(30*time.Minute))

	if recordedWhileBusy || len(f.runner.prompts) != 2 || !f.runner.briefings[1] || !f.store.has("briefing:2026-11-22", domain.Briefing) {
		t.Fatalf("recorded while busy %v, prompts %d", recordedWhileBusy, len(f.runner.prompts))
	}
}

// Feature: 心跳每日簡報的 tick
//
//	Scenario: 活躍時段外或當天已達則數上限時不送簡報
//	  Given 只開 check_briefing、一個明天到期的待辦；時段 09:00-21:00；當天已送 20 則
//	  When 08:30 tick（時段外）；10:00 tick（達上限）
//	  Then 都不呼叫執行器，結果分別是 OutsideActiveHours 與 DailyCapReached
//
// spectra-scenario: heartbeat / Briefing once a day
func Test_Tick_BriefingKeepsTheHoursAndTheCap(t *testing.T) {
	f := newPresetFixture(t)
	f.config.CheckDue, f.config.CheckInbox, f.config.CheckBriefing = false, false, true
	f.config.ActiveHours = activeHours("09:00-21:00")
	f.now = time.Date(2026, 11, 22, 8, 30, 0, 0, taipei.Location)
	f.dueIn(42, "備 release note", 26*time.Hour)

	outside, _ := f.tick(t, f.now)
	for range domain.DailyCap {
		f.store.deliveries = append(f.store.deliveries, f.now)
	}
	capped, _ := f.tick(t, f.now.Add(90*time.Minute))

	if outside != domain.OutsideActiveHours || capped != domain.DailyCapReached || len(f.runner.prompts) != 0 {
		t.Fatalf("outside %v, capped %v, prompts %d", outside, capped, len(f.runner.prompts))
	}
}

// Feature: 心跳每日簡報的 tick
//
//	Scenario: 簡報文字送出、附件沒送出時算送出：記下簡報與它列出的發現，也算進當天則數
//	  Given 開 check_due 與 check_briefing、一個昨天到期的待辦，執行器回 PartlyDelivered
//	  When 08:30 tick
//	  Then 這輪是簡報；簡報與逾期那件記為已提；當天送出紀錄一筆
//
// spectra-scenario: heartbeat / Briefing whose files failed counts as sent
func Test_Tick_BriefingWhoseFilesFailedCountsAsSent(t *testing.T) {
	f := newPresetFixture(t)
	f.config.CheckBriefing = true
	f.runner.outcome = domain.PartlyDelivered
	f.now = time.Date(2026, 11, 22, 8, 30, 0, 0, taipei.Location)
	f.source.snapshot.Todos = append(f.source.snapshot.Todos, domain.TodoItem{ID: 7, Title: "交 Q4 預算", Status: todo.StatusOpen, DueDate: "2026-11-21", UpdatedAt: f.now.Add(-time.Hour)})

	f.tick(t, f.now)

	delivered, _ := f.store.CountDelivered(t.Context(), f.now)
	if len(f.runner.briefings) != 1 || !f.runner.briefings[0] || !f.store.has("briefing:2026-11-22", domain.Briefing) || !f.store.has("todo:7", domain.Overdue) || delivered != 1 {
		t.Fatalf("briefings %v, notices %+v, delivered %d", f.runner.briefings, f.store.notices, delivered)
	}
}

// Feature: 心跳每日簡報的 tick
//
//	Scenario: 簡報沒送出時，它列出的逾期待辦與積壓建議留給下一輪，以一般提醒送出
//	  Given 開 check_due、check_inbox 與 check_briefing、一個昨天到期的待辦、一則積壓建議；08:00 執行器回靜默
//	  When 08:00、08:30 tick
//	  Then 08:30 是一般提醒，兩件都在；兩件都記為已提醒
//
// spectra-scenario: heartbeat / Unsent briefing leaves the listed findings for the next tick
func Test_Tick_AnUnsentBriefingLeavesItsFindingsForTheNextTick(t *testing.T) {
	f := newPresetFixture(t)
	f.config.CheckBriefing = true
	f.now = time.Date(2026, 11, 22, 8, 0, 0, 0, taipei.Location)
	f.source.snapshot.Todos = []domain.TodoItem{{ID: 7, Title: "交 Q4 預算", Status: todo.StatusOpen, DueDate: "2026-11-21", UpdatedAt: f.now.Add(-time.Hour)}}
	f.staleAdvice(9, "業務群")

	f.runner.outcome = domain.Silent
	f.tick(t, f.now)
	f.runner.outcome = domain.Delivered
	f.tick(t, f.now.Add(30*time.Minute))

	if len(f.runner.prompts) != 2 || !f.runner.briefings[0] || f.runner.briefings[1] || !strings.Contains(f.runner.prompts[1], "交 Q4 預算") || !strings.Contains(f.runner.prompts[1], "A-9") {
		t.Fatalf("prompts %q", f.runner.prompts)
	}
	if !f.store.has("todo:7", domain.Overdue) || !f.store.has("advice:9", domain.InboxStale) || len(f.store.deliveries) != 1 {
		t.Fatalf("notices %+v, deliveries %d", f.store.notices, len(f.store.deliveries))
	}
}
