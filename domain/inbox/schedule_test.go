package inbox_test

import (
	"errors"
	"testing"
	"time"

	"telebrain/domain/inbox"
)

var taipei = time.FixedZone("+08", 8*3600)

func local(value string) time.Time {
	parsed, err := time.ParseInLocation("2006-01-02 15:04:05", value, taipei)
	if err != nil {
		panic(err)
	}
	return parsed
}

func localPointer(value string) *time.Time {
	parsed := local(value)
	return &parsed
}

var defaultTimes = []string{"12:30", "20:00"}

// Feature: 收件匣 digest 視窗
//
//	Scenario: 到期的 digest 視窗：沒有上次紀錄時只看今天已過的最早時刻，有上次紀錄時補最早尚未完成的時刻；沒到期回 nil（go-inbox-candidates: Digest and inbox API parity）
//	  Given 預設時刻 12:30、20:00，台灣時間，各種 now 與上次結束時間
//	  When 計算到期視窗
//	  Then 視窗起訖與 period_id 依 Rust 規則：起點是上次結束或前一個時刻，period_id 為 結束日-起 HHmm-迄 HHmm
func Test_DueWindow_Table(t *testing.T) {
	tests := []struct {
		name      string
		now       string
		last      *time.Time
		wantStart string
		wantEnd   string
		wantID    string
		wantNone  bool
	}{
		{name: "first run after the noon slot", now: "2026-11-22 13:00:00", wantStart: "2026-11-21 20:00:00", wantEnd: "2026-11-22 12:30:00", wantID: "20261122-2000-1230"},
		{name: "first run before any slot of the day", now: "2026-11-22 09:00:00", wantNone: true},
		{name: "caught up from the last end", now: "2026-11-22 21:00:00", last: localPointer("2026-11-22 12:30:00"), wantStart: "2026-11-22 12:30:00", wantEnd: "2026-11-22 20:00:00", wantID: "20261122-1230-2000"},
		{name: "oldest missed slot first", now: "2026-11-23 13:00:00", last: localPointer("2026-11-22 12:30:00"), wantStart: "2026-11-22 12:30:00", wantEnd: "2026-11-22 20:00:00", wantID: "20261122-1230-2000"},
		{name: "nothing after the last end yet", now: "2026-11-22 15:00:00", last: localPointer("2026-11-22 12:30:00"), wantNone: true},
		{name: "exactly on the slot", now: "2026-11-22 12:30:00", wantStart: "2026-11-21 20:00:00", wantEnd: "2026-11-22 12:30:00", wantID: "20261122-2000-1230"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			window, err := inbox.DueWindow(local(testCase.now), defaultTimes, testCase.last, nil)

			if err != nil {
				t.Fatal(err)
			}
			if testCase.wantNone {
				if window != nil {
					t.Fatalf("window = %+v, want none", window)
				}
				return
			}
			if window == nil || !window.Start.Equal(local(testCase.wantStart)) || !window.End.Equal(local(testCase.wantEnd)) || window.PeriodID != testCase.wantID {
				t.Fatalf("window = %+v, want %s → %s (%s)", window, testCase.wantStart, testCase.wantEnd, testCase.wantID)
			}
		})
	}
}

// Feature: 收件匣 digest 視窗
//
//	Scenario: 強制視窗：結束於現在；起點是上次結束，沒有上次時是現在之前的最近一個時刻（嚴格早於，沒有則前一天最後一個時刻）；現在不晚於上次結束時失敗（go-inbox-candidates: Digest and inbox API parity）
//	  Given 預設時刻與不同的 now 和上次結束時間
//	  When 計算強制視窗
//	  Then 起訖、period_id 與錯誤如上
func Test_ForceWindow_Table(t *testing.T) {
	tests := []struct {
		name      string
		now       string
		last      *time.Time
		wantStart string
		wantID    string
		wantErr   error
	}{
		{name: "after the noon slot", now: "2026-11-22 14:20:00", wantStart: "2026-11-22 12:30:00", wantID: "20261122-1230-1420"},
		{name: "before the first slot", now: "2026-11-22 03:30:00", wantStart: "2026-11-21 20:00:00", wantID: "20261122-2000-0330"},
		{name: "exactly on a slot starts at the previous one", now: "2026-11-22 12:30:00", wantStart: "2026-11-21 20:00:00", wantID: "20261122-2000-1230"},
		{name: "seconds past a slot", now: "2026-11-22 12:30:30", wantStart: "2026-11-22 12:30:00", wantID: "20261122-1230-1230"},
		{name: "from the last end", now: "2026-11-22 14:20:00", last: localPointer("2026-11-22 09:00:00"), wantStart: "2026-11-22 09:00:00", wantID: "20261122-0900-1420"},
		{name: "clock behind the last end", now: "2026-11-22 08:00:00", last: localPointer("2026-11-22 09:00:00"), wantErr: inbox.ErrNotAfterLast},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			window, err := inbox.ForceWindow(local(testCase.now), defaultTimes, testCase.last)

			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("err = %v, want %v", err, testCase.wantErr)
			}
			if testCase.wantErr == nil && (!window.Start.Equal(local(testCase.wantStart)) || !window.End.Equal(local(testCase.now)) || window.PeriodID != testCase.wantID) {
				t.Fatalf("window = %+v, want start %s (%s)", window, testCase.wantStart, testCase.wantID)
			}
		})
	}
}

// Feature: 收件匣 digest 視窗
//
//	Scenario: 沒有合法時刻回錯誤；時刻可寫 H:MM，重複與非法的項目被忽略（go-inbox-candidates: Digest and inbox API parity）
//	  Given 只有非法項目的時刻列表；含重複與非法項目的列表
//	  When 計算視窗
//	  Then 前者回 ErrNoValidTimes；後者以 9:00 與 18:00 兩個時刻運算
func Test_Window_InvalidConfiguration(t *testing.T) {
	now := local("2026-11-22 14:00:00")

	_, timesErr := inbox.ForceWindow(now, []string{"25:00", "noon", ""}, nil)
	window, err := inbox.ForceWindow(now, []string{" 9:00", "18:00", "9:00", "x"}, nil)

	if !errors.Is(timesErr, inbox.ErrNoValidTimes) || err != nil || !window.Start.Equal(local("2026-11-22 09:00:00")) {
		t.Fatalf("errors %v / %v, window %+v", timesErr, err, window)
	}
}

// Feature: 收件匣 digest 視窗
//
//	Scenario: 下一次 digest 時刻：今天尚未到的最早時刻，否則明天最早的；沒有設定為 nil（go-inbox-candidates: Digest and inbox API parity）
//	  Given 預設時刻與不同的 now
//	  When 計算下一次時刻
//	  Then 12:30、20:00、隔天 12:30；無效設定為 nil
func Test_NextDigestTime(t *testing.T) {
	morning := inbox.NextDigestTime(local("2026-11-22 09:00:00"), defaultTimes)
	evening := inbox.NextDigestTime(local("2026-11-22 13:00:00"), defaultTimes)
	tomorrow := inbox.NextDigestTime(local("2026-11-22 21:00:00"), defaultTimes)
	onTheSlot := inbox.NextDigestTime(local("2026-11-22 12:30:00"), defaultTimes)

	if morning == nil || !morning.Equal(local("2026-11-22 12:30:00")) || evening == nil || !evening.Equal(local("2026-11-22 20:00:00")) ||
		tomorrow == nil || !tomorrow.Equal(local("2026-11-23 12:30:00")) || onTheSlot == nil || !onTheSlot.Equal(local("2026-11-22 20:00:00")) {
		t.Fatalf("next: %v %v %v %v", morning, evening, tomorrow, onTheSlot)
	}
	if inbox.NextDigestTime(local("2026-11-22 09:00:00"), []string{"x"}) != nil {
		t.Fatal("invalid configuration gave a next time")
	}
}

// Feature: 收件匣 digest 視窗
//
//	Scenario: 從沒跑過摘要時，前一天落在提醒時段外的時刻在時段開始時補跑，先於當天的時刻；時段內的不補、沒設時段與有上次紀錄時不變（reminder-delivery: First digest ever waits for the opening too）
//	  Given 提醒時段 08:00–21:00，各種摘要時刻與 now、沒跑過摘要
//	  When 計算到期視窗
//	  Then 如各列：最早的前一天時段外時刻先到期，視窗起點是它前一個時刻，先於當天已過的時刻
//
// spectra-scenario: reminder-delivery / First digest ever waits for the opening too
func Test_DueWindow_FirstDigestEverWaitsForTheOpening_Table(t *testing.T) {
	hours := func(moment time.Time) bool { return moment.In(taipei).Hour() < 8 || moment.In(taipei).Hour() >= 21 }
	tests := []struct {
		name      string
		times     []string
		now       string
		last      *time.Time
		closed    func(time.Time) bool
		wantStart string
		wantEnd   string
		wantNone  bool
	}{
		{name: "the slot of yesterday outside the hours", times: []string{"22:00"}, now: "2026-11-22 08:00:00", closed: hours, wantStart: "2026-11-20 22:00:00", wantEnd: "2026-11-21 22:00:00"},
		{name: "two slots of yesterday outside the hours, the earlier first", times: []string{"07:00", "22:00"}, now: "2026-11-22 08:00:00", closed: hours, wantStart: "2026-11-20 22:00:00", wantEnd: "2026-11-21 07:00:00"},
		{name: "the slot of yesterday inside the hours is not caught up", times: []string{"12:30"}, now: "2026-11-22 09:00:00", closed: hours, wantNone: true},
		{name: "no hours leave it as it was", times: []string{"22:00"}, now: "2026-11-22 08:00:00", wantNone: true},
		{name: "the slot of yesterday comes before the slot of today that passed", times: []string{"07:00"}, now: "2026-11-22 08:00:00", closed: hours, wantStart: "2026-11-20 07:00:00", wantEnd: "2026-11-21 07:00:00"},
		{name: "a last digest keeps the old way", times: []string{"22:00"}, now: "2026-11-22 08:00:00", last: localPointer("2026-11-21 08:30:00"), closed: hours, wantStart: "2026-11-21 08:30:00", wantEnd: "2026-11-21 22:00:00"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			window, err := inbox.DueWindow(local(testCase.now), testCase.times, testCase.last, testCase.closed)

			if err != nil {
				t.Fatal(err)
			}
			if testCase.wantNone {
				if window != nil {
					t.Fatalf("window = %+v, want none", window)
				}
				return
			}
			if window == nil || !window.Start.Equal(local(testCase.wantStart)) || !window.End.Equal(local(testCase.wantEnd)) {
				t.Fatalf("window = %+v, want %s → %s", window, testCase.wantStart, testCase.wantEnd)
			}
		})
	}
}
