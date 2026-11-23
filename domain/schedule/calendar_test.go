package schedule_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"telebrain/domain/schedule"
)

func utcAt(text string) time.Time {
	parsed, err := time.Parse("2006-01-02 15:04", text)
	if err != nil {
		panic(err)
	}
	return parsed
}

func days(pairs ...string) []schedule.Occurrence {
	var occurrences []schedule.Occurrence
	for index := 0; index+1 < len(pairs); index += 2 {
		occurrences = append(occurrences, schedule.Occurrence{Date: pairs[index], Time: pairs[index+1]})
	}
	return occurrences
}

// Feature: 月曆排程展開
//
//	Scenario: 週期與一次性排程依設定時區展開成每天至多一筆：週間排程略過週末、跨月與跨年照日曆走、只算現在之後的執行、時區決定落在哪一天（go-console-apis: Console API parity）
//	  Given 現在 2026-11-20 01:30 UTC（Asia/Taipei 09:30，星期五），各種規則與日期範圍
//	  When 展開
//	  Then 每筆結果與 Rust 版 expand_schedule_occurrences 相同：當天已過的時間不列、週六日沒有週間排程、一次性只在範圍內且未過期時一筆、每分鐘排程每天一筆（取當日最早的未來分鐘）、範圍反向為空
func Test_ExpandOccurrences_Table(t *testing.T) {
	now := utcAt("2026-11-20 01:30")
	tests := []struct {
		name        string
		isRecurring bool
		spec        string
		timezone    string
		from, to    string
		want        []schedule.Occurrence
	}{
		{"weekday skips the weekend", true, "0 7 * * 1-5", "Asia/Taipei", "2026-11-20", "2026-11-24", days("2026-11-23", "07:00", "2026-11-24", "07:00")},
		{"today still ahead is listed", true, "0 18 * * 1-5", "Asia/Taipei", "2026-11-20", "2026-11-22", days("2026-11-20", "18:00")},
		{"today already past is not listed", true, "0 9 * * *", "Asia/Taipei", "2026-11-20", "2026-11-21", days("2026-11-21", "09:00")},
		{"across a month end", true, "30 8 * * *", "Asia/Taipei", "2026-11-29", "2026-12-02", days("2026-11-29", "08:30", "2026-11-30", "08:30", "2026-12-01", "08:30", "2026-12-02", "08:30")},
		{"across a year end", true, "0 0 * * *", "Asia/Taipei", "2026-12-30", "2027-01-02", days("2026-12-30", "00:00", "2026-12-31", "00:00", "2027-01-01", "00:00", "2027-01-02", "00:00")},
		{"day of month rule skips months without it", true, "0 9 31 * *", "Asia/Taipei", "2026-11-25", "2026-12-31", days("2026-12-31", "09:00")},
		{"the timezone decides the day", true, "0 20 * * *", "Asia/Taipei", "2026-11-21", "2026-11-21", days("2026-11-21", "20:00")},
		{"the same rule in UTC", true, "0 20 * * *", "UTC", "2026-11-20", "2026-11-20", days("2026-11-20", "20:00")},
		{"a day that is before the range is not listed", true, "0 7 * * *", "Asia/Taipei", "2026-11-23", "2026-11-23", days("2026-11-23", "07:00")},
		{"every minute lists its next minute once per day", true, "* * * * *", "Asia/Taipei", "2026-11-21", "2026-11-23", days("2026-11-21", "00:00", "2026-11-22", "00:00", "2026-11-23", "00:00")},
		{"one time inside the range", false, "2026-11-25 09:05", "Asia/Taipei", "2026-11-20", "2026-11-30", days("2026-11-25", "09:05")},
		{"one time outside the range", false, "2026-12-25 09:05", "Asia/Taipei", "2026-11-20", "2026-11-30", nil},
		{"one time already past", false, "2026-11-20 08:00", "Asia/Taipei", "2026-11-20", "2026-11-30", nil},
		{"range that ends before it begins", true, "0 7 * * *", "Asia/Taipei", "2026-11-25", "2026-11-20", nil},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := schedule.ExpandOccurrences(testCase.isRecurring, testCase.spec, testCase.timezone, testCase.from, testCase.to, now)

			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("got %v, want %v", got, testCase.want)
			}
		})
	}
}

// Feature: 月曆排程展開
//
//	Scenario: 看不懂的規則與時區回 BadSchedule，由呼叫端略過這筆排程（go-console-apis: Console API parity）
//	  Given 壞的 cron、壞的一次性時間、不存在的時區、壞的日期
//	  When 展開
//	  Then 都回 BadSchedule，說明哪裡看不懂
func Test_ExpandOccurrences_RejectsUnreadableInput(t *testing.T) {
	now := utcAt("2026-11-20 01:30")
	tests := []struct {
		name        string
		isRecurring bool
		spec        string
		timezone    string
		from        string
		contains    string
	}{
		{"bad cron", true, "not-a-cron", "Asia/Taipei", "2026-11-20", "cron 規格看不懂"},
		{"bad one time", false, "tomorrow", "Asia/Taipei", "2026-11-20", "once 的時間"},
		{"bad zone", true, "0 7 * * *", "Mars/Base", "2026-11-20", "認不得的時區"},
		{"bad date", true, "0 7 * * *", "Asia/Taipei", "20-11-2026", "YYYY-MM-DD"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := schedule.ExpandOccurrences(testCase.isRecurring, testCase.spec, testCase.timezone, testCase.from, "2026-11-30", now)

			var bad schedule.BadSchedule
			if !errors.As(err, &bad) || !strings.Contains(err.Error(), testCase.contains) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}
