package studio_test

import (
	"fmt"
	"strings"
	"testing"

	"telebrain/domain/studio"
)

// Feature: 決定通知的內容
//
//	Scenario: 一項時按鈕開那一項，好幾項時開清單，超過五項只列五項；沒有 Mini App 就指到控制台；都沒有了只剩一句
//	  Given 0、1、2、7 項決定，名稱與問題裡有換行和標籤
//	  When 算出通知的內容，有與沒有 Mini App 的網址
//	  Then 文字與按鈕照規格，每項一行，沒有角括號
//
// spectra-scenario: studio-decisions / First decision
// spectra-scenario: studio-decisions / Another decision while one waits
// spectra-scenario: studio-decisions / Last decision is answered
// spectra-scenario: studio-decisions / Mini App is off
// spectra-scenario: studio-decisions / Seven decisions
func Test_DecisionView(t *testing.T) {
	const address = "https://tb.example.com"
	waiting := func(count int) []studio.Decision {
		decisions := make([]studio.Decision, count)
		for index := range decisions {
			decisions[index] = studio.Decision{ID: int64(501 + index), StudioName: "官網改版", Task: studio.Task{Question: fmt.Sprintf("第 %d 題？", index+1)}}
		}
		return decisions
	}
	forged := []studio.Decision{{ID: 501, StudioName: "官網\n改版", Task: studio.Task{Question: "要用\r\n<b>哪一張</b>？"}}}
	open := func(suffix string) string { return address + "?open=studio" + suffix }

	for name, one := range map[string]struct {
		decisions []studio.Decision
		address   string
		want      string
		button    *studio.NoticeButton
	}{
		"none":        {waiting(0), address, "目前沒有工作室的決定在等你", nil},
		"one":         {waiting(1), address, "工作室有 1 項決定在等你\n官網改版：第 1 題？", &studio.NoticeButton{Label: "去 Mini App 處理", URL: open("/501")}},
		"two":         {waiting(2), address, "工作室有 2 項決定在等你\n官網改版：第 1 題？\n官網改版：第 2 題？", &studio.NoticeButton{Label: "去 Mini App 處理（2 項）", URL: open("")}},
		"no Mini App": {waiting(1), "", "工作室有 1 項決定在等你\n官網改版：第 1 題？\n到控制台的「工作室」處理", nil},
		"forged":      {forged, address, "工作室有 1 項決定在等你\n官網 改版：要用 b哪一張/b？", &studio.NoticeButton{Label: "去 Mini App 處理", URL: open("/501")}},
	} {
		view := studio.DecisionView(one.decisions, one.address)
		if want := (studio.NoticeView{Text: one.want, Button: one.button}); !view.Equal(want) {
			t.Errorf("%s: %+v, want %+v", name, view, want)
		}
	}
	seven := studio.DecisionView(waiting(7), address)
	lines := strings.Split(seven.Text, "\n")
	if len(lines) != 7 || lines[0] != "工作室有 7 項決定在等你" || lines[5] != "官網改版：第 5 題？" || lines[6] != "還有 2 項" || seven.Button.Label != "去 Mini App 處理（7 項）" {
		t.Errorf("seven: %q %+v", seven.Text, seven.Button)
	}
	if studio.DecisionView(waiting(1), address).Equal(studio.DecisionView(waiting(1), "")) || studio.DecisionView(waiting(1), address).Equal(studio.DecisionView(waiting(1), address+"/x")) {
		t.Error("views with another button are equal")
	}
}
