package memory_test

import (
	"errors"
	"strings"
	"testing"

	"telebrain/domain/memory"
)

func text(value string) *string { return &value }

// Feature: 長期記憶範圍
//
//	Scenario: 可見與自己的範圍（go-commands-memory: Long-term memory parity）
//	  Given 全域、聊天室主聊天、話題 11 的記憶
//	  When 以主聊天、話題 11、話題 12 的身分判斷可見與擁有
//	  Then 全域對所有人可見但不屬於任何人；其他記憶只對完全相同的 chat 與 thread 可見且屬於它
func Test_Memory_Visibility_Table(t *testing.T) {
	global := memory.Memory{ID: 1}
	main := memory.Memory{ID: 2, Scope: memory.Scope{ChatID: text("1001")}}
	topic := memory.Memory{ID: 3, Scope: memory.Scope{ChatID: text("1001"), ThreadID: text("11")}}
	viewers := map[string]memory.Scope{
		"main":      {ChatID: text("1001")},
		"topic 11":  {ChatID: text("1001"), ThreadID: text("11")},
		"topic 12":  {ChatID: text("1001"), ThreadID: text("12")},
		"other":     {ChatID: text("2002")},
		"no chat":   {},
		"no chat 2": {ThreadID: text("11")},
	}
	tests := []struct {
		memory  memory.Memory
		viewer  string
		visible bool
		owned   bool
	}{
		{global, "main", true, false}, {global, "no chat", true, false},
		{main, "main", true, true}, {main, "topic 11", false, false}, {main, "other", false, false}, {main, "no chat", false, false},
		{topic, "topic 11", true, true}, {topic, "topic 12", false, false}, {topic, "main", false, false}, {topic, "no chat 2", false, false},
	}
	for _, testCase := range tests {
		viewer := viewers[testCase.viewer]
		if got := testCase.memory.VisibleTo(viewer); got != testCase.visible {
			t.Fatalf("memory %d VisibleTo(%s) = %v", testCase.memory.ID, testCase.viewer, got)
		}
		if got := testCase.memory.OwnedBy(viewer); got != testCase.owned {
			t.Fatalf("memory %d OwnedBy(%s) = %v", testCase.memory.ID, testCase.viewer, got)
		}
	}
}

// Feature: 長期記憶內容
//
//	Scenario: 去空白並檢查長度（go-commands-memory: Long-term memory parity）
//	  Given 空白、剛好上限與超過上限的內容
//	  When 呼叫 CleanContent
//	  Then 空白回 ErrEmpty，超過 1200 字回 ErrTooLong，其餘去空白後通過
func Test_CleanContent_Table(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{name: "trimmed", input: "  回覆要短 ", want: "回覆要短"},
		{name: "blank", input: " \n ", wantErr: memory.ErrEmpty},
		{name: "at the limit", input: strings.Repeat("字", memory.MaxChars), want: strings.Repeat("字", memory.MaxChars)},
		{name: "over the limit", input: strings.Repeat("字", memory.MaxChars+1), wantErr: memory.ErrTooLong},
		{name: "spaces do not count", input: " " + strings.Repeat("字", memory.MaxChars) + " ", want: strings.Repeat("字", memory.MaxChars)},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := memory.CleanContent(testCase.input)

			if !errors.Is(err, testCase.wantErr) || got != testCase.want {
				t.Fatalf("CleanContent = %q, %v", got, err)
			}
		})
	}
}

// Feature: 長期記憶清單文字
//
//	Scenario: 每筆一行，全域加標記（go-commands-memory: Long-term memory parity）
//	  Given 一筆全域與一筆話題記憶
//	  When 呼叫 FormatList
//	  Then 得到「M-1: [全域] …」與「M-2: …」兩行
func Test_FormatList(t *testing.T) {
	got := memory.FormatList([]memory.Memory{
		{ID: 1, Content: "全域規則"},
		{ID: 2, Content: "話題的事", Scope: memory.Scope{ChatID: text("1001")}},
	})

	if got != "M-1: [全域] 全域規則\nM-2: 話題的事" {
		t.Fatalf("FormatList = %q", got)
	}
}
