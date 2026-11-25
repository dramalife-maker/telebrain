package schedule_test

import (
	"strings"
	"testing"
	"time"

	"telebrain/domain/schedule"
)

// Feature: 排程規則的下一次執行時間
//
//	Scenario: 一次性與週期規則換算成下一次的 UTC 時刻，過期的一次性回「已過」（go-schedules: One-time schedule next-run computation and expiry）
//	  Given 台灣時間與固定的基準時間
//	  When 計算未來、剛好等於基準、已過去、自帶時區的一次性時間與每日 cron
//	  Then 未來的換成 UTC；等於基準或已過去的回 ok=false；自帶時區的不被覆寫；cron 給下一個本地九點
func Test_NextAfter_Table(t *testing.T) {
	tests := []struct {
		name        string
		isRecurring bool
		spec        string
		after       string
		wantOK      bool
		want        string
	}{
		{name: "future once", spec: "2026-08-03 09:00", after: "2026-08-01 00:00", wantOK: true, want: "2026-08-03 01:00"},
		{name: "past once", spec: "2026-08-01 09:00", after: "2026-08-05 00:00"},
		{name: "once equal to the reference", spec: "2026-08-04 09:00", after: "2026-08-04 01:00"},
		{name: "once with its own zone", spec: "2026-08-03T09:00:00+00:00", after: "2026-08-01 00:00", wantOK: true, want: "2026-08-03 09:00"},
		{name: "once with seconds", spec: "2026-08-03 09:00:00", after: "2026-08-01 00:00", wantOK: true, want: "2026-08-03 01:00"},
		{name: "once with a T", spec: "2026-08-03T09:00", after: "2026-08-01 00:00", wantOK: true, want: "2026-08-03 01:00"},
		{name: "daily cron", isRecurring: true, spec: "0 9 * * *", after: "2026-08-02 00:00", wantOK: true, want: "2026-08-02 01:00"},
		{name: "cron on the minute", isRecurring: true, spec: "0 9 * * *", after: "2026-08-04 01:00", wantOK: true, want: "2026-08-05 01:00"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, isOK, err := schedule.NextAfter(testCase.isRecurring, testCase.spec, utc(testCase.after))

			if err != nil || isOK != testCase.wantOK || (isOK && !got.Equal(utc(testCase.want))) {
				t.Fatalf("NextAfter = %v %v %v, want %v %s UTC", got.UTC(), isOK, err, testCase.wantOK, testCase.want)
			}
		})
	}
}

// Feature: 排程規則驗證
//
//	Scenario: 看不懂的一次性時間與壞的 cron 當場回錯誤（go-schedules: One-time schedule next-run computation and expiry）
//	  Given 壞的規格
//	  When 計算下一次
//	  Then 回傳 BadSchedule 錯誤，訊息帶原規格
func Test_NextAfter_RejectsBadRules(t *testing.T) {
	for _, testCase := range []struct {
		isRecurring bool
		spec        string
	}{
		{spec: "明天早上"}, {spec: "2026-13-01 09:00"}, {spec: ""},
		{isRecurring: true, spec: "每天九點"}, {isRecurring: true, spec: "99 * * * *"},
	} {
		_, _, err := schedule.NextAfter(testCase.isRecurring, testCase.spec, utc("2026-08-01 00:00"))
		var bad schedule.BadSchedule
		if err == nil || !asBad(err, &bad) {
			t.Errorf("NextAfter(%v, %q) error = %v", testCase.isRecurring, testCase.spec, err)
		}
	}
}
func asBad(err error, target *schedule.BadSchedule) bool {
	bad, isBad := err.(schedule.BadSchedule)
	*target = bad
	return isBad
}

// Feature: 共用的排程規則驗證
//
//	Scenario: 空規格、壞規格、已過去的一次性回帶「錯誤：」的訊息；合法的回去空白的規格與下一次時間（go-schedules: Shared schedule creation validation）
//	  Given 固定的現在時間
//	  When 驗證各種規則
//	  Then 空白回「錯誤：cron 不能是空的。」；壞規格回「錯誤：」加原因；過去的一次性回「錯誤：「…」已經過去了，排這個時間永遠不會觸發。」；合法的回去空白的規格與 UTC 下一次
func Test_ValidateRule(t *testing.T) {
	now := utc("2026-08-01 00:00")

	_, _, emptyErr := schedule.ValidateRule("  ", true, now)
	_, _, badErr := schedule.ValidateRule("61 9 * * *", true, now)
	_, _, pastErr := schedule.ValidateRule("2026-07-01 09:00", false, now)
	cron, next, okErr := schedule.ValidateRule(" 0 9 * * 1 ", true, now)

	if emptyErr == nil || emptyErr.Error() != "錯誤：cron 不能是空的。" {
		t.Fatalf("empty = %v", emptyErr)
	}
	if badErr == nil || !strings.HasPrefix(badErr.Error(), "錯誤：cron 規格看不懂：") {
		t.Fatalf("bad = %v", badErr)
	}
	if pastErr == nil || pastErr.Error() != `錯誤："2026-07-01 09:00" 已經過去了，排這個時間永遠不會觸發。` {
		t.Fatalf("past = %v", pastErr)
	}
	if okErr != nil || cron != "0 9 * * 1" || !next.Equal(utc("2026-08-03 01:00")) {
		t.Fatalf("ok = %q %v %v", cron, next, okErr)
	}
}

// Feature: 排程時間文字
//
//	Scenario: 對外的時間文字是 UTC「YYYY-MM-DD HH:MM:SS」（go-schedules: Schedule rule preview）
//	  Given 台灣時間的瞬間
//	  When 轉成對外文字
//	  Then 以 UTC 表示，不帶時區
func Test_UTCText(t *testing.T) {
	taipei := time.FixedZone("Asia/Taipei", 8*3600)
	if got := schedule.UTCText(time.Date(2026, 8, 3, 9, 0, 0, 0, taipei)); got != "2026-08-03 01:00:00" {
		t.Fatalf("UTCText = %q", got)
	}
}

// Feature: 排程規則的下一次執行時間
//
//	Scenario: 沒有任何時區設定時，排程時間一律是台灣時間（remove-scheduler-timezone: Time zone is fixed to Taiwan time）
//	  Given 排程「0 9 * * *」，現在是台灣時間 2026-11-25 10:00（同一時刻以 UTC 與 +08:00 表示）
//	  When 計算下一次執行
//	  Then 都是 2026-11-26 09:00+08:00，也就是 UTC 01:00
func Test_NextAfter_IsTaiwanTime(t *testing.T) {
	taiwan := time.FixedZone("any", 8*60*60)
	instants := map[string]time.Time{
		"in +08:00": time.Date(2026, 11, 25, 10, 0, 0, 0, taiwan),
		"in UTC":    time.Date(2026, 11, 25, 2, 0, 0, 0, time.UTC),
	}
	for name, now := range instants {
		t.Run(name, func(t *testing.T) {
			next, isFuture, err := schedule.NextAfter(true, "0 9 * * *", now)

			want := time.Date(2026, 11, 26, 9, 0, 0, 0, taiwan)
			_, offset := next.Zone()
			if err != nil || !isFuture || !next.Equal(want) || offset != 8*60*60 {
				t.Fatalf("next %v (offset %d) %v %v, want %v", next, offset, isFuture, err, want)
			}
		})
	}
}
