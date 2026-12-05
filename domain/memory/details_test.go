package memory_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/domain/memory"
)

// Feature: 記憶的顯示標題
//
//	Scenario: 有標題用標題，沒有就取內容前 30 字
//	  Given 有標題、沒標題且內容 50 字、剛好 30 字、含換行的記憶
//	  When 取顯示標題
//	  Then 依序得到標題、前 30 字加「…」、整段內容、換行變空白的一行
//
// spectra-scenario: explicit-long-term-memory / Display title falls back to content
func Test_Memory_DisplayTitle_Table(t *testing.T) {
	tests := []struct {
		name  string
		given memory.Memory
		want  string
	}{
		{name: "title", given: memory.Memory{Title: "部署時間", Content: "很長的內容"}, want: "部署時間"},
		{name: "50 characters", given: memory.Memory{Content: strings.Repeat("字", 50)}, want: strings.Repeat("字", 30) + "…"},
		{name: "30 characters", given: memory.Memory{Content: strings.Repeat("字", 30)}, want: strings.Repeat("字", 30)},
		{name: "line breaks", given: memory.Memory{Content: "第一行\n第二行"}, want: "第一行 第二行"},
	}
	for _, testCase := range tests {
		if got := testCase.given.DisplayTitle(); got != testCase.want {
			t.Fatalf("%s: DisplayTitle = %q, want %q", testCase.name, got, testCase.want)
		}
	}
}

// Feature: 記憶的有效期
//
//	Scenario: 含有效期當天，日期以台灣時間算
//	  Given 有效到 2026-12-12 與沒有有效期的記憶
//	  When 在 12/12、12/13 檢查，並由 UTC 12/12 16:30 取今天
//	  Then 當天有效、隔天過期；沒有有效期永不過期；今天是 2026-12-13
//
// spectra-scenario: explicit-long-term-memory / Expiry is inclusive of its day
func Test_Memory_Expired_IsInclusiveOfItsDay(t *testing.T) {
	dated, lasting := memory.Memory{ExpiresAt: "2026-12-12"}, memory.Memory{}

	today := memory.Today(time.Date(2026, 12, 12, 16, 30, 0, 0, time.UTC))

	if dated.Expired("2026-12-12") || !dated.Expired("2026-12-13") || lasting.Expired("2999-01-01") {
		t.Fatal("expiry must hold through its day and only dated memories expire")
	}
	if today != "2026-12-13" {
		t.Fatalf("Today = %q, want 2026-12-13", today)
	}
}

// Feature: 記憶欄位驗證
//
//	Scenario: 去空白、換行併成空白、上限與日期格式
//	  Given 各種標題、標籤、有效期
//	  When 清理變更欄位
//	  Then 合法值去空白後通過，空字串代表清除；超長、非法日期、空白內容各回對應錯誤；沒給的欄位維持沒給
//
// spectra-scenario: explicit-long-term-memory / Malformed expiry is rejected
func Test_Changes_Clean_Table(t *testing.T) {
	long := func(count int) string { return strings.Repeat("字", count) }
	tests := []struct {
		name    string
		field   func(*memory.Changes, *string)
		input   string
		want    string
		wantErr error
	}{
		{name: "title trimmed", field: setTitle, input: "  部署時間 ", want: "部署時間"},
		{name: "title line break", field: setTitle, input: "部署\r\n時間", want: "部署 時間"},
		{name: "blank title clears", field: setTitle, input: "  ", want: ""},
		{name: "title at limit", field: setTitle, input: long(60), want: long(60)},
		{name: "title too long", field: setTitle, input: long(61), wantErr: memory.ErrTitleTooLong},
		{name: "tag at limit", field: setTag, input: long(30), want: long(30)},
		{name: "tag too long", field: setTag, input: long(31), wantErr: memory.ErrTagTooLong},
		{name: "expiry", field: setExpiry, input: " 2026-12-12 ", want: "2026-12-12"},
		{name: "expiry cleared", field: setExpiry, input: "", want: ""},
		{name: "expiry with slashes", field: setExpiry, input: "2026/12/12", wantErr: memory.ErrExpiryFormat},
		{name: "expiry day that does not exist", field: setExpiry, input: "2026-02-30", wantErr: memory.ErrExpiryFormat},
		{name: "expiry without zero padding", field: setExpiry, input: "2026-2-3", wantErr: memory.ErrExpiryFormat},
		{name: "content blank", field: setContent, input: " ", wantErr: memory.ErrEmpty},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var changes memory.Changes
			testCase.field(&changes, &testCase.input)

			cleaned, err := changes.Clean()

			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("Clean error = %v, want %v", err, testCase.wantErr)
			}
			if testCase.wantErr != nil {
				return
			}
			given := []*string{cleaned.Content, cleaned.Title, cleaned.Tag, cleaned.ExpiresAt}
			given = slices.DeleteFunc(given, func(value *string) bool { return value == nil })
			if len(given) != 1 || *given[0] != testCase.want {
				t.Fatalf("cleaned = %+v, want only %q", cleaned, testCase.want)
			}
		})
	}
}

func setContent(changes *memory.Changes, value *string) { changes.Content = value }
func setTitle(changes *memory.Changes, value *string)   { changes.Title = value }
func setTag(changes *memory.Changes, value *string)     { changes.Tag = value }
func setExpiry(changes *memory.Changes, value *string)  { changes.ExpiresAt = value }

// Feature: 相似記憶
//
//	Scenario: 同標籤加 2 分、顯示標題每個相同的字元二元組加 1 分，取 2 分以上
//	  Given 目標「ProjectX v2.3 部署時間」(ProjectX) 與同標籤、只有標題相近、只有一個二元組、毫不相干、標題只差空白標點的記憶
//	  When 取相似前 3 筆與前 10 筆
//	  Then 依分數高到低、同分 id 大者先；1 分與 0 分不列；目標自己不列；超過上限截掉
func Test_Similar_ScoresAndOrders(t *testing.T) {
	target := memory.Memory{ID: 231, Tag: "ProjectX", Title: "部署時間"}
	candidates := []memory.Memory{
		target,
		{ID: 17, Tag: "ProjectX", Title: "部署時間"}, // 2 + 3
		{ID: 18, Tag: "ProjectX", Title: "測試網址"}, // 2
		{ID: 19, Title: "部、署 時"},                 // 2：部署、署時
		{ID: 20, Title: "部署"},                    // 1
		{ID: 21, Tag: "部門", Title: "週報"},         // 0
		{ID: 22, Tag: "ProjectX", Title: "例會地點"}, // 2
		{ID: 23, Content: "部署時間改到晚上"},            // 3，以內容充當標題
	}
	ids := func(found []memory.Memory) []int64 {
		result := make([]int64, 0, len(found))
		for _, one := range found {
			result = append(result, one.ID)
		}
		return result
	}

	all := ids(memory.Similar(target, candidates, 10))
	top := ids(memory.Similar(target, candidates, 3))
	untagged := memory.Similar(memory.Memory{Title: "週末"}, []memory.Memory{{ID: 1, Title: "報表"}}, 3)

	if want := []int64{17, 23, 22, 19, 18}; !slices.Equal(all, want) {
		t.Fatalf("Similar = %v, want %v", all, want)
	}
	if want := []int64{17, 23, 22}; !slices.Equal(top, want) {
		t.Fatalf("Similar limited = %v, want %v", top, want)
	}
	if len(untagged) != 0 {
		t.Fatalf("two untagged memories sharing nothing must not be similar: %+v", untagged)
	}
}

// Feature: 記憶關鍵字比對
//
//	Scenario: 標題或內容的子字串、不分大小寫
//	  Given 標題含 ProjectX、內容含 18:00 的記憶
//	  When 以各種關鍵字比對
//	  Then 標題與內容都算、大小寫不拘；標籤不算
func Test_Memory_Contains_Table(t *testing.T) {
	stored := memory.Memory{Title: "ProjectX 部署", Content: "週五 18:00 上線", Tag: "部門"}

	for keyword, want := range map[string]bool{"projectx": true, "18:00": true, "上線": true, "部門": false, "週一": false} {
		if got := stored.Contains(keyword); got != want {
			t.Fatalf("Contains(%q) = %v, want %v", keyword, got, want)
		}
	}
}
