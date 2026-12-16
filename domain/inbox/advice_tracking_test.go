package inbox_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/domain/inbox"
)

// taipeiAt is the Taiwan time of a "2006-01-02 15:04" text.
func taipeiAt(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.ParseInLocation("2006-01-02 15:04", value, taipei)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// Feature: 追蹤中的建議
//
//	Scenario: 追蹤欄位的長度與日期格式
//	  Given 各種等誰、等什麼、期限與對方 id 的組合
//	  When Clean
//	  Then 合規的去掉多餘空白、對方 id 最多留 5 個；超出長度、空白、日期格式不對的回錯誤並指出欄位
//
// spectra-scenario: inbox-tracking / Track result without what is awaited is refused
func Test_AdviceTracking_Clean_Table(t *testing.T) {
	tests := []struct {
		name     string
		tracking inbox.AdviceTracking
		want     inbox.AdviceTracking
		field    string
	}{
		{name: "spaces are folded", tracking: inbox.AdviceTracking{WaitingOn: "  王 \n 小明 ", WaitingFor: " 報價\t單 ", DueDate: " 2026-12-19 "},
			want: inbox.AdviceTracking{WaitingOn: "王 小明", WaitingFor: "報價 單", DueDate: "2026-12-19"}},
		{name: "limits are inclusive", tracking: inbox.AdviceTracking{WaitingOn: strings.Repeat("字", 40), WaitingFor: strings.Repeat("字", 100)},
			want: inbox.AdviceTracking{WaitingOn: strings.Repeat("字", 40), WaitingFor: strings.Repeat("字", 100)}},
		{name: "counterparts are cut to five", tracking: inbox.AdviceTracking{WaitingOn: "a", WaitingFor: "b", CounterpartIDs: []int64{1, 2, 3, 4, 5, 6, 7}},
			want: inbox.AdviceTracking{WaitingOn: "a", WaitingFor: "b", CounterpartIDs: []int64{1, 2, 3, 4, 5}}},
		{name: "empty waiting_on", tracking: inbox.AdviceTracking{WaitingOn: " ", WaitingFor: "b"}, field: "waiting_on"},
		{name: "waiting_on over 40", tracking: inbox.AdviceTracking{WaitingOn: strings.Repeat("字", 41), WaitingFor: "b"}, field: "waiting_on"},
		{name: "empty waiting_for", tracking: inbox.AdviceTracking{WaitingOn: "a", WaitingFor: ""}, field: "waiting_for"},
		{name: "waiting_for over 100", tracking: inbox.AdviceTracking{WaitingOn: "a", WaitingFor: strings.Repeat("字", 101)}, field: "waiting_for"},
		{name: "slashed date", tracking: inbox.AdviceTracking{WaitingOn: "a", WaitingFor: "b", DueDate: "2026/12/19"}, field: "due_date"},
		{name: "impossible date", tracking: inbox.AdviceTracking{WaitingOn: "a", WaitingFor: "b", DueDate: "2026-02-30"}, field: "due_date"},
		{name: "date with time", tracking: inbox.AdviceTracking{WaitingOn: "a", WaitingFor: "b", DueDate: "2026-12-19T09:00"}, field: "due_date"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := testCase.tracking.Clean()

			if testCase.field != "" {
				if err == nil || !strings.Contains(err.Error(), "tracking."+testCase.field) {
					t.Fatalf("got %+v, err %v; want an error naming %s", got, err, testCase.field)
				}
				return
			}
			if err != nil || got.WaitingOn != testCase.want.WaitingOn || got.WaitingFor != testCase.want.WaitingFor || got.DueDate != testCase.want.DueDate ||
				!slices.Equal(got.CounterpartIDs, testCase.want.CounterpartIDs) {
				t.Fatalf("got %+v, err %v; want %+v", got, err, testCase.want)
			}
		})
	}
}

// Feature: 追蹤提醒時間
//
//	Scenario: 沒有期限時開始後 48 小時提醒；有期限時是期限隔天台灣 09:00（期限已過時同樣是那個已過的時間，立即到期）
//	  Given 12/14 10:00 開始的追蹤：沒有期限、期限 12/19、期限 12/10
//	  When FirstRemind
//	  Then 依序是 12/16 10:00、12/20 09:00、12/11 09:00（台灣）
//
// spectra-scenario: inbox-tracking / Reminder every two days without a deadline
func Test_AdviceTracking_FirstRemind(t *testing.T) {
	since := taipeiAt(t, "2026-12-14 10:00")
	tests := []struct{ due, want string }{
		{due: "", want: "2026-12-16 10:00"},
		{due: "2026-12-19", want: "2026-12-20 09:00"},
		{due: "2026-12-10", want: "2026-12-11 09:00"},
	}
	for _, testCase := range tests {
		got := inbox.AdviceTracking{WaitingOn: "a", WaitingFor: "b", DueDate: testCase.due}.FirstRemind(since.UTC())
		if want := taipeiAt(t, testCase.want); !got.Equal(want) {
			t.Errorf("due %q: got %s, want %s", testCase.due, got, want)
		}
	}
}

// Feature: 追蹤提醒時間
//
//	Scenario: 改期限時只有還沒到的期限給出新的提醒時間
//	  Given 現在 12/16 10:00
//	  When 期限改成 12/23、12/15、沒有期限
//	  Then 12/23 給 12/24 09:00 且算在之後；12/15 的 12/16 09:00 已過不算；沒有期限沒有時間
//
// spectra-scenario: inbox-tracking / Owner sets a deadline
func Test_AdviceTracking_RemindAfterDueChange(t *testing.T) {
	now := taipeiAt(t, "2026-12-16 10:00")

	ahead, aheadLater := inbox.AdviceTracking{DueDate: "2026-12-23"}.RemindAfterDueChange(now)
	passed, passedLater := inbox.AdviceTracking{DueDate: "2026-12-15"}.RemindAfterDueChange(now)
	_, noneLater := inbox.AdviceTracking{}.RemindAfterDueChange(now)

	if !aheadLater || !ahead.Equal(taipeiAt(t, "2026-12-24 09:00")) || passedLater || !passed.Equal(taipeiAt(t, "2026-12-16 09:00")) || noneLater {
		t.Fatalf("ahead %s %v, passed %s %v, none %v", ahead, aheadLater, passed, passedLater, noneLater)
	}
}

// Feature: 追蹤中的建議
//
//	Scenario: 開始追蹤時記下台灣時間的開始時間，對方 id 只留正數、不重複、最多 5 個
//	  Given 帶舊對方 id 的追蹤與 UTC 的現在
//	  When Started 帶 [0, 5501, -100, 5501, 6, 7, 8, 9, 10]
//	  Then since 是 +08:00 的 RFC 3339；對方 id 為 [5501, 6, 7, 8, 9]
func Test_AdviceTracking_Started(t *testing.T) {
	now := time.Date(2026, 12, 14, 2, 0, 0, 0, time.UTC)

	started := inbox.AdviceTracking{WaitingOn: "a", WaitingFor: "b", CounterpartIDs: []int64{1}}.Started(now, []int64{0, 5501, -100, 5501, 6, 7, 8, 9, 10})

	since, ok := started.SinceTime()
	if started.Since != "2026-12-14T10:00:00+08:00" || !ok || !since.Equal(now) || !slices.Equal(started.CounterpartIDs, []int64{5501, 6, 7, 8, 9}) {
		t.Fatalf("started %+v", started)
	}
}

// Feature: 對方在別的聊天回覆
//
//	Scenario: 已檢查過的訊息只記最新 50 筆，重複的不再加
//	  Given 一個空的追蹤
//	  When 一次加入 55 個鍵，再加入一個已有的鍵與一個新鍵
//	  Then 留下最新的 50 個、最舊的 6 個被移除；原本的追蹤不被改動；HasSeen 依此回答
//
// spectra-scenario: inbox-tracking / Records seen once are not checked again
func Test_AdviceTracking_WithSeenKeepsTheNewest50(t *testing.T) {
	var keys []string
	for message := int64(1); message <= 55; message++ {
		keys = append(keys, inbox.SeenKey(5501, message))
	}
	base := inbox.AdviceTracking{}

	first := base.WithSeen(keys...)
	second := first.WithSeen(inbox.SeenKey(5501, 55), inbox.SeenKey(5501, 56))

	if len(base.Seen) != 0 || len(first.Seen) != inbox.MaxTrackingSeen || first.Seen[0] != "5501:6" || first.Seen[49] != "5501:55" {
		t.Fatalf("first %v", first.Seen)
	}
	if len(second.Seen) != 50 || second.Seen[0] != "5501:7" || second.Seen[49] != "5501:56" || second.HasSeen("5501:6") || !second.HasSeen("5501:56") {
		t.Fatalf("second %v", second.Seen)
	}
}

// Feature: 追蹤中的建議
//
//	Scenario: 從存下的結果讀分類與追蹤；讀不到時分類是待辦、追蹤為空
//	  Given 空的、壞掉的、沒有 kind 的、未知 kind 的與追蹤中的 result_json
//	  When StoredKind 與 StoredTracking
//	  Then 只有追蹤中的那筆是 track 並帶追蹤；其他都是 action
func Test_StoredKindAndTracking(t *testing.T) {
	tracked := `{"kind":"track","tracking":{"waiting_on":"王小明","waiting_for":"報價單","due_date":"2026-12-19","counterpart_ids":[5501]}}`
	tests := []struct {
		name     string
		result   *string
		kind     inbox.AdviceKind
		tracking bool
	}{
		{name: "nil", kind: inbox.KindAction},
		{name: "garbled", result: strPtr("not json"), kind: inbox.KindAction},
		{name: "no kind", result: strPtr(`{"summary":"s"}`), kind: inbox.KindAction},
		{name: "unknown kind", result: strPtr(`{"kind":"todo"}`), kind: inbox.KindAction},
		{name: "fyi keeps an old tracking", result: strPtr(`{"kind":"fyi","tracking":{"waiting_on":"a","waiting_for":"b"}}`), kind: inbox.KindFYI, tracking: true},
		{name: "tracked", result: &tracked, kind: inbox.KindTrack, tracking: true},
	}
	for _, testCase := range tests {
		kind, tracking := inbox.StoredKind(testCase.result), inbox.StoredTracking(testCase.result)
		if kind != testCase.kind || (tracking != nil) != testCase.tracking {
			t.Errorf("%s: kind %q, tracking %+v", testCase.name, kind, tracking)
		}
	}
	if stored := inbox.StoredTracking(&tracked); stored.WaitingOn != "王小明" || stored.DueDate != "2026-12-19" || !slices.Equal(stored.CounterpartIDs, []int64{5501}) {
		t.Fatalf("tracking %+v", stored)
	}
}

// Feature: 手動切換成追蹤
//
//	Scenario: 預設追蹤：等最新對方訊息的寄件者、等標題；空的換成「對方」「回覆」，過長的截斷
//	  Given 各種寄件者名稱與標題
//	  When DefaultTracking
//	  Then 結果依規則，且都通過 Clean
func Test_DefaultTracking_Table(t *testing.T) {
	tests := []struct{ sender, title, waitingOn, waitingFor string }{
		{sender: "王小明", title: "等王小明報價", waitingOn: "王小明", waitingFor: "等王小明報價"},
		{sender: " ", title: "", waitingOn: "對方", waitingFor: "回覆"},
		{sender: "王 \n 小明", title: " 報價\n單 ", waitingOn: "王 小明", waitingFor: "報價 單"},
		{sender: strings.Repeat("名", 45), title: strings.Repeat("題", 120), waitingOn: strings.Repeat("名", 40), waitingFor: strings.Repeat("題", 100)},
	}
	for _, testCase := range tests {
		got := inbox.DefaultTracking(testCase.sender, testCase.title)
		if _, err := got.Clean(); err != nil || got.WaitingOn != testCase.waitingOn || got.WaitingFor != testCase.waitingFor || got.DueDate != "" {
			t.Errorf("DefaultTracking(%q, %q) = %+v, clean %v", testCase.sender, testCase.title, got, err)
		}
	}
}

// Feature: 追蹤提醒
//
//	Scenario: 等待狀態：期限已過說期限，否則說已等幾天
//	  Given 12/14 10:00 開始、期限 12/19 的追蹤與沒有期限的追蹤
//	  When 在 12/16 10:05、12/19 23:59、12/20 09:00 讀狀態
//	  Then 依序是已等 2 天、已等 5 天、期限 12/19 已過；沒有期限的在 12/20 是已等 6 天；沒有開始時間的是已等 0 天
//
// spectra-scenario: inbox-tracking / Deadline reminder repeats
func Test_AdviceTracking_TrackingStatus(t *testing.T) {
	due := inbox.AdviceTracking{DueDate: "2026-12-19", Since: "2026-12-14T10:00:00+08:00"}
	open := inbox.AdviceTracking{Since: "2026-12-14T10:00:00+08:00"}

	got := []string{
		due.TrackingStatus(taipeiAt(t, "2026-12-16 10:05")),
		due.TrackingStatus(taipeiAt(t, "2026-12-19 23:59")),
		due.TrackingStatus(taipeiAt(t, "2026-12-20 09:00").UTC()),
		open.TrackingStatus(taipeiAt(t, "2026-12-20 10:00")),
		inbox.AdviceTracking{}.TrackingStatus(taipeiAt(t, "2026-12-20 10:00")),
	}

	if want := []string{"已等 2 天", "已等 5 天", "期限 12/19 已過", "已等 6 天", "已等 0 天"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// Feature: 追蹤建議的通知
//
//	Scenario: 追蹤類的通知以【追蹤】開頭，摘要後列等誰、等什麼與期限（含星期）；沒有期限不列期限
//	  Given 等王小明報價單、期限 2026-12-19 的追蹤建議與沒有期限的同一則
//	  When 格式化通知與 NoticeLines
//	  Then 通知開頭是「【追蹤】💡 [Inbox 建議 A-20] 等王小明報價」，摘要後是「等誰：王小明」「等什麼：報價單」「期限：12/19（六）」
//
// spectra-scenario: inbox-proactive-advice / Tracking Advice is labelled in Telegram
func Test_FormatInboxAdviceNotification_Tracking(t *testing.T) {
	tracking := inbox.AdviceTracking{WaitingOn: "王小明", WaitingFor: "報價單", DueDate: "2026-12-19"}
	result := inbox.AdviceAnalysisResult{Decision: inbox.DecisionSuggest, Kind: inbox.KindTrack, Title: "等王小明報價", Summary: "王小明答應週五前提供報價。", Tracking: &tracking}
	undated := tracking
	undated.DueDate = ""

	got := inbox.FormatInboxAdviceNotification(testBatch(20, 500), result, 4096)

	if !strings.HasPrefix(got, "【追蹤】💡 [Inbox 建議 A-20] 等王小明報價\n") || !strings.Contains(got, "摘要：王小明答應週五前提供報價。\n等誰：王小明\n等什麼：報價單\n期限：12/19（六）") ||
		strings.Contains(got, "下一步建議") {
		t.Fatalf("notification =\n%s", got)
	}
	if lines := undated.NoticeLines(); lines != "\n等誰：王小明\n等什麼：報價單" {
		t.Fatalf("undated lines %q", lines)
	}
}

// Feature: 追蹤提醒
//
//	Scenario: 提醒文字：第一行是建議編號與標題，第二行等誰與等什麼，第三行等待狀態；超過上限截斷
//	  Given 標題「等王小明報價」的建議 320，12/14 10:00 開始追蹤
//	  When 在 12/16 10:05 格式化，有期限 12/19 的在 12/20 09:00 格式化，再以 10 字上限格式化
//	  Then 文字依版型輸出；有期限的第三行是「期限 12/19 已過」；上限 10 字時只留前 10 字
//
// spectra-scenario: inbox-tracking / Reminder every two days without a deadline
// spectra-scenario: inbox-tracking / Deadline reminder repeats
func Test_FormatTrackingReminder(t *testing.T) {
	batch := inbox.AdviceBatch{ID: 320, ResultJSON: strPtr(`{"decision":"suggest","kind":"track","title":"等王小明報價","summary":"s"}`)}
	tracking := inbox.AdviceTracking{WaitingOn: "王小明", WaitingFor: "報價單", Since: "2026-12-14T10:00:00+08:00"}
	dated := tracking
	dated.DueDate = "2026-12-19"

	plain := inbox.FormatTrackingReminder(batch, tracking, taipeiAt(t, "2026-12-16 10:05"), 4096)
	overdue := inbox.FormatTrackingReminder(batch, dated, taipeiAt(t, "2026-12-20 09:00"), 4096)
	untitled := inbox.FormatTrackingReminder(inbox.AdviceBatch{ID: 7}, tracking, taipeiAt(t, "2026-12-16 10:05"), 4096)
	short := inbox.FormatTrackingReminder(batch, tracking, taipeiAt(t, "2026-12-16 10:05"), 10)

	if plain != "⏰ 追蹤提醒 A-320 等王小明報價\n你在等 王小明：報價單\n已等 2 天" || overdue != "⏰ 追蹤提醒 A-320 等王小明報價\n你在等 王小明：報價單\n期限 12/19 已過" ||
		untitled != "⏰ 追蹤提醒 A-7\n你在等 王小明：報價單\n已等 2 天" || short != "⏰ 追蹤提醒 A-3" {
		t.Fatalf("plain %q\noverdue %q\nuntitled %q\nshort %q", plain, overdue, untitled, short)
	}
}

// Feature: 催促草稿
//
//	Scenario: 草稿加上（助理代問）前綴；沒通過自動草稿檢查的回 AutoDraftRefusal 並帶加了前綴的草稿；空的、過長的、不是 JSON 的回一般錯誤
//	  Given 各種催促草稿輸出
//	  When ParseNudge
//	  Then 合格的帶前綴；含網址與沒有問句的是 AutoDraftRefusal（代碼 link、no_question）；其餘是錯誤且不是 AutoDraftRefusal
//
// spectra-scenario: inbox-tracking / Draft with a link is not offered
func Test_ParseNudge_Table(t *testing.T) {
	tests := []struct {
		name, raw, want, code string
		fails                 bool
	}{
		{name: "plain", raw: `{"nudge":" 王經理您好，想請問報價單的進度如何？ "}`, want: "（助理代問）王經理您好，想請問報價單的進度如何？"},
		{name: "fenced", raw: "```json\n{\"nudge\":\"請問設計圖哪天會好？\"}\n```", want: "（助理代問）請問設計圖哪天會好？"},
		{name: "exactly 300", raw: `{"nudge":"` + strings.Repeat("字", 299) + `？"}`, want: "（助理代問）" + strings.Repeat("字", 299) + "？"},
		{name: "link", raw: `{"nudge":"報價單放在 https://files.example.com 了嗎？"}`, code: inbox.AutoDraftLink},
		{name: "no question", raw: `{"nudge":"麻煩盡快回覆報價單。"}`, code: inbox.AutoDraftNoQuestion},
		{name: "empty", raw: `{"nudge":"  "}`, fails: true},
		{name: "over 300", raw: `{"nudge":"` + strings.Repeat("字", 300) + `？"}`, fails: true},
		{name: "not json", raw: `請問進度？`, fails: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := inbox.ParseNudge(testCase.raw)

			var refusal inbox.AutoDraftRefusal
			isRefusal := errors.As(err, &refusal)
			switch {
			case testCase.code != "":
				if !isRefusal || refusal.Code != testCase.code || !strings.HasPrefix(refusal.Draft, inbox.NudgePrefix) || got != "" ||
					!strings.HasPrefix(refusal.Error(), "催促草稿沒通過檢查：") {
					t.Fatalf("got %q, err %v (%+v)", got, err, refusal)
				}
			case testCase.fails:
				if err == nil || isRefusal || got != "" {
					t.Fatalf("got %q, err %v", got, err)
				}
			default:
				if err != nil || got != testCase.want {
					t.Fatalf("got %q, err %v", got, err)
				}
			}
		})
	}
}

// Feature: 對方在別的聊天回覆
//
//	Scenario: 重新評估輸入帶存下的結果、快照與對方在別處的訊息；太長時先丟最舊的快照行，結果與訊息保持完整
//	  Given 追蹤中的建議（快照兩行）與王小明在私訊的一則回覆
//	  When 組輸入；再用超長快照組一次
//	  Then 輸入依序含 Stored result、Stored snapshot、別處訊息的標題與訊息行；超長時不超過上限、最新的快照行留下、最舊的不在、訊息仍完整
//
// spectra-scenario: inbox-tracking / Reply in a direct chat closes tracking from a group
func Test_AdviceBatch_BuildCounterpartReevalInput(t *testing.T) {
	result := `{"decision":"suggest","kind":"track","summary":"s","tracking":{"waiting_on":"王小明","waiting_for":"報價單"}}`
	batch := inbox.AdviceBatch{ID: 301, ResultJSON: &result, InputSnapshot: "OLDEST line\nNEWEST line"}
	reply := inbox.Record{MessageID: 88, ChatID: 5501, Direction: inbox.In, From: strPtr("王小明"), Date: "2026-12-16T10:00:00+08:00", Text: strPtr("報價單如附件")}

	got := batch.BuildCounterpartReevalInput([]inbox.Record{reply})

	want := "Stored result:\n" + result + "\n\nStored snapshot:\nOLDEST line\nNEWEST line\n" + inbox.CounterpartMessagesHeading +
		"\n[2026-12-16T10:00:00+08:00] from 王小明 (ID: 88, inbound): 報價單如附件\n"
	if got != want {
		t.Fatalf("input =\n%s\nwant\n%s", got, want)
	}

	var long []string
	long = append(long, "OLDEST line")
	for index := range 400 {
		long = append(long, fmt.Sprintf("%03d %s", index, strings.Repeat("字", 60)))
	}
	long = append(long, "NEWEST line")
	batch.InputSnapshot = strings.Join(long, "\n")

	trimmed := batch.BuildCounterpartReevalInput([]inbox.Record{reply})

	if length := len([]rune(trimmed)); length > inbox.MaxSerializedChars || strings.Contains(trimmed, "OLDEST line") || !strings.Contains(trimmed, "NEWEST line") ||
		!strings.HasPrefix(trimmed, "Stored result:\n"+result) || !strings.HasSuffix(trimmed, "(ID: 88, inbound): 報價單如附件\n") {
		t.Fatalf("trimmed input of %d runes:\n%.300s", length, trimmed)
	}
}

// Feature: 追蹤中的建議重新評估
//
//	Scenario: 追蹤等級允許結案與改成待辦、不允許 track 與 todo；回覆等級才允許 track 並帶追蹤
//	  Given 追蹤等級與回覆等級的各種輸出
//	  When ParseReevalOutput
//	  Then 追蹤等級的 resolved 通過；update 帶 kind action 時結果為 action、不帶時為 track 並保留追蹤；track 決定被拒；回覆等級的 track 帶追蹤
//
// spectra-scenario: inbox-tracking / The awaited answer arrives
// spectra-scenario: inbox-tracking / Reply needs the owner
// spectra-scenario: inbox-tracking / Track is not allowed without an owner reply
func Test_ParseReevalOutput_Tracked(t *testing.T) {
	resolved, resolvedErr := inbox.ParseReevalOutput(`{"decision":"resolved","summary":"","facts":[],"questions":[],"next_step":"","reply_draft":null}`, inbox.ReevalTracked)
	toAction, toActionErr := inbox.ParseReevalOutput(`{"decision":"update","kind":"action","summary":"對方反問交期","facts":[],"questions":["交期？"],"next_step":"回覆交期","reply_draft":null}`, inbox.ReevalTracked)
	still, stillErr := inbox.ParseReevalOutput(`{"decision":"update","summary":"還在等","facts":[],"questions":[],"next_step":"","reply_draft":null,"tracking":{"waiting_on":"王小明","waiting_for":"修正版報價單","due_date":"2026-12-23"}}`, inbox.ReevalTracked)
	_, refusedErr := inbox.ParseReevalOutput(`{"decision":"track","summary":"s","facts":[],"questions":[],"next_step":"","reply_draft":null,"tracking":{"waiting_on":"a","waiting_for":"b"}}`, inbox.ReevalTracked)
	_, inboundErr := inbox.ParseReevalOutput(`{"decision":"track","summary":"s","facts":[],"questions":[],"next_step":"","reply_draft":null,"tracking":{"waiting_on":"a","waiting_for":"b"}}`, inbox.ReevalAfterReply)
	track, trackErr := inbox.ParseReevalOutput(`{"decision":"track","summary":"等圖","facts":[],"questions":[],"next_step":"","reply_draft":null,"tracking":{"waiting_on":"陳經理","waiting_for":"設計圖完成日","due_date":null}}`, inbox.ReevalWithReply)
	_, emptyErr := inbox.ParseReevalOutput(`{"decision":"track","summary":"等圖","facts":[],"questions":[],"next_step":"","reply_draft":null,"tracking":{"waiting_on":"陳經理","waiting_for":""}}`, inbox.ReevalWithReply)

	if resolvedErr != nil || resolved.Decision != inbox.ReevalResolved || toActionErr != nil || toAction.Update == nil || toAction.Update.Kind != inbox.KindAction {
		t.Fatalf("resolved %+v %v, to action %+v %v", resolved, resolvedErr, toAction, toActionErr)
	}
	if stillErr != nil || still.Update == nil || still.Update.Tracking == nil || still.Update.Tracking.WaitingFor != "修正版報價單" || still.Update.Tracking.DueDate != "2026-12-23" {
		t.Fatalf("still %+v %v", still, stillErr)
	}
	if refusedErr == nil || inboundErr == nil || emptyErr == nil {
		t.Fatalf("refused %v, inbound %v, empty %v", refusedErr, inboundErr, emptyErr)
	}
	if trackErr != nil || track.Decision != inbox.ReevalTrackDecision || track.Update == nil || track.Update.Tracking == nil || track.Update.Tracking.WaitingOn != "陳經理" {
		t.Fatalf("track %+v %v", track, trackErr)
	}
	if !inbox.ReevalTracked.AllowsResolved() || inbox.ReevalTracked.AllowsTrack() || inbox.ReevalTracked.AllowsTodo() || !inbox.ReevalWithReply.AllowsTrack() {
		t.Fatal("level permissions")
	}
}

// Feature: 整理習慣的 prompt
//
//	Scenario: 改成追蹤的分類紀錄寫成「追蹤」，追蹤中的建議分類也是「追蹤」
//	  Given 一張追蹤中的建議從待辦改成追蹤的紀錄
//	  When 組 prompt
//	  Then 紀錄行是「（目前分類：追蹤） | 改分類：待辦 → 追蹤」
func Test_BuildHabitPrompt_NamesTheTrackKind(t *testing.T) {
	advice, detail := int64(20), `{"from":"action","to":"track"}`
	input := inbox.HabitInput{Decisions: []inbox.OwnerDecision{{
		AdviceID: &advice, SourceChatID: -100, Action: inbox.DecisionKind, Detail: &detail,
		CreatedAt: time.Date(2026, 11, 22, 6, 0, 0, 0, time.UTC), AdviceTitle: "等報價", Kind: inbox.KindTrack,
	}}}

	prompt := inbox.BuildHabitPrompt(input)

	if !strings.Contains(prompt, "建議 A-20 等報價（目前分類：追蹤） | 改分類：待辦 → 追蹤") {
		t.Fatalf("prompt:\n%s", prompt)
	}
}
