package usage_test

import (
	"testing"
	"time"

	agentdomain "telebrain/domain/agent"
	"telebrain/domain/usage"

	"pkg/taipei"
)

// at is a time on 2026-12-17 in Taiwan.
func at(day, hour, minute int) time.Time {
	return time.Date(2026, 12, day, hour, minute, 0, 0, taipei.Location)
}

func count(value int64) *int64 { return &value }

func text(value string) *string { return &value }

// Feature: AI 用量
//
//	Scenario: Codex 的輸入含快取，存起來扣掉快取讀取；其他後端原樣
//	  Given Codex 回報 input 50000、快取 42000，ACP 回報 input 900、快取 30000，另一筆快取比輸入多
//	  When 換成存的口徑
//	  Then Codex 是 8000，ACP 是 900，比輸入多的快取得 0
//
// spectra-scenario: ai-usage / Codex input is normalised
// spectra-scenario: ai-usage / ACP input is stored as reported
func Test_NormalizedUsage_TakesTheCacheOutOfCodexInput(t *testing.T) {
	cases := []struct {
		name  string
		usage *agentdomain.Usage
		want  *int64
	}{
		{"codex", &agentdomain.Usage{InputTokens: count(50000), CacheReadTokens: count(42000), InputIncludesCache: true}, count(8000)},
		{"acp", &agentdomain.Usage{InputTokens: count(900), CacheReadTokens: count(30000)}, count(900)},
		{"cache above input", &agentdomain.Usage{InputTokens: count(10), CacheReadTokens: count(20), InputIncludesCache: true}, count(0)},
		{"no cache reported", &agentdomain.Usage{InputTokens: count(10), InputIncludesCache: true}, count(10)},
		{"no usage", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input, _, _, _ := usage.NormalizedUsage(tc.usage)
			if (input == nil) != (tc.want == nil) || (input != nil && *input != *tc.want) {
				t.Fatalf("input = %v, want %v", input, tc.want)
			}
		})
	}
}

// Feature: AI 用量
//
//	Scenario: 每個 RunKind 都有中文名稱，不認得的代碼是「其他」，排程帶編號和名稱
//	  Given 所有 RunKind 與一個不認得的代碼
//	  When 取名稱
//	  Then 只有 unknown 與不認得的是「其他」；排程 12 每日早報是「排程 S-12（每日早報）」
//
// spectra-scenario: ai-usage / Schedules are split
func Test_KindLabel_NamesEveryKind(t *testing.T) {
	for _, kind := range agentdomain.RunKinds {
		if label := usage.KindLabel(string(kind)); label == "" || (label == "其他") != (kind == agentdomain.RunUnknown) {
			t.Errorf("kind %s label %q", kind, label)
		}
	}
	if label := usage.KindLabel("brand_new"); label != "其他" {
		t.Errorf("unknown kind label %q", label)
	}
	if label := usage.ScheduleLabel(12, "每日早報"); label != "排程 S-12（每日早報）" {
		t.Errorf("schedule label %q", label)
	}
}

// Feature: AI 用量
//
//	Scenario: 已回報才加 token，沒回報的另外數，不估算；平均耗時只算成功的
//	  Given 近 7 天 claude-code 三筆已回報共 9000 token，agy 兩筆沒回報，其中一筆 agy 逾時 300 秒
//	  When 彙總
//	  Then token 9000、未回報 2；agy 的 token 是 null；平均耗時不含逾時那筆
//
// spectra-scenario: ai-usage / Unreported rows are counted, not estimated
// spectra-scenario: ai-usage / Backend that never reports tokens
// spectra-scenario: ai-usage / Average duration counts successful runs only
func Test_Summarize_CountsUnreportedWithoutEstimating(t *testing.T) {
	runs := []usage.Run{
		{EndedAt: at(15, 9, 0), Kind: "chat", Agent: "claude-code", Model: "default", DurationMS: 10000, OK: true, InputTokens: count(1000), OutputTokens: count(2000)},
		{EndedAt: at(16, 9, 0), Kind: "chat", Agent: "claude-code", Model: "default", DurationMS: 20000, OK: true, InputTokens: count(1000), OutputTokens: count(1000), CacheReadTokens: count(1000)},
		{EndedAt: at(17, 9, 0), Kind: "heartbeat", Agent: "claude-code", Model: "default", DurationMS: 30000, OK: true, OutputTokens: count(3000), ToolCalls: 2},
		{EndedAt: at(17, 10, 0), Kind: "coworker", Agent: "agy", Model: "default", DurationMS: 4000, OK: true},
		{EndedAt: at(17, 11, 0), Kind: "coworker", Agent: "agy", Model: "default", DurationMS: 300000, OK: false},
	}

	summary := usage.Summarize(runs, usage.Range7d, at(17, 17, 40))

	totals := summary.Totals
	if totals.Runs != 5 || totals.Failed != 1 || totals.ToolCalls != 2 || totals.Unreported != 2 || totals.Tokens.Total != 9000 {
		t.Fatalf("totals %+v", totals)
	}
	if totals.AvgDurationMS == nil || *totals.AvgDurationMS != 16000 {
		t.Fatalf("average %v, want 16000 over the four successful runs", totals.AvgDurationMS)
	}
	var agy *usage.Backend
	for index := range summary.Backends {
		if summary.Backends[index].Agent == "agy" {
			agy = &summary.Backends[index]
		}
	}
	if agy == nil || agy.TokensTotal() != nil || agy.Unreported != agy.Runs || *agy.AvgDurationMS != 4000 {
		t.Fatalf("agy %+v", agy)
	}
	if summary.Backends[0].Agent != "claude-code" {
		t.Errorf("backends not ordered by runs: %+v", summary.Backends)
	}
}

// Feature: AI 用量
//
//	Scenario: 排程依編號拆開，名稱用期間內最新的；依用途照次數排
//	  Given 排程 12 跑了 3 次（中途改名成每日早報），排程 30 跑 1 次，主對話 2 次
//	  When 彙總近 7 天
//	  Then 依序是排程 S-12（每日早報）3 次、主對話 2 次、排程 S-30（週報）1 次
//
// spectra-scenario: ai-usage / Schedules are split
func Test_Summarize_SplitsSchedules(t *testing.T) {
	runs := []usage.Run{
		{EndedAt: at(15, 8, 0), Kind: "schedule", ScheduleID: count(12), ScheduleTitle: text("早報"), OK: true},
		{EndedAt: at(16, 8, 0), Kind: "schedule", ScheduleID: count(12), ScheduleTitle: text("每日早報"), OK: true},
		{EndedAt: at(17, 8, 0), Kind: "schedule", ScheduleID: count(12), ScheduleTitle: text("每日早報"), OK: true},
		{EndedAt: at(16, 9, 0), Kind: "schedule", ScheduleID: count(30), ScheduleTitle: text("週報"), OK: true},
		{EndedAt: at(16, 9, 0), Kind: "chat", OK: true},
		{EndedAt: at(17, 9, 0), Kind: "chat", OK: true},
	}

	sources := usage.Summarize(runs, usage.Range7d, at(17, 17, 0)).Sources

	want := []struct {
		key, label string
		runs       int64
	}{{"schedule:12", "排程 S-12（每日早報）", 3}, {"chat", "主對話", 2}, {"schedule:30", "排程 S-30（週報）", 1}}
	if len(sources) != len(want) {
		t.Fatalf("sources %+v", sources)
	}
	for index, source := range sources {
		if source.Key != want[index].key || source.Label != want[index].label || source.Runs != want[index].runs {
			t.Errorf("source %d = %+v, want %+v", index, source, want[index])
		}
	}
}

// Feature: AI 用量
//
//	Scenario: 期間與分格用台灣時間；今天列到現在這一小時，其他期間每天一格列到今天，沒呼叫的格子也在
//	  Given 17 日 17:40，一筆以 UTC 存的 17 日 00:30（台灣 08:30），一筆 10 日 23:59（近 7 天之外）
//	  When 彙總今天與近 7 天
//	  Then 今天 18 格、08:00 有 1 次；近 7 天 7 格從 11 日到 17 日，15 日 0 次，10 日那筆不算
//
// spectra-scenario: ai-usage / Today stops at the current hour
// spectra-scenario: ai-usage / Empty day is still a bucket
func Test_Summarize_BucketsInTaiwanTime(t *testing.T) {
	runs := []usage.Run{
		{EndedAt: time.Date(2026, 12, 17, 0, 30, 0, 0, time.UTC), Kind: "chat", OK: true},
		{EndedAt: at(10, 23, 59), Kind: "chat", OK: true},
	}
	now := at(17, 17, 40)

	today := usage.Summarize(runs, usage.RangeToday, now)
	week := usage.Summarize(runs, usage.Range7d, now)

	if len(today.Series) != 18 || today.Series[0].Bucket != "00:00" || today.Series[17].Bucket != "17:00" || today.Series[8].Runs != 1 || today.Totals.Runs != 1 {
		t.Fatalf("today %+v", today.Series)
	}
	if len(week.Series) != 7 || week.Series[0].Bucket != "2026-12-11" || week.Series[6].Bucket != "2026-12-17" || week.Series[4].Runs != 0 || week.Totals.Runs != 1 {
		t.Fatalf("week %+v, totals %+v", week.Series, week.Totals)
	}
	if !week.Since.Equal(at(11, 0, 0)) {
		t.Errorf("since %v", week.Since)
	}
}

// Feature: AI 用量
//
//	Scenario: 不認得的期間當作近 7 天
//	  Given range 是 year、空字串、today、30d
//	  When 解析
//	  Then 前兩個是 7d，其他原樣
//
// spectra-scenario: ai-usage / Unknown range falls back to 7 days
func Test_ParseRange_FallsBackToSevenDays(t *testing.T) {
	for input, want := range map[string]usage.Range{"year": usage.Range7d, "": usage.Range7d, "today": usage.RangeToday, "30d": usage.Range30d} {
		if got := usage.ParseRange(input); got != want {
			t.Errorf("ParseRange(%q) = %s, want %s", input, got, want)
		}
	}
	if start := usage.Range30d.Start(at(17, 1, 0)); !start.Equal(time.Date(2026, 11, 18, 0, 0, 0, 0, taipei.Location)) {
		t.Errorf("30d start %v", start)
	}
}

// Feature: AI 用量
//
//	Scenario: 後端回報的負數 token 當作沒回報，其他欄照存
//	  Given 四個欄位各有一次是負數的回報，Codex 的快取是負數
//	  When 換成存的口徑
//	  Then 負數欄是 nil，其他欄原值；快取是負數時 Codex 的輸入原樣
func Test_NormalizedUsage_ReadsANegativeCountAsUnreported_Table(t *testing.T) {
	cases := []struct {
		name  string
		usage agentdomain.Usage
		want  [4]*int64
	}{
		{"input", agentdomain.Usage{InputTokens: count(-1), OutputTokens: count(2), CacheReadTokens: count(3), CacheWriteTokens: count(4)}, [4]*int64{nil, count(2), count(3), count(4)}},
		{"output", agentdomain.Usage{InputTokens: count(1), OutputTokens: count(-2), CacheReadTokens: count(3), CacheWriteTokens: count(4)}, [4]*int64{count(1), nil, count(3), count(4)}},
		{"cache read", agentdomain.Usage{InputTokens: count(1), OutputTokens: count(2), CacheReadTokens: count(-3), CacheWriteTokens: count(4)}, [4]*int64{count(1), count(2), nil, count(4)}},
		{"cache write", agentdomain.Usage{InputTokens: count(1), OutputTokens: count(2), CacheReadTokens: count(3), CacheWriteTokens: count(-4)}, [4]*int64{count(1), count(2), count(3), nil}},
		{"codex cache read", agentdomain.Usage{InputTokens: count(10), CacheReadTokens: count(-3), InputIncludesCache: true}, [4]*int64{count(10), nil, nil, nil}},
		{"codex input", agentdomain.Usage{InputTokens: count(-10), CacheReadTokens: count(3), InputIncludesCache: true}, [4]*int64{nil, nil, count(3), nil}},
		{"zero", agentdomain.Usage{InputTokens: count(0), OutputTokens: count(0)}, [4]*int64{count(0), count(0), nil, nil}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input, output, cacheRead, cacheWrite := usage.NormalizedUsage(&tc.usage)
			for index, got := range []*int64{input, output, cacheRead, cacheWrite} {
				want := tc.want[index]
				if (got == nil) != (want == nil) || (got != nil && *got != *want) {
					t.Errorf("count %d = %v, want %v", index, got, want)
				}
			}
		})
	}
}
