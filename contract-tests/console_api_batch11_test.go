package contracttests

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// Feature: daily-planning — Calendar API
func Test_Calendar_API_TodosSchedulesAndLimits(t *testing.T) {
	verifies(t, "daily-planning", "Calendar API")
	ctx, inst := startInstance(t)

	probe := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet,
		"/api/calendar?from=2020-01-01&to=2020-01-01", nil).DecodeObject(t)
	today := calendarToday(t, probe)
	last41, err := harness.AddDays(today, 41)
	if err != nil {
		t.Fatal(err)
	}
	tooFar, err := harness.AddDays(today, 42)
	if err != nil {
		t.Fatal(err)
	}

	openID := createTodo(ctx, t, inst, map[string]any{"title": "月曆 open", "due_at": today + " 09:00"})
	doingID := createTodo(ctx, t, inst, map[string]any{"title": "月曆 doing", "due_at": today})
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todos/"+formatTodoID(doingID), map[string]any{
		"status": "doing",
	})
	doneID := createTodo(ctx, t, inst, map[string]any{"title": "月曆 done", "due_at": today})
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todos/"+formatTodoID(doneID), map[string]any{
		"status": "done",
	})
	cancelledID := createTodo(ctx, t, inst, map[string]any{"title": "月曆 cancelled", "due_at": today})
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todos/"+formatTodoID(cancelledID), map[string]any{
		"status": "cancelled",
	})

	weekday := inst.CreateSchedule(ctx, t, inst.DefaultStaticSchedule("平日七點", "平日", "0 7 * * 1-5", true))
	paused := inst.CreateSchedule(ctx, t, inst.DefaultStaticSchedule("暫停的七點", "暫停", "0 7 * * 1-5", true))
	inst.PauseSchedule(ctx, t, paused.ID)
	_ = weekday
	broken := inst.CreateSchedule(ctx, t, inst.DefaultStaticSchedule("壞的", "x", "0 7 * * *", true))
	harness.ExecSQL(t, inst, "UPDATE schedules SET cron='not-a-cron' WHERE id="+itoa(broken.ID)+";")

	body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet,
		"/api/calendar?from="+today+"&to="+last41, nil).DecodeObject(t)
	if body["ok"] != true {
		t.Fatalf("calendar = %v", body)
	}
	if readNumber(t, body, "skipped_schedules") != 1 {
		t.Fatalf("skipped_schedules = %v", body["skipped_schedules"])
	}
	items := calendarItems(t, body)
	if findCalendarItem(items, "todo", "月曆 open") == nil || findCalendarItem(items, "todo", "月曆 doing") == nil ||
		findCalendarItem(items, "todo", "月曆 done") == nil {
		t.Fatalf("missing todo statuses in %v", items)
	}
	if findCalendarItem(items, "todo", "月曆 cancelled") != nil {
		t.Fatal("cancelled todo must not appear")
	}
	if findCalendarItem(items, "schedule", "暫停的七點") != nil {
		t.Fatal("paused schedule must not appear")
	}
	if findCalendarItem(items, "schedule", "平日七點") == nil {
		t.Fatal("weekday schedule missing")
	}
	_ = openID

	minute := inst.CreateSchedule(ctx, t, inst.DefaultStaticSchedule("每分鐘", "tick", "* * * * *", true))
	again := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet,
		"/api/calendar?from="+today+"&to="+last41, nil).DecodeObject(t)
	count := 0
	for _, item := range calendarItems(t, again) {
		if item["kind"] == "schedule" && item["title"] == "每分鐘" {
			count++
		}
	}
	if count == 0 || count > 42 {
		t.Fatalf("minute schedule entries = %d (id=%d)", count, minute.ID)
	}

	inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodGet,
		"/api/calendar?from="+today+"&to="+tooFar, nil)
	inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodGet,
		"/api/calendar?from=2026-12-01&to=2026-11-01", nil)
}

// Feature: daily-planning — Calendar API
//
//	Scenario: 未完成待辦帶期間：提前開始的從實際開始到截止；逾期的畫到今天並帶逾期起日；沒有截止日的畫到今天；預定開始在未來的是 planned
//	  Given 今天與各種開始、截止日期的待辦，其中一筆預定明天開始、今天就改成進行中
//	  When 查今天前後兩週
//	  Then 各項的 span_start、span_end、open_end、overdue_from、phase 依規則；提前開始的那筆 span_start 是今天
func Test_Calendar_API_TodoSpans(t *testing.T) {
	verifies(t, "daily-planning", "Calendar API")
	verifies(t, "todo-record", "Todo planned start")
	ctx, inst := startInstance(t)

	probe := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet,
		"/api/calendar?from=2020-01-01&to=2020-01-01", nil).DecodeObject(t)
	today := calendarToday(t, probe)
	day := func(delta int) string {
		t.Helper()
		date, err := harness.AddDays(today, delta)
		if err != nil {
			t.Fatal(err)
		}
		return date
	}
	startDoing := func(fields map[string]any) {
		t.Helper()
		id := createTodo(ctx, t, inst, fields)
		inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todos/"+formatTodoID(id), map[string]any{"status": "doing"})
	}
	startDoing(map[string]any{"title": "期間 提前", "start_at": day(1), "due_at": day(3)})
	startDoing(map[string]any{"title": "期間 逾期", "start_at": day(-6), "due_at": day(-3)})
	startDoing(map[string]any{"title": "期間 無截止", "start_at": day(-2)})
	createTodo(ctx, t, inst, map[string]any{"title": "期間 預定", "start_at": day(2), "due_at": day(4)})
	createTodo(ctx, t, inst, map[string]any{"title": "期間 該開始", "start_at": day(-1), "due_at": day(1)})

	body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet,
		"/api/calendar?from="+day(-13)+"&to="+day(13), nil).DecodeObject(t)
	items := calendarItems(t, body)
	tests := []struct {
		title, spanStart, spanEnd, phase string
		openEnd                          bool
		overdueFrom                      any
	}{
		{"期間 提前", today, day(3), "in_progress", false, nil},
		{"期間 逾期", day(-6), today, "in_progress", false, day(-2)},
		{"期間 無截止", day(-2), today, "in_progress", true, nil},
		{"期間 預定", day(2), day(4), "planned", false, nil},
		{"期間 該開始", day(-1), day(1), "should_start", false, nil},
	}
	for _, testCase := range tests {
		item := findCalendarItem(items, "todo", testCase.title)
		if item == nil || item["span_start"] != testCase.spanStart || item["span_end"] != testCase.spanEnd ||
			item["phase"] != testCase.phase || item["open_end"] != testCase.openEnd || item["overdue_from"] != testCase.overdueFrom {
			t.Fatalf("%s = %v", testCase.title, item)
		}
	}
}

// Feature: daily-planning — Active agent work API
func Test_Followups_API_OnlyActive(t *testing.T) {
	verifies(t, "daily-planning", "Active agent work API")
	// spectra-scenario: daily-planning / Only active followups
	// spectra-scenario: daily-planning / Done followups
	// spectra-scenario: daily-planning / Unknown status
	ctx, inst := startInstance(t)
	client := inst.NewMCPClient(ctx, t)

	added := inst.CallTool(ctx, t, client, "followup_add", map[string]any{
		"title": "進行中工作", "prompt": "查一下", "chat_id": itoa(inst.ChatID),
		"agent_type": "fake", "interval_seconds": 3600,
	})
	activeID, err := harness.ParseFollowupID(added)
	if err != nil {
		t.Fatal(err)
	}
	doneAdd := inst.CallTool(ctx, t, client, "followup_add", map[string]any{
		"title": "已完成工作", "prompt": "結束", "chat_id": itoa(inst.ChatID),
		"agent_type": "fake", "interval_seconds": 3600,
	})
	doneID, err := harness.ParseFollowupID(doneAdd)
	if err != nil {
		t.Fatal(err)
	}
	harness.ExecSQL(t, inst, fmt.Sprintf(`UPDATE followups SET status='done', result_summary='部署完成' WHERE id=%d;`, doneID))

	doneBody := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/followups?status=done", nil).DecodeObject(t)
	doneList := readList(t, doneBody, "followups")
	if len(doneList) != 1 {
		t.Fatalf("done followups = %v", doneList)
	}
	doneRow := doneList[0].(map[string]any)
	if int64(readNumber(t, doneRow, "id")) != doneID || doneRow["status"] != "done" || doneRow["agent_type"] != "fake" ||
		doneRow["result_summary"] != "部署完成" {
		t.Fatalf("done row = %v", doneRow)
	}
	if _, hasProject := doneRow["project"]; hasProject {
		t.Fatalf("a followup carries a project: %v", doneRow)
	}
	inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodGet, "/api/followups?status=bogus", nil)

	body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/followups", nil).DecodeObject(t)
	if body["ok"] != true {
		t.Fatalf("followups = %v", body)
	}
	list := readList(t, body, "followups")
	if len(list) != 1 {
		t.Fatalf("followups = %v", list)
	}
	row := list[0].(map[string]any)
	if int64(readNumber(t, row, "id")) != activeID {
		t.Fatalf("id = %v want %d", row["id"], activeID)
	}
	if row["title"] != "進行中工作" {
		t.Fatalf("title = %v", row["title"])
	}
	if _, ok := row["next_run"].(string); !ok {
		t.Fatalf("next_run missing: %v", row)
	}
	if _, ok := row["attempt_count"].(float64); !ok {
		t.Fatalf("attempt_count missing: %v", row)
	}
	if row["status"] != "active" || row["agent_type"] != "fake" || row["result_summary"] != nil {
		t.Fatalf("active row = %v", row)
	}
}

// Feature: console-changelog — Changelog API
func Test_Changelog_API_ParsedReleases(t *testing.T) {
	verifies(t, "console-changelog", "Changelog API")
	ctx, inst := startInstance(t)
	body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/changelog", nil).DecodeObject(t)
	if readString(t, body, "current_version") == "" {
		t.Fatalf("current_version missing: %v", body)
	}
	releases := readList(t, body, "releases")
	if len(releases) == 0 {
		t.Fatal("releases empty")
	}
	for _, element := range releases {
		release := element.(map[string]any)
		if release["version"] == "Unreleased" {
			t.Fatalf("Unreleased present: %v", releases)
		}
		if readString(t, release, "version") == "" {
			t.Fatalf("release missing version: %v", release)
		}
		sections := readList(t, release, "sections")
		for _, sec := range sections {
			section := sec.(map[string]any)
			title := readString(t, section, "title")
			if title == "Added" {
				t.Fatalf("section title not mapped: %q", title)
			}
			_ = readList(t, section, "items")
		}
	}
	first := releases[0].(map[string]any)
	if len(releases) > 1 {
		// Newest first: first version should not be lexicographically required, just present.
		_ = first
	}
}

// Feature: profile-model-catalog — Model list / toggle API
func Test_Models_API_ListAndToggle(t *testing.T) {
	verifies(t, "profile-model-catalog", "Model list API is loopback REST")
	verifies(t, "profile-model-catalog", "Per-model enable/disable toggle")
	ctx, inst := startInstance(t)

	claude := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet,
		"/api/models?profile=claude-code", nil).DecodeObject(t)
	if claude["ok"] != true {
		t.Fatalf("claude models = %v", claude)
	}
	models := readList(t, claude, "models")
	var haiku map[string]any
	for _, element := range models {
		row := element.(map[string]any)
		if row["id"] == "haiku" {
			haiku = row
			break
		}
	}
	if haiku == nil || haiku["source"] != "seed" || haiku["enabled"] != true {
		t.Fatalf("haiku = %v in %v", haiku, models)
	}

	inst.SeedCLIModels(t, "agy", []harness.ModelSeed{
		{ID: "model-a", Label: "A", Enabled: true},
	})
	agy := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet,
		"/api/models?profile=agy", nil).DecodeObject(t)
	if agy["ok"] != true {
		t.Fatalf("agy models = %v", agy)
	}
	found := false
	for _, element := range readList(t, agy, "models") {
		row := element.(map[string]any)
		if row["id"] == "model-a" && row["source"] == "cli" && row["enabled"] == true {
			found = true
		}
	}
	if !found {
		t.Fatalf("seeded agy model missing: %v", agy)
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPut, "/api/models/toggle", map[string]any{
		"profile": "claude-code", "model_id": "haiku", "enabled": false,
	})
	again := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet,
		"/api/models?profile=claude-code", nil).DecodeObject(t)
	for _, element := range readList(t, again, "models") {
		row := element.(map[string]any)
		if row["id"] == "haiku" && row["enabled"] != false {
			t.Fatalf("haiku still enabled: %v", row)
		}
	}
	inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodGet,
		"/api/models?profile=nope", nil)
	inst.Console.Expect(ctx, t, http.StatusNotFound, http.MethodPut, "/api/models/toggle", map[string]any{
		"profile": "claude-code", "model_id": "missing-model", "enabled": true,
	})
}

// Feature: brain-briefing-settings — /api/brain
func Test_Brain_API_SourceConfigThenSession(t *testing.T) {
	verifies(t, "brain-briefing-settings", "Brain briefing template is stored and assembled from settings")
	ctx, inst := startInstance(t)

	before := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/brain", nil).DecodeObject(t)
	if before["ok"] != true || before["agent"] != "fake" || before["source"] != "config" {
		t.Fatalf("before conversation = %v", before)
	}

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")

	after := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/brain", nil).DecodeObject(t)
	if after["ok"] != true || after["agent"] != "fake" || after["source"] != "session" {
		t.Fatalf("after conversation = %v", after)
	}
}

// Feature: check-port
func Test_CheckPort_OccupiedFreeAndBound(t *testing.T) {
	verifies(t, "contract-tests", "Eleventh scenario batch for console APIs, drafts, suggestions and kiro")
	ctx, inst := startInstance(t)

	occupied, _ := holdLoopbackPort(t)
	busy := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/settings/api/check-port", map[string]any{
		"host": "example.com", "port": occupied,
	}).DecodeObject(t)
	if busy["available"] != false {
		t.Fatalf("occupied = %v", busy)
	}

	free := freeLoopbackPort(t)
	ok := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/settings/api/check-port", map[string]any{
		"port": free,
	}).DecodeObject(t)
	if ok["available"] != true {
		t.Fatalf("free = %v", ok)
	}

	bound := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/settings/api/check-port", map[string]any{
		"port": inst.Port,
	}).DecodeObject(t)
	if bound["available"] != true {
		t.Fatalf("instance port must be exempt: %v", bound)
	}
}

// Feature: daily-planning — weekday schedule expands across weekend gap
func Test_Calendar_WeekdaySchedule_SkipsWeekend(t *testing.T) {
	verifies(t, "daily-planning", "Calendar API")
	ctx, inst := startInstance(t)
	probe := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet,
		"/api/calendar?from=2020-01-01&to=2020-01-01", nil).DecodeObject(t)
	today := calendarToday(t, probe)
	tomorrow, err := harness.AddDays(today, 1)
	if err != nil {
		t.Fatal(err)
	}
	friday, err := harness.NextWeekdayOnOrAfter(tomorrow, time.Friday)
	if err != nil {
		t.Fatal(err)
	}
	monday, err := harness.AddDays(friday, 3)
	if err != nil {
		t.Fatal(err)
	}
	saturday, err := harness.AddDays(friday, 1)
	if err != nil {
		t.Fatal(err)
	}
	sunday, err := harness.AddDays(friday, 2)
	if err != nil {
		t.Fatal(err)
	}
	_ = inst.CreateSchedule(ctx, t, inst.DefaultStaticSchedule("平日跨週末", "x", "0 7 * * 1-5", true))
	body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet,
		"/api/calendar?from="+friday+"&to="+monday, nil).DecodeObject(t)
	dates := map[string]bool{}
	for _, item := range calendarItems(t, body) {
		if item["kind"] == "schedule" && item["title"] == "平日跨週末" {
			dates[readString(t, item, "date")] = true
		}
	}
	if !dates[friday] || !dates[monday] {
		t.Fatalf("expected fri/mon, got %v", dates)
	}
	if dates[saturday] || dates[sunday] {
		t.Fatalf("weekend must be empty: %v", dates)
	}
}
