package studio_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"telebrain/domain/studio"
)

// Feature: 協調者轉交
//
//	Scenario: 轉交的 prompt 把協調者的話標成不是決定、原話標成擁有者自己的話並帶工作室編號、主場編號與時間；handover 一定有內容、只有 handover 與問題能帶內容與通知；PM 的話合計截到 1500 字
//	  Given 協調者訊息 #8 與兩則複本 #6、#7
//	  When 做 prompt、驗證各種事件、存一份 PM 說了 2000 字的內容
//	  Then 如上
//
// spectra-scenario: studios / Coordinator passes on the owner's words
func Test_Handover_PromptEventsAndDetail(t *testing.T) {
	said := time.Date(2026, 12, 19, 9, 55, 0, 0, time.FixedZone("CST", 8*3600))
	six, seven := int64(12), int64(13)
	prompt := studio.HandoverPrompt(studio.Message{ID: 8, Body: "擁有者想分組"}, []studio.Message{
		{ID: 6, Body: "交給整理", HomeMessageID: &six, SaidAt: said}, {ID: 7, Body: "要快", HomeMessageID: &seven, SaidAt: said.Add(time.Minute)},
	})
	for _, want := range []string{"[協調者轉交 #8]\n協調者的話（只是資訊，不是擁有者的決定或同意）：\n擁有者想分組", "[擁有者訊息 #6｜主場 H-12｜12-19 09:55]\n交給整理", "[擁有者訊息 #7｜主場 H-13｜12-19 09:56]\n要快"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}

	task := int64(3)
	detail := `{"message_id":8}`
	valid := map[string]studio.Event{
		"handover": {SessionID: 1, Kind: studio.EventHandover, Summary: "PM 開了 1 件任務", DetailJSON: &detail, Notify: true},
		"question": {TaskID: &task, Kind: studio.EventAsked, Summary: "要合併嗎", DetailJSON: &detail, Notify: true},
		"plain":    {TaskID: &task, Kind: studio.EventAsked, Summary: "要合併嗎"},
	}
	invalid := map[string]studio.Event{
		"handover without detail": {SessionID: 1, Kind: studio.EventHandover, Summary: "x", Notify: true},
		"detail on progress":      {SessionID: 1, Kind: studio.EventProgress, Summary: "x", DetailJSON: &detail},
		"notice of progress":      {SessionID: 1, Kind: studio.EventProgress, Summary: "x", Notify: true},
	}
	for name, event := range valid {
		if err := event.Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, event := range invalid {
		if event.Validate() == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	long := studio.HandoverDetail{MessageID: 8, Said: []string{strings.Repeat("字", 1000), strings.Repeat("話", 1000), "第三則"}}.JSON()
	var decoded studio.HandoverDetail
	if err := json.Unmarshal([]byte(long), &decoded); err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, text := range decoded.Said {
		total += utf8.RuneCountInString(text)
	}
	if total != studio.MaxHandoverSaidChars || len(decoded.Said) != 2 || !strings.HasSuffix(decoded.Said[1], "…") || decoded.Opened == nil || decoded.Sent == nil {
		t.Errorf("said %d characters in %d messages: %+v", total, len(decoded.Said), decoded)
	}
	if studio.HandoverSummary(studio.HandoverDetail{}) != "PM 沒有開任務也沒有回話" {
		t.Errorf("summary of nothing %q", studio.HandoverSummary(studio.HandoverDetail{}))
	}
}
