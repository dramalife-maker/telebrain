package schedule_test

import (
	"testing"
	"time"

	"telebrain/domain/schedule"
)

func utc(text string) time.Time {
	parsed, err := time.Parse("2006-01-02 15:04", text)
	if err != nil {
		panic(err)
	}
	return parsed
}

// Feature: cron 規則的下一次觸發時間
//
//	Scenario: 標準五欄位 cron（含清單、範圍、步進、名稱、日與星期的 OR）在指定時區計算下一次，嚴格晚於基準點（go-schedules: Recurring schedule next-run computation）
//	  Given 各種 cron 規格與基準時間，時區 Asia/Taipei（UTC+8）
//	  When 計算基準點之後的下一次
//	  Then 結果是時區本地時間的下一個符合時刻（以 UTC 比較）；剛好在觸發時間上要給下一次
func Test_CronNext_Table(t *testing.T) {
	tests := []struct {
		name  string
		spec  string
		after string
		want  string
	}{
		{name: "daily at nine local", spec: "0 9 * * *", after: "2026-08-02 00:00", want: "2026-08-02 01:00"},
		{name: "exactly on the minute gives the next day", spec: "0 9 * * *", after: "2026-08-04 01:00", want: "2026-08-05 01:00"},
		{name: "every quarter hour", spec: "*/15 * * * *", after: "2026-08-04 01:07", want: "2026-08-04 01:15"},
		{name: "weekly on monday", spec: "0 9 * * 1", after: "2026-08-01 00:00", want: "2026-08-03 01:00"},
		{name: "sunday as 0 and as 7", spec: "30 8 * * 7", after: "2026-08-01 00:00", want: "2026-08-02 00:30"},
		{name: "list and range", spec: "0 9-11/2 * * 1-5", after: "2026-08-03 02:30", want: "2026-08-03 03:00"},
		{name: "first of the month", spec: "0 0 1 * *", after: "2026-08-02 00:00", want: "2026-08-31 16:00"},
		{name: "month names and weekday names", spec: "0 9 * JAN,MAR MON", after: "2026-08-02 00:00", want: "2027-01-04 01:00"},
		{name: "leap day", spec: "0 12 29 2 *", after: "2026-03-01 00:00", want: "2028-02-29 04:00"},
		{name: "day of month or weekday when both are restricted", spec: "0 0 13 * 5", after: "2026-08-04 00:00", want: "2026-08-06 16:00"},
		{name: "question mark is any", spec: "0 9 ? * *", after: "2026-08-02 00:00", want: "2026-08-02 01:00"},
		{name: "step from a start value", spec: "10/20 * * * *", after: "2026-08-04 01:00", want: "2026-08-04 01:10"},
		{name: "nickname daily", spec: "@daily", after: "2026-08-02 02:00", want: "2026-08-02 16:00"},
		{name: "nickname hourly", spec: "@hourly", after: "2026-08-02 02:10", want: "2026-08-02 03:00"},
	}
	taipei := time.FixedZone("Asia/Taipei", 8*3600)
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cron, err := schedule.ParseCron(testCase.spec)
			if err != nil {
				t.Fatal(err)
			}

			got, err := cron.Next(utc(testCase.after).In(taipei))

			if err != nil || !got.Equal(utc(testCase.want)) {
				t.Fatalf("Next = %v (err %v), want %s UTC", got.UTC(), err, testCase.want)
			}
		})
	}
}

// Feature: cron 規則驗證
//
//	Scenario: 看不懂的規格被拒絕（go-schedules: Recurring schedule next-run computation）
//	  Given 缺欄位、超出範圍、步進為零、範圍顛倒、中文與空字串
//	  When 解析
//	  Then 全部回傳錯誤；永遠不會發生的日期（2 月 31 日）解析成功但算下一次時回傳錯誤
func Test_ParseCron_RejectsBadSpecs(t *testing.T) {
	for _, spec := range []string{"", "每天九點", "0 9 * *", "0 9 * * * *", "99 * * * *", "* 24 * * *", "* * 0 * *", "* * * 13 *", "* * * * 8", "*/0 * * * *", "5-1 * * * *", "a * * * *", "1,,2 * * * *", "@sometimes"} {
		if _, err := schedule.ParseCron(spec); err == nil {
			t.Errorf("ParseCron(%q) succeeded", spec)
		}
	}
	cron, err := schedule.ParseCron("0 0 31 2 *")
	if err != nil {
		t.Fatal(err)
	}
	if _, nextErr := cron.Next(utc("2026-01-01 00:00")); nextErr == nil {
		t.Fatal("February 31st has a next time")
	}
}
