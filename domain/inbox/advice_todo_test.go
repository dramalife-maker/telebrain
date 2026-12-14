package inbox_test

import (
	"testing"

	"telebrain/domain/inbox"
)

const originContent = "[inbox] 客戶群 (-100123)\nthread: — (null)\nfrom: 小美\nmsg: 9001\nid: -100123:_:9001\n---\n請查一下"

// Feature: 從建議加入的待辦
//
//	Scenario: 標題用 AI 標題；內文依序是摘要、下一步、待釐清、分隔線與原始訊息，空的段落省略，不放已知事實；沒有可讀結果時沿用 [inbox] 格式（inbox-proactive-advice: Todo added from an advice carries the advice's summary）
//	  Given 各段齊全、缺段、沒有標題、沒有結果與讀不懂的結果
//	  When 組待辦
//	  Then 標題與內文如各列
//
// spectra-scenario: inbox-proactive-advice / Advice todo uses the AI title and summary
// spectra-scenario: inbox-proactive-advice / Empty sections are omitted
func Test_AdviceTodo_Table(t *testing.T) {
	const tail = "---\n原始訊息\n" + originContent
	tests := []struct {
		name, result, title, content string
	}{
		{
			"every section", `{"decision":"suggest","title":"查標籤並回覆 Danny","summary":"標籤為 0","facts":["不放"],"questions":["哪個玩家？","何時發生？"],"next_step":"查紀錄後回覆"}`,
			"查標籤並回覆 Danny", "摘要\n標籤為 0\n\n下一步\n查紀錄後回覆\n\n待釐清\n- 哪個玩家？\n- 何時發生？\n\n" + tail,
		},
		{
			"no question", `{"decision":"suggest","title":"t","summary":"s","questions":[],"next_step":"n"}`,
			"t", "摘要\ns\n\n下一步\nn\n\n" + tail,
		},
		{
			"blank questions and no summary", `{"decision":"suggest","title":"t","summary":"  ","questions":[""," "],"next_step":"n"}`,
			"t", "下一步\nn\n\n" + tail,
		},
		{
			"no next step", `{"decision":"suggest","title":"t","summary":"s","questions":["q"],"next_step":""}`,
			"t", "摘要\ns\n\n待釐清\n- q\n\n" + tail,
		},
		{
			"nothing but a title", `{"decision":"suggest","title":" t "}`,
			"t", tail,
		},
		{
			"no title", `{"decision":"suggest","summary":"s"}`,
			"[inbox] 客戶群 (-100123)", "摘要\ns\n\n" + tail,
		},
		{"unreadable result", `{"summary":"s"}`, "[inbox] 客戶群 (-100123)", originContent},
		{"no result", "", "[inbox] 客戶群 (-100123)", originContent},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var result *string
			if test.result != "" {
				result = &test.result
			}

			title, content := inbox.AdviceTodo(result, nil, originContent)

			if title != test.title || content != test.content {
				t.Fatalf("title %q, content %q", title, content)
			}
		})
	}
}
