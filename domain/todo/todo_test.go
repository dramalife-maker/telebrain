package todo

import (
	"errors"
	"strings"
	"testing"
)

func pointerTo(value string) *string { return &value }

// Feature: 待辦標題
//
//	Scenario: 標題去空白、不可空白、最多 200 字（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 各種標題
//	  When 呼叫 CleanTitle
//	  Then 回傳去空白的標題，或對應的錯誤
func Test_CleanTitle_Table(t *testing.T) {
	tests := []struct {
		name    string
		title   string
		want    string
		wantErr error
	}{
		{name: "trims", title: "  買牛奶  ", want: "買牛奶"},
		{name: "blank", title: "   ", wantErr: ErrBlankTitle},
		{name: "exactly 200 characters", title: strings.Repeat("字", 200), want: strings.Repeat("字", 200)},
		{name: "201 characters", title: strings.Repeat("字", 201), wantErr: ErrTitleTooLong},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := CleanTitle(testCase.title)

			if !errors.Is(err, testCase.wantErr) || got != testCase.want {
				t.Fatalf("CleanTitle = %q, %v", got, err)
			}
		})
	}
}

// Feature: 待辦參數
//
//	Scenario: 合併參數 patch（go-todos-mcp-events: Todo and todo type API parity）
//	  Given 既有參數與 patch
//	  When 呼叫 MergeParams
//	  Then 空字串刪除該鍵；超過 500 字的值或超過 20 個鍵回錯誤
func Test_MergeParams_Table(t *testing.T) {
	tooMany := map[string]string{}
	for index := range 21 {
		tooMany[string(rune('a'+index))] = "v"
	}
	tests := []struct {
		name    string
		current *string
		patch   map[string]string
		want    map[string]string
		wantErr error
	}{
		{name: "adds to nothing", patch: map[string]string{"a": "1"}, want: map[string]string{"a": "1"}},
		{name: "overwrites and keeps others", current: pointerTo(`{"a":"1","b":"2"}`), patch: map[string]string{"a": "9"}, want: map[string]string{"a": "9", "b": "2"}},
		{name: "empty value deletes the key", current: pointerTo(`{"a":"1","b":"2"}`), patch: map[string]string{"a": ""}, want: map[string]string{"b": "2"}},
		{name: "unparsable current starts over", current: pointerTo("not json"), patch: map[string]string{"a": "1"}, want: map[string]string{"a": "1"}},
		{name: "value of 501 characters", patch: map[string]string{"a": strings.Repeat("x", 501)}, wantErr: ErrParamValueTooLong},
		{name: "value of 500 characters", patch: map[string]string{"a": strings.Repeat("x", 500)}, want: map[string]string{"a": strings.Repeat("x", 500)}},
		{name: "21 keys", patch: tooMany, wantErr: ErrTooManyParams},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := MergeParams(testCase.current, testCase.patch)

			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("error = %v, want %v", err, testCase.wantErr)
			}
			if testCase.wantErr == nil && !equalStringMaps(got, testCase.want) {
				t.Fatalf("MergeParams = %v, want %v", got, testCase.want)
			}
		})
	}
}

func equalStringMaps(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

// Feature: 待辦顯示標題
//
//	Scenario: 標題為空時改用內文
//	  Given 有或沒有標題的待辦
//	  When 呼叫 DisplayTitle
//	  Then 有標題用標題，否則用內文
func Test_Todo_DisplayTitle_FallsBackToContent(t *testing.T) {
	if got := (Todo{Title: " 標題 ", Content: "內文"}).DisplayTitle(); got != "標題" {
		t.Fatalf("with title: %q", got)
	}
	if got := (Todo{Title: "  ", Content: "內文"}).DisplayTitle(); got != "內文" {
		t.Fatalf("without title: %q", got)
	}
}
