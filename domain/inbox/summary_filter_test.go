package inbox

import "testing"

// Feature: 收件匣摘要篩選
//
//	Scenario: 時段日期取 period_id 開頭 8 位數字；有日期範圍時，開頭不是日期的 period_id 不算符合；沒有範圍時都符合
//	  Given 各種 period_id 與日期範圍
//	  When 比對
//	  Then 範圍兩端都含；壞掉的 period_id 只有在沒有範圍時符合
func Test_SummaryFilter_MatchesPeriod(t *testing.T) {
	cases := []struct {
		filter SummaryFilter
		period string
		want   bool
	}{
		{SummaryFilter{}, "x", true},
		{SummaryFilter{Since: "20261219"}, "20261219-0800-1230", true},
		{SummaryFilter{Since: "20261219"}, "20261218-2000-0800", false},
		{SummaryFilter{Until: "20261219"}, "20261219-2000-2359", true},
		{SummaryFilter{Until: "20261219"}, "20261220-0000-0800", false},
		{SummaryFilter{Since: "20261219"}, "2026121-0800", false},
		{SummaryFilter{Since: "20261219"}, "2026121x-0800-1230", false},
	}
	for _, test := range cases {
		if got := test.filter.MatchesPeriod(test.period); got != test.want {
			t.Errorf("%+v %q: got %v", test.filter, test.period, got)
		}
	}
}

// Feature: 收件匣摘要篩選
//
//	Scenario: 聊天標題比對不分大小寫、去掉前後空白，比對的是去掉角括號後的標題；空白的條件等於沒有條件
//	  Given 標題「<Design> Team」
//	  When 用「 design team」「<design>」「  」「行銷」比對
//	  Then 前三個符合，「行銷」不符合
func Test_SummaryFilter_MatchesTitles(t *testing.T) {
	titles := []string{"其他", "<Design> Team"}
	for query, want := range map[string]bool{" design team": true, "design": true, "  ": true, "行銷": false, "<design>": false} {
		if got := (SummaryFilter{ChatTitle: query}).MatchesTitles(titles); got != want {
			t.Errorf("%q: got %v", query, got)
		}
	}
}
