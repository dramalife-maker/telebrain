package inbox_test

import (
	"fmt"
	"testing"

	domain "telebrain/domain/inbox"
	"telebrain/services/inbox"
)

func writeSummaries(t *testing.T, root inbox.Root, inputs ...inbox.SummaryInput) {
	t.Helper()
	for _, input := range inputs {
		if err := inbox.WriteSummary(root, input); err != nil {
			t.Fatal(err)
		}
	}
}

func periodsOf(entries []domain.SummaryEntry) []string {
	periods := make([]string, 0, len(entries))
	for _, entry := range entries {
		periods = append(periods, fmt.Sprintf("%d/%s", entry.ChatID, entry.PeriodID))
	}
	return periods
}

// Feature: 收件匣 digest
//
//	Scenario: 用聊天標題找摘要：不分大小寫、前後空白不算；聊天改過名時用舊名也找得到它全部的摘要；先篩再套上限，安靜的群組不會被熱鬧的群組擠掉
//	  Given 安靜的群組 -200 只有一份 12/10 的摘要「Design Team」；熱鬧的群組 -100 有 60 份較新的摘要；聊天 -300 舊名「舊專案」、新名「新專案」
//	  When 用「 design 」、「舊專案」、「群」篩選，上限 50
//	  Then 「 design 」只回 -200 那份，總數 1；「舊專案」回 -300 兩份，標題照檔案；「群」沒有符合
//
// spectra-scenario: inbox-digest / A quiet group is found by its title
// spectra-scenario: inbox-digest / A renamed group is found by its old title
func Test_Summaries_FiltersByChatTitle(t *testing.T) {
	root := inbox.Root(t.TempDir())
	writeSummaries(t, root,
		inbox.SummaryInput{ChatID: -200, ChatTitle: "Design Team", PeriodID: "20261210-0800-1230"},
		inbox.SummaryInput{ChatID: -300, ChatTitle: "舊專案", PeriodID: "20261211-0800-1230"},
		inbox.SummaryInput{ChatID: -300, ChatTitle: "新專案", PeriodID: "20261212-0800-1230"},
	)
	for day := range 30 {
		writeSummaries(t, root,
			inbox.SummaryInput{ChatID: -100, ChatTitle: "熱鬧", PeriodID: fmt.Sprintf("202612%02d-0800-1230", day+1)},
			inbox.SummaryInput{ChatID: -100, ChatTitle: "熱鬧", PeriodID: fmt.Sprintf("202612%02d-1230-2000", day+1)},
		)
	}
	summaries := inbox.NewSummaries(root)

	design, designTotal, designErr := summaries.List(domain.SummaryFilter{ChatTitle: " design "}, 50)
	renamed, _, renamedErr := summaries.List(domain.SummaryFilter{ChatTitle: "舊專案"}, 50)
	none, noneTotal, noneErr := summaries.List(domain.SummaryFilter{ChatTitle: "群"}, 50)

	if designErr != nil || renamedErr != nil || noneErr != nil {
		t.Fatal(designErr, renamedErr, noneErr)
	}
	if fmt.Sprint(periodsOf(design)) != "[-200/20261210-0800-1230]" || designTotal != 1 || design[0].ChatTitle != "Design Team" {
		t.Errorf("design %+v total %d", design, designTotal)
	}
	if fmt.Sprint(periodsOf(renamed)) != "[-300/20261212-0800-1230 -300/20261211-0800-1230]" || renamed[0].ChatTitle != "新專案" || renamed[1].ChatTitle != "舊專案" {
		t.Errorf("renamed %+v", renamed)
	}
	if len(none) != 0 || noneTotal != 0 {
		t.Errorf("none %+v total %d", none, noneTotal)
	}
}

// Feature: 收件匣 digest
//
//	Scenario: 用日期範圍列摘要：比對 period_id 開頭的日期（時段結束的那天），兩端都含；先篩再套上限並回總數；可和聊天標題一起用
//	  Given -100 在 12/18、12/19、12/20、12/22 各有摘要，-200 在 12/20 有一份
//	  When 列 12/19～12/20、只給 since 12/20 上限 1、只給 until 12/18、標題「工作」加 since 12/20
//	  Then 12/20 的兩份與 12/19 一份；since 12/20 上限 1 回 12/22 那份、總數 3；until 12/18 只回 12/18；標題加日期回 -100 的 12/22、12/20
//
// spectra-scenario: inbox-digest / A group found by its title within dates
func Test_Summaries_FiltersByDates(t *testing.T) {
	root := inbox.Root(t.TempDir())
	writeSummaries(t, root,
		inbox.SummaryInput{ChatID: -100, ChatTitle: "工作群", PeriodID: "20261218-1230-2000"},
		inbox.SummaryInput{ChatID: -100, ChatTitle: "工作群", PeriodID: "20261219-1230-2000"},
		inbox.SummaryInput{ChatID: -100, ChatTitle: "工作群", PeriodID: "20261220-0800-1230"},
		inbox.SummaryInput{ChatID: -100, ChatTitle: "工作群", PeriodID: "20261222-2000-0800"},
		inbox.SummaryInput{ChatID: -200, ChatTitle: "家人", PeriodID: "20261220-0800-1230"},
	)
	summaries := inbox.NewSummaries(root)

	between, _, betweenErr := summaries.List(domain.SummaryFilter{Since: "20261219", Until: "20261220"}, 50)
	since, sinceTotal, sinceErr := summaries.List(domain.SummaryFilter{Since: "20261220"}, 1)
	until, _, untilErr := summaries.List(domain.SummaryFilter{Until: "20261218"}, 50)
	titled, _, titledErr := summaries.List(domain.SummaryFilter{ChatTitle: "工作", Since: "20261220"}, 50)

	if betweenErr != nil || sinceErr != nil || untilErr != nil || titledErr != nil {
		t.Fatal(betweenErr, sinceErr, untilErr, titledErr)
	}
	if got := fmt.Sprint(periodsOf(between)); got != "[-200/20261220-0800-1230 -100/20261220-0800-1230 -100/20261219-1230-2000]" {
		t.Errorf("between %s", got)
	}
	if got := fmt.Sprint(periodsOf(since)); got != "[-100/20261222-2000-0800]" || sinceTotal != 3 {
		t.Errorf("since %s total %d", got, sinceTotal)
	}
	if got := fmt.Sprint(periodsOf(until)); got != "[-100/20261218-1230-2000]" {
		t.Errorf("until %s", got)
	}
	if got := fmt.Sprint(periodsOf(titled)); got != "[-100/20261222-2000-0800 -100/20261220-0800-1230]" {
		t.Errorf("titled %s", got)
	}
}
