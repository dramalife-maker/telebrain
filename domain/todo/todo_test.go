package todo

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func pointerTo(value string) *string { return &value }

// Feature: 待辦標題
//
//	Scenario: 標題去空白、不可空白、最多 200 字（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 各種標題
//	  When 呼叫 CleanTitle
//	  Then 回傳去空白的標題，或對應的錯誤
func Test_CleanTitle_Table(t *testing.T) {
	tests := []struct {
		name    string
		title   string
		want    string
		wantErr error
	}{
		{name: "trims", title: "  買牛奶  ", want: "買牛奶"},
		{name: "blank", title: "   ", wantErr: ErrBlankTitle},
		{name: "exactly 200 characters", title: strings.Repeat("字", 200), want: strings.Repeat("字", 200)},
		{name: "201 characters", title: strings.Repeat("字", 201), wantErr: ErrTitleTooLong},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := CleanTitle(testCase.title)

			if !errors.Is(err, testCase.wantErr) || got != testCase.want {
				t.Fatalf("CleanTitle = %q, %v", got, err)
			}
		})
	}
}

// Feature: 待辦時間
//
//	Scenario: 只接受真實存在的 YYYY-MM-DD 或 YYYY-MM-DD HH:MM
//	  Given 各種字串
//	  When 呼叫 NormalizeWhen
//	  Then 合法的回傳去空白的值，空白視為未排，不合法回 ErrBadDate
func Test_NormalizeWhen_Table(t *testing.T) {
	tests := []struct {
		name    string
		input   *string
		want    *string
		wantErr error
	}{
		{name: "nil", input: nil, want: nil},
		{name: "blank", input: pointerTo("  "), want: nil},
		{name: "date", input: pointerTo(" 2026-11-07 "), want: pointerTo("2026-11-07")},
		{name: "date and time", input: pointerTo("2026-11-07 09:30"), want: pointerTo("2026-11-07 09:30")},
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
			if (got == nil) != (testCase.want == nil) || (got != nil && *got != *testCase.want) {
				t.Fatalf("NormalizeWhen = %v, want %v", got, testCase.want)
			}
		})
	}
}

// Feature: 待辦時間
//
//	Scenario: 拆出日期與時間（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 各種 due_at 字串
//	  When 呼叫 SplitWhen
//	  Then 合法的拆成日期與（可選的）時間；不合法或空白都回 nil、nil
func Test_SplitWhen_Table(t *testing.T) {
	tests := []struct {
		input    string
		wantDate string
		wantTime string
	}{
		{input: "2026-11-06 09:00", wantDate: "2026-11-06", wantTime: "09:00"},
		{input: "2026-11-06", wantDate: "2026-11-06"},
		{input: "  ", wantDate: ""},
		{input: "next Friday", wantDate: ""},
	}
	for _, testCase := range tests {
		t.Run(testCase.input, func(t *testing.T) {
			date, clock := SplitWhen(testCase.input)

			gotDate, gotTime := "", ""
			if date != nil {
				gotDate = *date
			}
			if clock != nil {
				gotTime = *clock
			}
			if gotDate != testCase.wantDate || gotTime != testCase.wantTime {
				t.Fatalf("SplitWhen = %q %q", gotDate, gotTime)
			}
		})
	}
}

// Feature: 待辦時間
//
//	Scenario: 開始時間不可晚於期限；任一邊沒有時間時只比日期
//	  Given 各組開始與期限
//	  When 呼叫 StartAfterDue
//	  Then 日期較晚、或同日時間較晚才為真
func Test_StartAfterDue_Table(t *testing.T) {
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
			if got := StartAfterDue(testCase.start, testCase.due); got != testCase.want {
				t.Fatalf("StartAfterDue(%q, %q) = %v", testCase.start, testCase.due, got)
			}
		})
	}
}

// Feature: 轉為進行中自動填開始時間（go-todos-mcp-events: Todo and todo type API parity）
//
//	Scenario: 從其他狀態變成 doing 且開始時間為空時填入本地分鐘
//	  Given 時鐘 2026-11-05 17:00 UTC 與 Asia/Taipei
//	  When 呼叫 StartWhenBecomingDoing
//	  Then 只有「變成 doing 且開始時間為空」時填 2026-11-06 01:00；其餘維持原值
func Test_StartWhenBecomingDoing_Table(t *testing.T) {
	clock := Clock{Timezone: "Asia/Taipei", Now: time.Date(2026, 11, 5, 17, 0, 0, 0, time.UTC)}
	tests := []struct {
		name           string
		previous, next string
		start          *string
		want           *string
	}{
		{name: "open to doing fills", previous: "open", next: "doing", want: pointerTo("2026-11-06 01:00")},
		{name: "already has a start", previous: "open", next: "doing", start: pointerTo("2026-11-01"), want: pointerTo("2026-11-01")},
		{name: "doing to doing keeps empty", previous: "doing", next: "doing", want: nil},
		{name: "leaving doing keeps the start", previous: "doing", next: "done", start: pointerTo("2026-11-01 08:00"), want: pointerTo("2026-11-01 08:00")},
		{name: "blank start counts as empty", previous: "open", next: "doing", start: pointerTo("  "), want: pointerTo("2026-11-06 01:00")},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := StartWhenBecomingDoing(testCase.previous, testCase.next, testCase.start, clock)

			if err != nil || (got == nil) != (testCase.want == nil) || (got != nil && *got != *testCase.want) {
				t.Fatalf("StartWhenBecomingDoing = %v, %v; want %v", got, err, testCase.want)
			}
		})
	}
	if _, err := StartWhenBecomingDoing("open", "doing", nil, Clock{Timezone: "Nowhere/City", Now: clock.Now}); !errors.Is(err, ErrBadTimezone) {
		t.Fatalf("unknown timezone error = %v", err)
	}
}

// Feature: 待辦參數
//
//	Scenario: 合併參數 patch（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 既有參數與 patch
//	  When 呼叫 MergeParams
//	  Then 空字串刪除該鍵；超過 500 字的值或超過 20 個鍵回錯誤
func Test_MergeParams_Table(t *testing.T) {
	tooMany := map[string]string{}
	for index := range 21 {
		tooMany[string(rune('a'+index))] = "v"
	}
	tests := []struct {
		name    string
		current *string
		patch   map[string]string
		want    map[string]string
		wantErr error
	}{
		{name: "adds to nothing", patch: map[string]string{"a": "1"}, want: map[string]string{"a": "1"}},
		{name: "overwrites and keeps others", current: pointerTo(`{"a":"1","b":"2"}`), patch: map[string]string{"a": "9"}, want: map[string]string{"a": "9", "b": "2"}},
		{name: "empty value deletes the key", current: pointerTo(`{"a":"1","b":"2"}`), patch: map[string]string{"a": ""}, want: map[string]string{"b": "2"}},
		{name: "unparsable current starts over", current: pointerTo("not json"), patch: map[string]string{"a": "1"}, want: map[string]string{"a": "1"}},
		{name: "value of 501 characters", patch: map[string]string{"a": strings.Repeat("x", 501)}, wantErr: ErrParamValueTooLong},
		{name: "value of 500 characters", patch: map[string]string{"a": strings.Repeat("x", 500)}, want: map[string]string{"a": strings.Repeat("x", 500)}},
		{name: "21 keys", patch: tooMany, wantErr: ErrTooManyParams},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := MergeParams(testCase.current, testCase.patch)

			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("error = %v, want %v", err, testCase.wantErr)
			}
			if testCase.wantErr == nil && !equalStringMaps(got, testCase.want) {
				t.Fatalf("MergeParams = %v, want %v", got, testCase.want)
			}
		})
	}
}

func equalStringMaps(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

// Feature: 待辦顯示標題
//
//	Scenario: 標題為空時改用內文
//	  Given 有或沒有標題的待辦
//	  When 呼叫 DisplayTitle
//	  Then 有標題用標題，否則用內文
func Test_Todo_DisplayTitle_FallsBackToContent(t *testing.T) {
	if got := (Todo{Title: " 標題 ", Content: "內文"}).DisplayTitle(); got != "標題" {
		t.Fatalf("with title: %q", got)
	}
	if got := (Todo{Title: "  ", Content: "內文"}).DisplayTitle(); got != "內文" {
		t.Fatalf("without title: %q", got)
	}
}
