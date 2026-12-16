package reminder_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/domain/reminder"
	settingsdomain "telebrain/domain/settings"

	"pkg/taipei"
)

// moment is a time on 2026-12-07 in Taiwan.
func moment(hour, minute int) time.Time {
	return time.Date(2026, 12, 7, hour, minute, 0, 0, taipei.Location)
}

func withHours(hours string) settingsdomain.Config {
	config := settingsdomain.NewFirstRunConfig()
	if hours == "" {
		config.Heartbeat.ActiveHours = nil
		return config
	}
	config.Heartbeat.ActiveHours = &hours
	return config
}

// Feature: 共用提醒投遞層
//
//	Scenario: 提醒時段取心跳的作用時段，開始含、結束不含；沒設時段整天都可發
//	  Given 各種作用時段
//	  When 問某一刻是否在提醒時段內
//	  Then 08:00 起算、21:00 不算；跨夜時段照算；沒設時段一律可發
//
// spectra-scenario: reminder-delivery / No window sends all day
func Test_Open_FollowsTheActiveHours(t *testing.T) {
	cases := []struct {
		name  string
		hours string
		at    time.Time
		want  bool
	}{
		{"before the opening", "08:00-21:00", moment(7, 59), false},
		{"at the opening", "08:00-21:00", moment(8, 0), true},
		{"before the end", "08:00-21:00", moment(20, 59), true},
		{"at the end", "08:00-21:00", moment(21, 0), false},
		{"overnight late", "22:00-06:00", moment(23, 0), true},
		{"overnight day", "22:00-06:00", moment(12, 0), false},
		{"no hours", "", moment(3, 0), true},
		{"unreadable hours", "whenever", moment(3, 0), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := reminder.Open(withHours(tc.hours), tc.at); got != tc.want {
				t.Fatalf("Open = %v, want %v", got, tc.want)
			}
		})
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 同一件事四小時內只從一個來源提醒
//	  Given Advice 推送在 10:00 提醒過 advice:7，心跳自己在 10:00 提醒過 todo:3
//	  When 心跳在 13:59 和 14:00 問別的來源最近提醒過什麼
//	  Then 13:59 有 advice:7、沒有心跳自己的 todo:3；14:00 起 advice:7 不算了
//
// spectra-scenario: reminder-delivery / Four hours later the subject may be reminded again
func Test_RecentFromOthers_CountsFourHoursFromOtherSources(t *testing.T) {
	notices := []reminder.Notice{
		{Subject: reminder.AdviceSubject(7), Source: reminder.Advice, At: moment(10, 0)},
		{Subject: reminder.TodoSubject(3), Source: reminder.Heartbeat, At: moment(10, 0)},
	}
	cases := []struct {
		at   time.Time
		want []string
	}{
		{moment(13, 59), []string{"advice:7"}},
		{moment(14, 0), nil},
	}
	for _, tc := range cases {
		recent := reminder.RecentFromOthers(notices, reminder.Heartbeat, tc.at)
		var got []string
		for subject := range recent {
			got = append(got, subject)
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("at %s recent %v, want %v", tc.at.Format("15:04"), got, tc.want)
		}
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 留著的純文字通知合成一則訊息
//	  Given 三則留著的通知，第二則帶暫停按鈕
//	  When 合成上限夠大的訊息
//	  Then 一則訊息、開頭是安靜時段標題、依序帶三則內容、有暫停按鈕、帶全部的對象
//
// spectra-scenario: reminder-delivery / Night notices of automatic asking arrive together
func Test_Combine_PutsHeldNoticesInOneMessage(t *testing.T) {
	held := []reminder.Held{
		{ID: 1, Text: "第一則", Subjects: []string{"advice:1"}},
		{ID: 2, Text: "第二則", Pause: true},
		{ID: 3, Text: "第三則", Subjects: []string{"advice:3"}},
	}

	messages := reminder.Combine(held, 4096)

	if len(messages) != 1 {
		t.Fatalf("messages %d", len(messages))
	}
	message := messages[0]
	if !strings.HasPrefix(message.Text, "🌙") || !strings.Contains(message.Text, "第一則\n\n第二則\n\n第三則") || !message.Pause ||
		!slices.Equal(message.IDs, []int64{1, 2, 3}) || !slices.Equal(message.Subjects, []string{"advice:1", "advice:3"}) {
		t.Fatalf("message %+v", message)
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 放不下的通知分成多則訊息，只有第一則有標題
//	  Given 兩則各 30 字的留著通知
//	  When 用 50 字上限合成
//	  Then 兩則訊息，第二則沒有標題，暫停按鈕只跟著帶它的那則
func Test_Combine_SplitsWhatDoesNotFit(t *testing.T) {
	long := strings.Repeat("字", 30)
	held := []reminder.Held{{ID: 1, Text: long}, {ID: 2, Text: long, Pause: true}}

	messages := reminder.Combine(held, 50)

	if len(messages) != 2 || messages[1].Text != long || messages[0].Pause || !messages[1].Pause ||
		!slices.Equal(messages[0].IDs, []int64{1}) || !slices.Equal(messages[1].IDs, []int64{2}) {
		t.Fatalf("messages %+v", messages)
	}
	for _, message := range messages {
		if length := len([]rune(message.Text)); length > 50 {
			t.Fatalf("message of %d characters", length)
		}
	}
}

// Feature: 共用提醒投遞層
//
//	Scenario: 對象以空白分隔存成一欄，讀回一樣
//	  When 存再讀 advice:1 與 message:-100::5
//	  Then 讀回原本的兩個對象；空字串讀回沒有對象
func Test_Subjects_RoundTrip(t *testing.T) {
	subjects := []string{reminder.AdviceSubject(1), reminder.MessageSubject(-100, "", 5)}
	if got := reminder.SplitSubjects(reminder.JoinSubjects(subjects)); !slices.Equal(got, subjects) {
		t.Fatalf("round trip %v", got)
	}
	if got := reminder.SplitSubjects(""); len(got) != 0 {
		t.Fatalf("empty %v", got)
	}
}
