package query_test

import (
	"testing"
	"time"

	"telebrain/application/schedule/query"
	"telebrain/application/schedule/unit_test/fake"
	"telebrain/domain/schedule"
)

func utc(text string) time.Time {
	parsed, err := time.Parse("2006-01-02 15:04", text)
	if err != nil {
		panic(err)
	}
	return parsed
}

func seeded() *fake.Schedules {
	repository := fake.NewSchedules()
	failed, at := "failed", utc("2026-08-01 02:00")
	pausedAt := utc("2026-08-01 03:00")
	next := func(text string) *time.Time { value := utc(text); return &value }
	repository.Put(schedule.Schedule{ID: 1, Title: "active", Status: "active", NextRun: next("2026-08-03 01:00")})
	repository.Put(schedule.Schedule{ID: 2, Title: "failed", Status: "active", NextRun: next("2026-08-02 01:00"), LastResult: &failed, LastRunAt: &at})
	repository.Put(schedule.Schedule{ID: 3, Title: "paused failed", Status: "active", NextRun: next("2026-08-04 01:00"), LastResult: &failed, PausedAt: &pausedAt})
	repository.Put(schedule.Schedule{ID: 4, Title: "done", Status: "done", NextRun: next("2026-08-01 01:00")})
	return repository
}

func titles(rows []schedule.Schedule) []string {
	var result []string
	for _, row := range rows {
		result = append(result, row.Title)
	}
	return result
}

// Feature: 排程列表與篩選
//
//	Scenario: 預設列出全部（進行中依下次執行在前、已結束在最後），status 篩選用 MatchesStatus 的規則，未知篩選什麼都不符合（go-schedules: Schedule deletion and status filters）
//	  Given 進行中、失敗、暫停且失敗與已結束各一筆
//	  When 以空篩選、all、active、paused、failed、done 與未知值列出
//	  Then 全部的順序是 failed、active、paused failed、done；active 含 failed 與 active；paused 只有暫停的；failed 不含暫停的；done 只有已結束；未知值為空
func Test_ListSchedules_Handle_Table(t *testing.T) {
	tests := []struct {
		status string
		want   []string
	}{
		{status: "", want: []string{"failed", "active", "paused failed", "done"}},
		{status: "all", want: []string{"failed", "active", "paused failed", "done"}},
		{status: "active", want: []string{"failed", "active"}},
		{status: "paused", want: []string{"paused failed"}},
		{status: "failed", want: []string{"failed"}},
		{status: "done", want: []string{"done"}},
		{status: "nonsense", want: nil},
	}
	list := query.NewListSchedules(seeded())
	for _, testCase := range tests {
		got, err := list.Handle(t.Context(), testCase.status)
		if err != nil || len(titles(got)) != len(testCase.want) {
			t.Fatalf("status %q: %v %v", testCase.status, titles(got), err)
		}
		for index, title := range testCase.want {
			if titles(got)[index] != title {
				t.Fatalf("status %q: %v, want %v", testCase.status, titles(got), testCase.want)
			}
		}
	}
}

// Feature: 排程查詢
//
//	Scenario: 工具列表限制筆數，單筆查詢找不到回 NotFoundError（go-schedules: Caller can fetch one schedule by id）
//	  Given 四筆排程
//	  When 以上限 2 列出、查 id 2 與 id 999
//	  Then 只有前兩筆；id 2 回完整資料；999 回 NotFoundError
func Test_ListForToolAndGetSchedule(t *testing.T) {
	repository := seeded()

	limited, listErr := query.NewListForTool(repository).Handle(t.Context(), 2)
	row, getErr := query.NewGetSchedule(repository).Handle(t.Context(), 2)
	_, missingErr := query.NewGetSchedule(repository).Handle(t.Context(), 999)

	var missing *schedule.NotFoundError
	if listErr != nil || len(limited) != 2 || getErr != nil || row.Title != "failed" || !asNotFound(missingErr, &missing) || missing.ID != 999 {
		t.Fatalf("limited %v (%v), get %+v (%v), missing %v", titles(limited), listErr, row, getErr, missingErr)
	}
}

func asNotFound(err error, target **schedule.NotFoundError) bool {
	notFound, isNotFound := err.(*schedule.NotFoundError)
	*target = notFound
	return isNotFound
}

// Feature: 規則預覽
//
//	Scenario: 預覽回下一次的時刻；壞規則與已過去的一次性回不帶「錯誤：」前綴的文字（go-schedules: Schedule rule preview）
//	  Given 時區 Asia/Taipei、現在 2026-08-01 00:00 UTC
//	  When 預覽每週一 09:00、壞 cron、過去的一次性
//	  Then 週一 09:00 是 2026-08-03 01:00 UTC；壞 cron 的文字以「cron 規格看不懂」開頭；過去的是「"…" 已經過去了，排這個時間永遠不會觸發。」
func Test_PreviewRule_Handle(t *testing.T) {
	preview := query.NewPreviewRule(fake.Settings{Value: schedule.Settings{Timezone: "Asia/Taipei"}}, func() time.Time { return utc("2026-08-01 00:00") })

	next, err := preview.Handle(t.Context(), "0 9 * * 1", true)
	_, badErr := preview.Handle(t.Context(), "61 9 * * *", true)
	_, pastErr := preview.Handle(t.Context(), "2026-07-01 09:00", false)

	if err != nil || !next.Equal(utc("2026-08-03 01:00")) {
		t.Fatalf("next %v, err %v", next, err)
	}
	if badErr == nil || len(badErr.Error()) < 3 || badErr.Error()[:3] == "錯誤：" || pastErr == nil || pastErr.Error() != `"2026-07-01 09:00" 已經過去了，排這個時間永遠不會觸發。` {
		t.Fatalf("bad %v, past %v", badErr, pastErr)
	}
}
