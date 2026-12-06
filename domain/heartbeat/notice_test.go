package heartbeat_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"telebrain/domain/heartbeat"
)

func finding(kind heartbeat.Kind, subject string) heartbeat.Finding {
	return heartbeat.Finding{Kind: kind, Subject: subject, Facts: string(kind) + " " + subject}
}

func notice(kind heartbeat.Kind, subject string, at time.Time) heartbeat.Notice {
	return heartbeat.Notice{Subject: subject, Kind: kind, NotifiedAt: at}
}

// Feature: 心跳防重複
//
//	Scenario: 同一個 (subject, kind) 提過就不再提；狀態改變（快到期 → 逾期）會再提
//	  Given 15:30 提過 todo:1 的 due_soon
//	  When 16:00 與 17:30 過濾（17:30 時該待辦變成 overdue）
//	  Then 16:00 沒有 due_soon；17:30 有 overdue
//
// spectra-scenario: heartbeat / Same finding is not repeated
// spectra-scenario: heartbeat / Escalation is reported
func Test_Filter_ReportsEachStateOnce(t *testing.T) {
	notices := []heartbeat.Notice{notice(heartbeat.DueSoon, "todo:1", clock(15, 30))}

	same := heartbeat.Filter(clock(16, 0), []heartbeat.Finding{finding(heartbeat.DueSoon, "todo:1")}, notices)
	escalated := heartbeat.Filter(clock(17, 30), []heartbeat.Finding{finding(heartbeat.Overdue, "todo:1")}, notices)

	if len(same) != 0 || len(escalated) != 1 || escalated[0].Kind != heartbeat.Overdue {
		t.Fatalf("same %v, escalated %v", same, escalated)
	}
}

// Feature: 心跳防重複
//
//	Scenario: 逾期、收件匣積壓、卡住的發現，隔天的第一個 tick 會再提一次，同一天之後不再提；快到期、今日到期、預告不會再提
//	  Given 昨天 15:30 提過各種發現
//	  When 今天 08:00 過濾，再以今天 08:00 提過的紀錄在 08:30 過濾
//	  Then 08:00 時 overdue、inbox_stale、stuck 再次出現，其餘沒有；08:30 一個也沒有
//
// spectra-scenario: heartbeat / Stale Advice reminded once next day
func Test_Filter_RepeatsStaleKindsOncePerDay(t *testing.T) {
	yesterday := clock(15, 30).Add(-24 * time.Hour)
	findings := []heartbeat.Finding{
		finding(heartbeat.Overdue, "todo:1"), finding(heartbeat.InboxStale, "advice:2"), finding(heartbeat.Stuck, "todo:3"),
		finding(heartbeat.DueSoon, "todo:4"), finding(heartbeat.DueToday, "todo:5"), finding(heartbeat.Preview, "preview:2026-12-06"),
	}
	var notices, todayNotices []heartbeat.Notice
	for _, item := range findings {
		notices = append(notices, notice(item.Kind, item.Subject, yesterday))
		todayNotices = append(todayNotices, notice(item.Kind, item.Subject, clock(8, 0)))
	}

	morning := heartbeat.Filter(clock(8, 0), findings, notices)
	later := heartbeat.Filter(clock(8, 30), findings, todayNotices)

	if got := kinds(morning); !sameList(got, []string{"overdue todo:1", "inbox_stale advice:2", "stuck todo:3"}) || len(later) != 0 {
		t.Fatalf("morning %v, later %v", got, later)
	}
}

// Feature: 心跳防重複
//
//	Scenario: 預告一天只做一次：08:00 提過 preview:今天，08:30 的預告被過濾
//	  Given 08:00 提過 preview:2026-12-07
//	  When 08:30 過濾同一份預告
//	  Then 沒有預告；隔天的 subject 不同，照常出現
//
// spectra-scenario: heartbeat / Preview only once a day
func Test_Filter_PreviewIsOncePerDay(t *testing.T) {
	notices := []heartbeat.Notice{notice(heartbeat.Preview, "preview:2026-12-07", clock(8, 0))}

	sameDay := heartbeat.Filter(clock(8, 30), []heartbeat.Finding{finding(heartbeat.Preview, "preview:2026-12-07")}, notices)
	nextDay := heartbeat.Filter(clock(8, 0).Add(24*time.Hour), []heartbeat.Finding{finding(heartbeat.Preview, "preview:2026-12-08")}, notices)

	if len(sameDay) != 0 || len(nextDay) != 1 {
		t.Fatalf("same day %v, next day %v", sameDay, nextDay)
	}
}

// Feature: 心跳提示
//
//	Scenario: 有發現時 prompt 列出事實與語氣要求，清單有內容時附上全文；清單空時不提 HEARTBEAT.md 清單
//	  Given 兩個發現，清單內容為「- check the deploy status」或只有標題
//	  When 組 prompt
//	  Then 以 [heartbeat] 開頭，含兩行事實、語氣要求與 HEARTBEAT_OK；有清單時含清單項目，沒有清單時不含「HEARTBEAT.md 清單」
//
// spectra-scenario: heartbeat / Two findings make one message
// spectra-scenario: heartbeat / File with content is embedded in the prompt
func Test_BuildPresetPrompt_ListsFactsToneAndChecklist(t *testing.T) {
	findings := []heartbeat.Finding{finding(heartbeat.DueSoon, "todo:1"), finding(heartbeat.InboxStale, "advice:2")}

	withList, listed := heartbeat.BuildPresetPrompt("- check the deploy status\n", findings)
	without, _ := heartbeat.BuildPresetPrompt("# Heartbeat\n", findings)
	plain, none := heartbeat.BuildPresetPrompt("- a\n", nil)

	for _, want := range []string{"[heartbeat] ", "- due_soon todo:1\n", "- inbox_stale advice:2\n", heartbeat.ToneInstruction, "HEARTBEAT_OK", "- check the deploy status"} {
		if !strings.Contains(withList, want) {
			t.Errorf("prompt lacks %q:\n%s", want, withList)
		}
	}
	if len(listed) != 2 || strings.Contains(without, "HEARTBEAT.md 清單") || !strings.Contains(without, heartbeat.ToneInstruction) {
		t.Errorf("listed %d, prompt without a checklist:\n%s", len(listed), without)
	}
	if plain != heartbeat.BuildPrompt("- a\n") || none != nil {
		t.Errorf("a turn without findings changed its prompt: %q", plain)
	}
}

// Feature: 心跳提示
//
//	Scenario: 一則最多列 10 件，其餘寫「還有 n 件」並不算已提
//	  Given 13 個發現
//	  When 組 prompt
//	  Then 只列前 10 件並回傳這 10 件；prompt 寫還有 3 件
//
// spectra-scenario: heartbeat / Heartbeat merges findings and caps daily messages
func Test_BuildPresetPrompt_ListsAtMostTenFindings(t *testing.T) {
	var findings []heartbeat.Finding
	for index := range 13 {
		findings = append(findings, finding(heartbeat.Overdue, fmt.Sprintf("todo:%d", index+1)))
	}

	prompt, listed := heartbeat.BuildPresetPrompt("", findings)

	if len(listed) != 10 || listed[9].Subject != "todo:10" || strings.Contains(prompt, "todo:11") || !strings.Contains(prompt, "還有 3 件") {
		t.Fatalf("listed %d, prompt:\n%s", len(listed), prompt)
	}
}
