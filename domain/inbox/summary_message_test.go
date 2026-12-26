package inbox

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func summaryWindow() (time.Time, time.Time) {
	zone := time.FixedZone("+08", 8*3600)
	return time.Date(2026, 12, 26, 8, 0, 0, 0, zone), time.Date(2026, 12, 26, 12, 30, 0, 0, zone).UTC()
}

// Feature: 群組摘要訊息
//
//	Scenario: 兩個群組合成一則，第一行是時段；話題名稱接在群組後面；沒有內容的群組不列；標題裡的角括號與換行拿掉
//	  Given 12-26 08:00 到 12:30，設計群、客戶群的話題「上線」、一個沒有內容的群組
//	  When 組成訊息
//	  Then 一則，內容依序是時段、兩個群組與各自的行
//
//	Scenario: 每個群組都沒有內容時沒有訊息
//	  Given 兩個沒有行的群組
//	  When 組成訊息
//	  Then 一則都沒有
//
// spectra-scenario: telegram-home-topics / Two groups in one message
// spectra-scenario: telegram-home-topics / Nothing to say
func Test_SummaryMessages_TellEveryGroupWithLines(t *testing.T) {
	start, end := summaryWindow()
	topic := "上線\n第二行"

	messages := SummaryMessages(start, end, []SummarySection{
		{ChatTitle: "設計群", Lines: []string{"logo 定稿", "週四給檔"}}, {ChatTitle: "安靜群"}, {ChatTitle: "<客戶群>", ThreadTitle: &topic, Lines: []string{"週五開會"}},
	}, 4096)
	nothing := SummaryMessages(start, end, []SummarySection{{ChatTitle: "安靜群"}, {ChatTitle: "設計群"}}, 4096)

	want := "群組摘要 12-26 08:00–12:30\n\n【設計群】\n・logo 定稿\n・週四給檔\n\n【客戶群／上線 第二行】\n・週五開會"
	if !slices.Equal(messages, []string{want}) || len(nothing) != 0 {
		t.Fatalf("messages %q, nothing %q", messages, nothing)
	}
}

// Feature: 群組摘要訊息
//
//	Scenario: 太長時從兩個群組之間切開；單一群組就超過上限時截短
//	  Given 三個各約 60 字的群組，上限 100；另一個 300 字的群組
//	  When 組成訊息
//	  Then 每則都不超過上限、每個群組完整地在其中一則、只有第一則有時段；過長的那則以 … 結尾
//
// spectra-scenario: telegram-home-topics / Two groups in one message
func Test_SummaryMessages_SplitBetweenGroups(t *testing.T) {
	start, end := summaryWindow()
	var sections []SummarySection
	for _, name := range []string{"甲群", "乙群", "丙群"} {
		sections = append(sections, SummarySection{ChatTitle: name, Lines: []string{strings.Repeat(name[:3], 50) + "完"}})
	}

	messages := SummaryMessages(start, end, sections, 100)
	long := SummaryMessages(start, end, []SummarySection{{ChatTitle: "大群", Lines: []string{strings.Repeat("😀", 150)}}}, 100)

	if len(messages) != 3 || !strings.HasPrefix(messages[0], "群組摘要 ") || strings.Contains(messages[1], "群組摘要 ") {
		t.Fatalf("messages %q", messages)
	}
	for index, message := range messages {
		if textUnits(message) > 100 || !strings.HasSuffix(message, "完") || !strings.Contains(message, "【"+sections[index].ChatTitle+"】") {
			t.Errorf("message %d is %q", index, message)
		}
	}
	if len(long) != 1 || textUnits(long[0]) > 100 || !strings.HasSuffix(long[0], "😀…") {
		t.Fatalf("long %q", long)
	}
}
