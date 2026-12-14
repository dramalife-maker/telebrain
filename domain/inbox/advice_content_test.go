package inbox_test

import (
	"testing"
	"time"

	"telebrain/domain/inbox"
)

// Feature: 由建議組待辦內文
//
//	Scenario: 問題帶答案，空段省略，原文含分隔線照原樣（advice-todo-sync: Whole-advice todos record their auto-written content）
//	  Given 有答案、無答案、原文與摘要含 --- 的建議
//	  When 組內文
//	  Then 依序是摘要、下一步、待釐清（已答的接 → 答案）、分隔線與原始訊息
func Test_AdviceContent_Table(t *testing.T) {
	const origin = "[inbox] 客戶群 (-100123)\r\n---\nid: -100123:_:9001\n---\n請查一下  \n"
	const wantOrigin = "[inbox] 客戶群 (-100123)\n---\nid: -100123:_:9001\n---\n請查一下"
	const result = `{"decision":"suggest","title":"t","summary":"要報價單\n---\n急","next_step":"寄報價","questions":["要幾份？"," ","何時要？"]}`
	tests := []struct {
		name, result, answers, origin, want string
		readable                            bool
	}{
		{"no answer", result, "", origin, "摘要\n要報價單\n---\n急\n\n下一步\n寄報價\n\n待釐清\n- 要幾份？\n- 何時要？\n\n---\n原始訊息\n" + wantOrigin, true},
		{"answered", result, `{"0":" 30 份 ","2":"週五\n前"}`, origin, "摘要\n要報價單\n---\n急\n\n下一步\n寄報價\n\n待釐清\n- 要幾份？ → 30 份\n- 何時要？ → 週五 前\n\n---\n原始訊息\n" + wantOrigin, true},
		{"blank and unreadable answers", result, `{"0":"  "}`, "原文", "摘要\n要報價單\n---\n急\n\n下一步\n寄報價\n\n待釐清\n- 要幾份？\n- 何時要？\n\n---\n原始訊息\n原文", true},
		{"no origin", `{"decision":"suggest","title":"t","summary":"s"}`, "not json", "", "摘要\ns", true},
		{"unreadable result", `{"summary":"s"}`, "", "原文", "", false},
		{"no result", "", "", "原文", "", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			content, readable := inbox.AdviceContent(optionalText(test.result), optionalText(test.answers), test.origin)

			if readable != test.readable || content != test.want {
				t.Fatalf("readable %v, content %q", readable, content)
			}
		})
	}
}

func optionalText(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

// Feature: 由建議組待辦內文
//
//	Scenario: 同步的內文頂端有台灣時間的一行；比對時不算它（advice-todo-sync: Advice changes update the todo content）
//	  Given UTC 的時間與一份內文
//	  When 加上時間戳行再去掉
//	  Then 時間戳是台灣時間；去掉後回到原文；沒有時間戳的原文不變
func Test_SyncStamp(t *testing.T) {
	at := time.Date(2026, 12, 14, 16, 30, 0, 0, time.UTC)
	const content = "摘要\ns\n\n---\n原始訊息\n原文"

	stamped := inbox.StampSynced(content, at)

	if stamped != "12/15 00:30 依建議更新\n\n"+content {
		t.Fatalf("stamped %q", stamped)
	}
	for _, text := range []string{stamped, content} {
		if got := inbox.WithoutSyncStamp(text); got != content {
			t.Errorf("without the stamp of %q: %q", text, got)
		}
	}
}

// Feature: 由建議組待辦內文
//
//	Scenario: 來源訊息的原文用聊天室與話題名稱，沒有名稱時用編號（advice-todo-sync: Whole-advice todos record their auto-written content）
//	  Given 有名稱與沒有名稱的訊息
//	  When 組原文
//	  Then 與 TodoContent 相同
func Test_RecordOrigin(t *testing.T) {
	chat, topic, thread, text := "客戶群", "報價", "7", "嗨"
	named := inbox.Record{ChatID: -100, ChatTitle: &chat, ThreadID: &thread, ThreadTitle: &topic, MessageID: 5, Text: &text}
	unnamed := inbox.Record{ChatID: -100, MessageID: 5, Text: &text}

	if got := inbox.RecordOrigin(named); got != inbox.TodoContent(named, "客戶群", "報價") {
		t.Errorf("named %q", got)
	}
	if got := inbox.RecordOrigin(unnamed); got != inbox.TodoContent(unnamed, "-100", "—") {
		t.Errorf("unnamed %q", got)
	}
}
