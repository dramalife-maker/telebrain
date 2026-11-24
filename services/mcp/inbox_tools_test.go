package mcp

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"telebrain/application/userclient/unit_test/fake"
	settingsdomain "telebrain/domain/settings"
)

type digestFake struct{ text string }

func (runner digestFake) RunNow(context.Context) string { return runner.text }

type summariesFake struct {
	body string
	err  error
	got  struct {
		chat   int64
		thread *string
		period string
	}
}

func (reader *summariesFake) Read(chatID int64, threadID *string, periodID string) (string, error) {
	reader.got.chat, reader.got.thread, reader.got.period = chatID, threadID, periodID
	return reader.body, reader.err
}

func loadedSettings() *fake.Settings {
	return &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: settingsdomain.NewFirstRunConfig()}}
}

// Feature: inbox MCP 工具
//
//	Scenario: inbox_schedule_get 讀設定裡的時刻；尚未存設定時回預設並註明；設定壞掉或讀取失敗回錯誤文字（go-inbox-candidates: Digest and inbox API parity）
//	  Given 已存設定（12:30、20:00）、尚未存設定、設定無效、讀取失敗
//	  When 呼叫 inbox_schedule_get
//	  Then 回「digest_times: 12:30, 20:00」；「digest_times: 12:30, 20:00（尚未存設定，為預設）」；「錯誤：設定無法讀取：原因」；「錯誤：」加原因
func Test_InboxTools_ScheduleGet(t *testing.T) {
	loaded := loadedSettings()
	empty := &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}}
	invalid := &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateInvalid, Reason: "mcp.port 超出範圍"}}
	broken := &fake.Settings{LoadError: errors.New("database is locked")}

	got := []string{
		NewInboxTools(loaded, nil, nil).ScheduleGet(t.Context()), NewInboxTools(empty, nil, nil).ScheduleGet(t.Context()),
		NewInboxTools(invalid, nil, nil).ScheduleGet(t.Context()), NewInboxTools(broken, nil, nil).ScheduleGet(t.Context()),
	}

	want := []string{"digest_times: 12:30, 20:00", "digest_times: 12:30, 20:00（尚未存設定，為預設）", "錯誤：設定無法讀取：mcp.port 超出範圍", "錯誤：database is locked"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

// Feature: inbox MCP 工具
//
//	Scenario: inbox_schedule_set 存下 HH:MM 時刻（去空白），空列表回到預設，格式不對時不改設定；沒有設定列時說明要先存設定（go-inbox-candidates: Digest and inbox API parity）
//	  Given 已存設定與各種輸入
//	  When 呼叫 inbox_schedule_set
//	  Then 「已更新 digest_times: 09:00, 18:00」且設定被存下；空列表存成預設；「25:00」回「錯誤：時刻格式不對：…必須是 HH:MM。」且沒有存；沒有設定列回「錯誤：尚無設定列；請先在設定頁完成首次儲存。」
func Test_InboxTools_ScheduleSet(t *testing.T) {
	settings := loadedSettings()
	tools := NewInboxTools(settings, nil, nil)

	updated := tools.ScheduleSet(t.Context(), InboxScheduleSetArguments{Times: []string{" 09:00", "18:00 "}})
	savedAfterUpdate := append([]string(nil), settings.Result.Config.Inbox.DigestTimes...)
	reset := tools.ScheduleSet(t.Context(), InboxScheduleSetArguments{Times: []string{"  "}})
	rejected := tools.ScheduleSet(t.Context(), InboxScheduleSetArguments{Times: []string{"09:00", "25:00"}})
	saves := len(settings.Saved)
	noRow := NewInboxTools(&fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}}, nil, nil).ScheduleSet(t.Context(), InboxScheduleSetArguments{Times: []string{"09:00"}})

	if updated != "已更新 digest_times: 09:00, 18:00" || !reflect.DeepEqual(savedAfterUpdate, []string{"09:00", "18:00"}) {
		t.Fatalf("update: %q, saved %v", updated, savedAfterUpdate)
	}
	if reset != "已更新 digest_times: 12:30, 20:00" || rejected != `錯誤：時刻格式不對："25:00"。必須是 HH:MM。` || saves != 2 || noRow != "錯誤：尚無設定列；請先在設定頁完成首次儲存。" {
		t.Fatalf("reset %q, rejected %q, saves %d, no row %q", reset, rejected, saves, noRow)
	}
}

// Feature: inbox MCP 工具
//
//	Scenario: inbox_summary_get 讀指定 chat／thread／period 的摘要，thread 可為字串或數字或省略；找不到時回錯誤文字；inbox_digest_run 轉給 digest，沒有 digest 時說未就緒（go-inbox-candidates: Digest and inbox API parity）
//	  Given 找得到與找不到的摘要讀取器、有與沒有的 digest
//	  When 呼叫兩個工具
//	  Then 找得到時回 Markdown 本文並把 chat、thread、period 原樣交給讀取器；找不到回「錯誤：」加原因；digest 回它的文字；沒有 digest 回「錯誤：inbox digest 執行器未就緒。」
func Test_InboxTools_SummaryGetAndDigestRun(t *testing.T) {
	found := &summariesFake{body: "# Inbox summary\n"}
	missing := &summariesFake{err: errors.New("找不到 summary：x")}

	body := NewInboxTools(nil, nil, found).SummaryGet(t.Context(), InboxSummaryGetArguments{ChatID: -100777, ThreadID: "42", PeriodID: "20261122-1230-2000"})
	noThread := NewInboxTools(nil, nil, found).SummaryGet(t.Context(), InboxSummaryGetArguments{ChatID: 111, PeriodID: "p"})
	notFound := NewInboxTools(nil, nil, missing).SummaryGet(t.Context(), InboxSummaryGetArguments{ChatID: 1, PeriodID: "p"})

	if body != "# Inbox summary\n" || noThread != body || notFound != "錯誤：找不到 summary：x" || found.got.chat != 111 || found.got.thread != nil || found.got.period != "p" {
		t.Fatalf("summaries: %q %q %q, got %+v", body, noThread, notFound, found.got)
	}
	if NewInboxTools(nil, digestFake{text: "Ran period_id=x"}, nil).DigestRun(t.Context()) != "Ran period_id=x" || NewInboxTools(nil, nil, nil).DigestRun(t.Context()) != "錯誤：inbox digest 執行器未就緒。" {
		t.Fatal("digest run")
	}
}
