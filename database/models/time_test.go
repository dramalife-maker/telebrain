package models_test

import (
	"testing"
	"time"

	"telebrain/database/models"
)

var taipeiZone = time.FixedZone("CST", 8*60*60)

// Feature: 時間欄位
//
//	Scenario: 讀取帶時區與 RFC3339 的文字（go-time-model: Taiwan time only）
//	  Given 同一個時刻的各種帶時區寫法
//	  When 以 Time.Scan 讀入
//	  Then 都得到同一個時刻；不帶時區的文字是錯誤；NULL 與空字串得到零值
func Test_Time_Scan_Table(t *testing.T) {
	want := time.Date(2026, 11, 21, 2, 44, 0, 0, time.UTC)
	tests := []struct {
		name  string
		input any
	}{
		{name: "with the Taiwan offset", input: "2026-11-21 10:44:00+08:00"},
		{name: "rfc3339 with an offset", input: "2026-11-21T10:44:00+08:00"},
		{name: "rfc3339 in utc", input: "2026-11-21T02:44:00Z"},
		{name: "bytes", input: []byte("2026-11-21 10:44:00+08:00")},
		{name: "a time value", input: want},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var got models.Time

			if err := got.Scan(testCase.input); err != nil || !got.Equal(want) {
				t.Fatalf("Scan = %v, %v; want %v", got.Time, err, want)
			}
		})
	}
	var empty models.Time
	if err := empty.Scan(nil); err != nil || !empty.IsZero() {
		t.Fatalf("Scan(nil) = %v, %v", empty.Time, err)
	}
	if err := empty.Scan("  "); err != nil || !empty.IsZero() {
		t.Fatalf("Scan(blank) = %v, %v", empty.Time, err)
	}
	for _, bad := range []string{"not a time", "2026-11-21 02:44:00"} {
		if err := empty.Scan(bad); err == nil {
			t.Fatalf("%q must be an error", bad)
		}
	}
}

// Feature: 時間欄位
//
//	Scenario: 寫入一律是台灣時間加 +08:00（go-time-model: Taiwan time only）
//	  Given 一個 UTC 時刻
//	  When 呼叫 Value
//	  Then 文字為台灣時間並帶 +08:00，讀回是同一個時刻
func Test_Time_Value_WritesTaiwanOffset(t *testing.T) {
	instant := models.Time{Time: time.Date(2026, 11, 21, 2, 44, 5, 0, time.UTC)}

	value, err := instant.Value()
	var back models.Time
	scanErr := back.Scan(value)

	if err != nil || value != "2026-11-21 10:44:05+08:00" || scanErr != nil || !back.Equal(instant.Time) {
		t.Fatalf("Value = %v, %v; back %v %v", value, err, back.Time, scanErr)
	}
}

// Feature: 待辦時間欄位
//
//	Scenario: 只有日期與帶時區的文字讀得進來（go-time-model: Taiwan time only）
//	  Given 期限欄位的各種文字
//	  When 以 When.Scan 讀入
//	  Then 日期是台灣日期且不帶時間；帶時區的轉成台灣時間；不帶時區的日期時間是錯誤
func Test_When_Scan_Table(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantText  string
		wantClock bool
	}{
		{name: "date only", input: "2026-12-01", wantText: "2026-12-01 00:00", wantClock: false},
		{name: "with the Taiwan offset", input: "2026-12-01 09:30:00+08:00", wantText: "2026-12-01 09:30", wantClock: true},
		{name: "in utc", input: "2026-12-01T01:30:00Z", wantText: "2026-12-01 09:30", wantClock: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var got models.When

			err := got.Scan(testCase.input)

			if err != nil || got.HasClock != testCase.wantClock || got.Time.In(taipeiZone).Format("2006-01-02 15:04") != testCase.wantText {
				t.Fatalf("Scan = %v clock %v, %v", got.Time, got.HasClock, err)
			}
		})
	}
	for _, text := range []string{"next Friday", "2026-12-01 09:30", "2026-12-01 09:30:00"} {
		var bad models.When
		if err := bad.Scan(text); err == nil {
			t.Fatalf("%q must be an error", text)
		}
	}
}

// Feature: 待辦時間欄位
//
//	Scenario: 寫入：只有日期存日期文字，帶時間存台灣時間加 +08:00（go-time-model: Taiwan time only）
//	  Given 只有日期與帶時間的 When
//	  When 呼叫 Value
//	  Then 前者是 YYYY-MM-DD，後者是 YYYY-MM-DD HH:MM:SS+08:00，讀回後內容相同
func Test_When_Value_Table(t *testing.T) {
	tests := []struct {
		name  string
		value models.When
		want  string
	}{
		{name: "date only", value: models.When{Time: time.Date(2026, 12, 1, 0, 0, 0, 0, taipeiZone)}, want: "2026-12-01"},
		{name: "with a clock", value: models.When{Time: time.Date(2026, 12, 1, 9, 30, 0, 0, taipeiZone), HasClock: true}, want: "2026-12-01 09:30:00+08:00"},
		{name: "utc instant is shown in Taiwan time", value: models.When{Time: time.Date(2026, 12, 1, 1, 30, 0, 0, time.UTC), HasClock: true}, want: "2026-12-01 09:30:00+08:00"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			value, err := testCase.value.Value()
			var back models.When
			scanErr := back.Scan(value)

			if err != nil || value != testCase.want || scanErr != nil || back.HasClock != testCase.value.HasClock || !back.Time.Equal(testCase.value.Time) {
				t.Fatalf("Value = %v, %v; back %+v %v", value, err, back, scanErr)
			}
		})
	}
}
