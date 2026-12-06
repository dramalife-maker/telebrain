package contracttests

import (
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: schedule-management — Default interest feed schedule
//
//	Scenario: 首次設定完成後排程列表出現「興趣動態」（每天 08:30、agent、送主聊天），重啟不重複；刪除後重啟不再建立
//	  Given 新的資料庫，經設定 API 完成首次設定
//	  When 列出排程、重啟、刪除該排程再重啟
//	  Then 只有一條啟用中的「興趣動態」；重啟後仍只有一條；刪除並重啟後沒有排程
func Test_Schedule_DefaultInterestFeedIsCreatedOnceAfterSetup(t *testing.T) {
	verifies(t, "schedule-management", "Default interest feed schedule")
	ctx := harness.NewContext(t, testTimeout)
	inst := harness.Start(ctx, t, harness.Options{DefaultInterestFeed: true})

	var created []harness.ScheduleSummary
	harness.Eventually(t, testTimeout, "the interest feed schedule", func() bool {
		created = inst.ListSchedules(ctx, t, "")
		return len(created) > 0
	})
	if len(created) != 1 {
		t.Fatalf("schedules after setup: %+v", created)
	}
	feed := inst.GetSchedule(ctx, t, created[0].ID)
	if feed.Title != "興趣動態" || feed.Kind != "agent" || feed.Cron != "30 8 * * *" || !feed.IsRecurring || feed.Sphere != "personal" ||
		feed.Status != "active" || feed.PausedAt != nil || feed.ChatID != itoa(inst.ChatID) || feed.AgentType == nil || *feed.AgentType != "fake" ||
		!strings.Contains(feed.Prompt, "今天沒有值得看的動態") {
		t.Fatalf("schedule %+v", feed)
	}

	inst.Restart(ctx, t)
	again := inst.ListSchedules(ctx, t, "")
	if len(again) != 1 || again[0].ID != feed.ID {
		t.Fatalf("schedules after a restart: %+v", again)
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodDelete, "/api/schedules/"+itoa(feed.ID), nil)
	inst.Restart(ctx, t)
	if left := inst.ListSchedules(ctx, t, ""); len(left) != 0 {
		t.Fatalf("the deleted schedule came back: %+v", left)
	}
}
