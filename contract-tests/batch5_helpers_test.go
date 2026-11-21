package contracttests

import (
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

const (
	scheduleTZ          = "Asia/Taipei"
	schedulePollSeconds = 1
	scheduleExecTimeout = 45 * time.Second
	waterReminder       = "記得喝水"
	agentSchedulePrompt = "整理今日待辦並回覆一句話"
	agentScheduleReply  = "待辦已整理"
	scheduleExpiredText = "這個一次性排程的時間已過，請先修改時間"
)

// withFastScheduler sets Asia/Taipei and a 1-second poll interval.
func withFastScheduler(config map[string]any) {
	harness.SetSchedulerConfig(scheduleTZ, schedulePollSeconds)(config)
}

// futureOnceCron returns a Taipei local YYYY-MM-DD HH:MM at least minAhead in the future.
func futureOnceCron(minAhead time.Duration) string {
	location, err := time.LoadLocation(scheduleTZ)
	if err != nil {
		location = time.FixedZone("CST", 8*3600)
	}
	when := time.Now().In(location).Add(minAhead)
	// Align to the next whole minute so the one-time schedule is never "already past".
	if when.Second() > 0 || when.Nanosecond() > 0 {
		when = when.Truncate(time.Minute).Add(time.Minute)
	}
	return when.Format("2006-01-02 15:04")
}

// pastOnceCron returns a Taipei local time one hour ago.
func pastOnceCron() string {
	location, err := time.LoadLocation(scheduleTZ)
	if err != nil {
		location = time.FixedZone("CST", 8*3600)
	}
	return time.Now().In(location).Add(-time.Hour).Format("2006-01-02 15:04")
}

// waitScheduleField waits until GET schedule id has a field matching want.
func waitScheduleField(t *testing.T, inst *harness.Instance, id int64, want func(harness.Schedule) bool, label string) harness.Schedule {
	t.Helper()
	var got harness.Schedule
	harness.Eventually(t, scheduleExecTimeout, label, func() bool {
		got = inst.GetSchedule(harness.NewContext(t, testTimeout), t, id)
		return want(got)
	})
	return got
}

// ptrString returns the pointed string or "".
func ptrString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// longPrompt returns a prompt longer than the MCP list truncation limit (60 chars).
func longPrompt() string {
	return strings.Repeat("排程內容很長", 20)
}

func locationOrTaipei() *time.Location {
	location, err := time.LoadLocation(scheduleTZ)
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return location
}
