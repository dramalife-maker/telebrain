package todo

import (
	"errors"
	"testing"
	"time"
)

// Feature: 待辦時間
//
//	Scenario: 只接受真實存在的 YYYY-MM-DD 或 YYYY-MM-DD HH:MM，一律是台灣時間（go-time-model: Taiwan time only）
//	  Given 各種字串
//	  When 呼叫 NormalizeWhen
//	  Then 合法的得到台灣時間的 When（只有日期或日期加時間）；空白視為未排；不合法回 ErrBadDate
func Test_NormalizeWhen_Table(t *testing.T) {
	tests := []struct {
		name    string
		input   *string
		want    string
		isEmpty bool
		wantErr error
	}{
		{name: "nil", input: nil, isEmpty: true},
		{name: "blank", input: pointerTo("  "), isEmpty: true},
		{name: "date", input: pointerTo(" 2026-11-07 "), want: "2026-11-07"},
		{name: "date and time", input: pointerTo("2026-11-07 09:30"), want: "2026-11-07 09:30"},
		{name: "not a real date", input: pointerTo("2026-13-40"), wantErr: ErrBadDate},
		{name: "free text", input: pointerTo("next Friday"), wantErr: ErrBadDate},
		{name: "seconds are not accepted", input: pointerTo("2026-11-07 09:30:00"), wantErr: ErrBadDate},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := NormalizeWhen(testCase.input)

			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("error = %v, want %v", err, testCase.wantErr)
			}
			if (testCase.isEmpty || testCase.wantErr != nil) != (got == nil) || (got != nil && got.String() != testCase.want) {
				t.Fatalf("NormalizeWhen = %v, want %q", got, testCase.want)
			}
		})
	}
}

// Feature: 待辦時間
//
//	Scenario: 拆出日期與時間，時刻是台灣時間（go-time-model: Taiwan time only）
//	  Given 帶時間與只有日期的 When
//	  When 讀日期、時間、時刻與是否帶時間
//	  Then 日期為 YYYY-MM-DD；時間只有帶時間時才有；時刻在 +08:00；只有日期的是當天 00:00
func Test_When_Parts(t *testing.T) {
	withClock, _ := ParseWhen("2026-11-06 09:05")
	dateOnly, _ := ParseWhen("2026-11-06")

	_, offset := withClock.Time().Zone()
	if withClock.Date() != "2026-11-06" || withClock.Clock() == nil || *withClock.Clock() != "09:05" || !withClock.HasClock() || offset != 8*3600 {
		t.Fatalf("with a clock: %v %v offset %d", withClock.Date(), withClock.Clock(), offset)
	}
	if dateOnly.Clock() != nil || dateOnly.HasClock() || dateOnly.Time().Hour() != 0 || dateOnly.String() != "2026-11-06" {
		t.Fatalf("date only: %v %v", dateOnly.Clock(), dateOnly.Time())
	}
}

// Feature: 待辦時間
//
//	Scenario: 由時刻建立 When，轉成台灣日期（go-time-model: Taiwan time only）
//	  Given UTC 時刻 2026-11-05 17:30:45
//	  When 以帶時間與不帶時間建立
//	  Then 帶時間的是台灣 2026-11-06 01:30（秒捨去）；不帶時間的只留台灣日期 2026-11-06
func Test_NewWhen_UsesTaiwanDate(t *testing.T) {
	instant := time.Date(2026, 11, 5, 17, 30, 45, 0, time.UTC)

	withClock, dateOnly := NewWhen(instant, true), NewWhen(instant, false)

	if withClock.String() != "2026-11-06 01:30" || dateOnly.String() != "2026-11-06" {
		t.Fatalf("with a clock %q, date only %q", withClock.String(), dateOnly.String())
	}
}

// Feature: 待辦時間
//
//	Scenario: 開始時間不可晚於期限；任一邊沒有時間時只比日期
//	  Given 各組開始與期限
//	  When 呼叫 After
//	  Then 日期較晚、或同日時間較晚才為真
func Test_When_After_Table(t *testing.T) {
	tests := []struct {
		name, start, due string
		want             bool
	}{
		{name: "later date", start: "2026-11-08", due: "2026-11-07 09:00", want: true},
		{name: "earlier date", start: "2026-11-06 23:00", due: "2026-11-07", want: false},
		{name: "same day later time", start: "2026-11-07 10:00", due: "2026-11-07 09:00", want: true},
		{name: "same day earlier time", start: "2026-11-07 08:00", due: "2026-11-07 09:00", want: false},
		{name: "same day without a time", start: "2026-11-07 10:00", due: "2026-11-07", want: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			start, _ := ParseWhen(testCase.start)
			due, _ := ParseWhen(testCase.due)

			if got := start.After(due); got != testCase.want {
				t.Fatalf("%q.After(%q) = %v", testCase.start, testCase.due, got)
			}
		})
	}
}

// Feature: 轉為進行中自動填開始時間（go-time-model: Taiwan time only）
//
//	Scenario: 從其他狀態變成 doing 且開始時間為空或晚於現在時填入台灣時間的分鐘
//	  Given 時刻 2026-11-05 17:00 UTC
//	  When 呼叫 StartWhenBecomingDoing
//	  Then 只有「變成 doing 且開始時間為空或晚於現在」時填 2026-11-06 01:00；其餘維持原值
func Test_StartWhenBecomingDoing_Table(t *testing.T) {
	now := time.Date(2026, 11, 5, 17, 0, 0, 0, time.UTC)
	existing, _ := ParseWhen("2026-11-01")
	earlier, _ := ParseWhen("2026-11-01 08:00")
	sameDay, _ := ParseWhen("2026-11-06")
	laterToday, _ := ParseWhen("2026-11-06 14:00")
	tomorrow, _ := ParseWhen("2026-11-07")
	tests := []struct {
		name           string
		previous, next string
		start          *When
		want           string
	}{
		{name: "open to doing fills", previous: "open", next: "doing", want: "2026-11-06 01:00"},
		{name: "already has a start", previous: "open", next: "doing", start: &existing, want: "2026-11-01"},
		{name: "doing to doing keeps empty", previous: "doing", next: "doing"},
		{name: "start of today without time is kept", previous: "open", next: "doing", start: &sameDay, want: "2026-11-06"},
		{name: "start later today is replaced", previous: "open", next: "doing", start: &laterToday, want: "2026-11-06 01:00"},
		{name: "start tomorrow is replaced", previous: "done", next: "doing", start: &tomorrow, want: "2026-11-06 01:00"},
		{name: "doing to doing keeps a later start", previous: "doing", next: "doing", start: &tomorrow, want: "2026-11-07"},
		{name: "leaving doing keeps the start", previous: "doing", next: "done", start: &earlier, want: "2026-11-01 08:00"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := StartWhenBecomingDoing(testCase.previous, testCase.next, testCase.start, now)

			if (got == nil) != (testCase.want == "") || (got != nil && got.String() != testCase.want) {
				t.Fatalf("StartWhenBecomingDoing = %v, want %q", got, testCase.want)
			}
		})
	}
}
