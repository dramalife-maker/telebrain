package sse

import (
	"reflect"
	"strings"
	"testing"
)

// Feature: SSE 解析
//
//	Scenario: 解析具名事件、多行 data 與註解
//	  Given 含註解行、具名事件、多行 data 與預設事件的串流
//	  When 呼叫 Read
//	  Then 依序收到各事件且略過註解
func Test_Read_ParsesEvents_Table(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []Event
	}{
		{
			name:  "named event after a comment",
			input: ": ping\n\nevent: hello\ndata: {}\n\n",
			want:  []Event{{Name: "hello", Data: "{}"}},
		},
		{
			name:  "multi-line data is joined with newlines",
			input: "event: todos\ndata: a\ndata: b\n\n",
			want:  []Event{{Name: "todos", Data: "a\nb"}},
		},
		{
			name:  "default event has no name",
			input: "data: plain\n\n",
			want:  []Event{{Data: "plain"}},
		},
		{
			name:  "unterminated final event is still delivered",
			input: "event: tail\ndata: x",
			want:  []Event{{Name: "tail", Data: "x"}},
		},
		{
			name:  "CRLF line endings",
			input: "event: a\r\ndata: 1\r\n\r\n",
			want:  []Event{{Name: "a", Data: "1"}},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var got []Event
			err := Read(strings.NewReader(testCase.input), func(event Event) bool {
				got = append(got, event)
				return true
			})
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			if !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("events = %v, want %v", got, testCase.want)
			}
		})
	}
}

// Feature: SSE 解析
//
//	Scenario: 呼叫端要求停止
//	  Given 含兩個事件的串流
//	  When 處理函式在第一個事件後回傳 false
//	  Then 只處理一個事件
func Test_Read_StopsWhenHandlerReturnsFalse_AfterFirstEvent(t *testing.T) {
	input := "event: a\ndata: 1\n\nevent: b\ndata: 2\n\n"
	handledCount := 0

	if err := Read(strings.NewReader(input), func(Event) bool {
		handledCount++
		return false
	}); err != nil {
		t.Fatalf("Read: %v", err)
	}
	if handledCount != 1 {
		t.Fatalf("handler ran %d times, want 1", handledCount)
	}
}
