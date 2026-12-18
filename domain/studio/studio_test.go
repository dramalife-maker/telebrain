package studio_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"telebrain/domain/studio"
)

// Feature: 工作室
//
//	Scenario: 名稱 1 到 40 字、用途 0 到 200 字，前後空白去掉，字數以字元計
//	  Given 各種長度的名稱與用途
//	  When 整理草稿
//	  Then 合格的回去掉前後空白的草稿；空白名稱、超過 40 字的名稱、超過 200 字的用途被拒，錯誤是 ErrName 與 ErrPurpose
//
// spectra-scenario: studios / Creating a studio makes its folder
func Test_Draft_Clean_Table(t *testing.T) {
	tests := []struct {
		name    string
		draft   studio.Draft
		want    studio.Draft
		wantErr error
	}{
		{"trimmed", studio.Draft{Name: "  整理  ", Purpose: " 整理專案 TODO ", WindowModel: " opus ", WindowEffort: " high "}, studio.Draft{Name: "整理", Purpose: "整理專案 TODO", WindowModel: "opus", WindowEffort: "high"}, nil},
		{"name of 40 characters", studio.Draft{Name: strings.Repeat("工", 40)}, studio.Draft{Name: strings.Repeat("工", 40)}, nil},
		{"name of 41 characters", studio.Draft{Name: strings.Repeat("工", 41)}, studio.Draft{}, studio.ErrName},
		{"blank name", studio.Draft{Name: " \t "}, studio.Draft{}, studio.ErrName},
		{"empty purpose", studio.Draft{Name: "a"}, studio.Draft{Name: "a"}, nil},
		{"purpose of 200 characters", studio.Draft{Name: "a", Purpose: strings.Repeat("用", 200)}, studio.Draft{Name: "a", Purpose: strings.Repeat("用", 200)}, nil},
		{"purpose of 201 characters", studio.Draft{Name: "a", Purpose: strings.Repeat("用", 201)}, studio.Draft{}, studio.ErrPurpose},
		{"projects sorted without repeats", studio.Draft{Name: "a", ProviderID: 5, ProjectIDs: []int64{3, 1, 3, 2}}, studio.Draft{Name: "a", ProviderID: 5, ProjectIDs: []int64{1, 2, 3}}, nil},
		{"project id that is not positive", studio.Draft{Name: "a", ProjectIDs: []int64{2, 0}}, studio.Draft{}, studio.ErrProjectNotFound},
		{"negative provider", studio.Draft{Name: "a", ProviderID: -1}, studio.Draft{}, studio.ErrProviderRequired},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := testCase.draft.Clean()
			if err != testCase.wantErr || !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("Clean() = %+v, %v; want %+v, %v", got, err, testCase.want, testCase.wantErr)
			}
		})
	}
}

// Feature: 工作室
//
//	Scenario: 工作室狀態只有 active 與 paused
//	  Given 各種狀態字串
//	  When 判斷是否合法
//	  Then active、paused 合法，其餘不合法
func Test_Status_Valid_Table(t *testing.T) {
	for status, want := range map[studio.Status]bool{studio.StatusActive: true, studio.StatusPaused: true, "": false, "Active": false, "archived": false} {
		if got := status.Valid(); got != want {
			t.Errorf("%q valid = %v, want %v", status, got, want)
		}
	}
}

// Feature: 工作室 session
//
//	Scenario: session 狀態有六種，done、failed、stopped 才是結束；角色只有 window 與 worker；執行中看 ended_at
//	  Given 各種狀態與角色
//	  When 判斷是否合法、是否結束
//	  Then idle、running、blocked 合法且未結束；done、failed、stopped 合法且已結束；其他不合法
//
// spectra-scenario: studios / Second assignment while a window runs
func Test_SessionStatus_Table(t *testing.T) {
	ended := map[studio.SessionStatus]bool{
		studio.SessionIdle: false, studio.SessionRunning: false, studio.SessionBlocked: false,
		studio.SessionDone: true, studio.SessionFailed: true, studio.SessionStopped: true,
	}
	for status, wantEnded := range ended {
		if !status.Valid() || status.Ended() != wantEnded {
			t.Errorf("%q valid %v ended %v, want ended %v", status, status.Valid(), status.Ended(), wantEnded)
		}
	}
	for _, status := range []studio.SessionStatus{"", "paused", "finished"} {
		if status.Valid() {
			t.Errorf("%q is valid", status)
		}
	}
	for role, want := range map[studio.Role]bool{studio.RoleWindow: true, studio.RoleWorker: true, "": false, "coordinator": false} {
		if role.Valid() != want {
			t.Errorf("role %q valid = %v", role, role.Valid())
		}
	}
	now := time.Now()
	if (studio.Session{}).Running() != true || (studio.Session{EndedAt: &now}).Running() {
		t.Error("a session is running exactly while it has no end")
	}
}

// Feature: 指派任務
//
//	Scenario: 任務 1 到 2000 字；標題是第一個非空白行的前 100 字
//	  Given 各種任務原文
//	  When 整理任務、取標題
//	  Then 空白與超過 2000 字被拒；標題跳過開頭空行、去前後空白、最多 100 字
//
// spectra-scenario: studios / Assignment starts a window
func Test_Task_CleanAndTitle_Table(t *testing.T) {
	for _, bad := range []string{"", "  \n\t ", strings.Repeat("任", 2001)} {
		if _, err := studio.CleanTask(bad); err != studio.ErrTask {
			t.Errorf("CleanTask(%d chars) error = %v", len([]rune(bad)), err)
		}
	}
	long := strings.Repeat("任", 2000)
	if got, err := studio.CleanTask("  " + long + "\n"); err != nil || got != long {
		t.Errorf("a task of 2000 characters: %d, %v", len([]rune(got)), err)
	}
	for text, want := range map[string]string{
		"整理 telebrain 的 TODO 清單":           "整理 telebrain 的 TODO 清單",
		"\n\n  第一行  \n第二行":                 "第一行",
		strings.Repeat("標", 150) + "\n下一行": strings.Repeat("標", 100),
		"   \n   \t \n最後才有字":               "最後才有字",
		"a\r\nb":                           "a",
	} {
		if got := studio.TaskTitle(text); got != want {
			t.Errorf("TaskTitle(%q) = %q, want %q", text, got, want)
		}
	}
}

// Feature: 工作室事件
//
//	Scenario: 事件的欄位限制與資料表的限制一致
//	  Given 各種事件
//	  When 驗證
//	  Then 種類要在清單內；摘要 1 到 200 字；report 才有 report_json（合法 JSON、至多 4000 字）、needs_decision 與 read_at；只有 report、failed、interrupted 可以要通知；沒有通知就沒有送達時間
//
// spectra-scenario: studios / Worker events reach the window by push
func Test_Event_Validate_Table(t *testing.T) {
	at := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	report := `{"conclusion":"完成"}`
	valid := func(change func(*studio.Event)) studio.Event {
		event := studio.Event{StudioID: 1, SessionID: 2, Kind: studio.EventProgress, Summary: "找到 3 個檔", CreatedAt: at}
		change(&event)
		return event
	}
	tests := []struct {
		name  string
		event studio.Event
		ok    bool
	}{
		{"progress", valid(func(*studio.Event) {}), true},
		{"summary of 200", valid(func(e *studio.Event) { e.Summary = strings.Repeat("摘", 200) }), true},
		{"summary of 201", valid(func(e *studio.Event) { e.Summary = strings.Repeat("摘", 201) }), false},
		{"blank summary", valid(func(e *studio.Event) { e.Summary = "  " }), false},
		{"unknown kind", valid(func(e *studio.Event) { e.Kind = "chat" }), false},
		{"report", valid(func(e *studio.Event) { e.Kind, e.ReportJSON, e.Notify = studio.EventReport, &report, true }), true},
		{"report needing a decision", valid(func(e *studio.Event) { e.Kind, e.ReportJSON, e.NeedsDecision = studio.EventReport, &report, true }), true},
		{"report without json", valid(func(e *studio.Event) { e.Kind = studio.EventReport }), false},
		{"json on a progress", valid(func(e *studio.Event) { e.ReportJSON = &report }), false},
		{"report json that is not json", valid(func(e *studio.Event) { bad := "{"; e.Kind, e.ReportJSON = studio.EventReport, &bad }), false},
		{"report json of 4001", valid(func(e *studio.Event) {
			big := `"` + strings.Repeat("x", 3999) + `"`
			e.Kind, e.ReportJSON = studio.EventReport, &big
		}), false},
		{"needs decision on a progress", valid(func(e *studio.Event) { e.NeedsDecision = true }), false},
		{"read of a progress", valid(func(e *studio.Event) { e.ReadAt = &at }), false},
		{"read report", valid(func(e *studio.Event) { e.Kind, e.ReportJSON, e.ReadAt = studio.EventReport, &report, &at }), true},
		{"notify a failed", valid(func(e *studio.Event) { e.Kind, e.Notify = studio.EventFailed, true }), true},
		{"notify an interrupted", valid(func(e *studio.Event) { e.Kind, e.Notify = studio.EventInterrupted, true }), true},
		{"notify a progress", valid(func(e *studio.Event) { e.Notify = true }), false},
		{"delivered notice", valid(func(e *studio.Event) { e.Kind, e.Notify, e.DeliveredAt = studio.EventFailed, true, &at }), true},
		{"delivered without a notice", valid(func(e *studio.Event) { e.DeliveredAt = &at }), false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if err := testCase.event.Validate(); (err == nil) != testCase.ok {
				t.Fatalf("Validate() = %v, want ok %v", err, testCase.ok)
			}
		})
	}
	for _, kind := range []studio.EventKind{
		studio.EventAssigned, studio.EventStarted, studio.EventProgress, studio.EventBlocked, studio.EventDone, studio.EventFailed,
		studio.EventInterrupted, studio.EventStopped, studio.EventReport,
	} {
		if !kind.Valid() {
			t.Errorf("%q is not valid", kind)
		}
	}
}
