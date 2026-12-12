package heartbeat_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"telebrain/domain/heartbeat"
)

// Feature: 心跳清單
//
//	Scenario: 沒有可檢查的內容（空白、只有標題、空的清單項目、只有勾選框）算空清單，有任何一行文字就不是（go-heartbeat-followups: Heartbeat parity）
//	  Given 各種 HEARTBEAT.md 內容
//	  When 判斷是否為空清單
//	  Then 空字串、空白、標題、「-」「*」「- 」「- [ ]」「* [x]」為空；「- 檢查部署」「純文字一行」「- [ ] 做事」不是
//
// spectra-scenario: heartbeat / File with content is embedded in the prompt / emptiness judgement
func Test_IsEmptyChecklist(t *testing.T) {
	empty := []string{"", "  \n\n", "# Heartbeat\n", "# a\n\n## b\n-\n*\n- \n- [ ]\n* [x]\n- [X] \n"}
	filled := []string{"- 檢查部署", "# h\n純文字一行", "- [ ] 做事", "* a", "# h\n-\n- b"}
	for _, content := range empty {
		if !heartbeat.IsEmptyChecklist(content) {
			t.Errorf("%q should be empty", content)
		}
	}
	for _, content := range filled {
		if heartbeat.IsEmptyChecklist(content) {
			t.Errorf("%q should not be empty", content)
		}
	}
}

// Feature: 心跳回覆
//
//	Scenario: 含 HEARTBEAT_OK 且移除後剩餘不超過 300 字元就靜默；帶檔案一律送出；沒有 token 就送出（go-heartbeat-followups: Heartbeat parity）
//	  Given 各種回覆文字
//	  When 判斷是否靜默
//	  Then 「HEARTBEAT_OK」「 HEARTBEAT_OK。 」與剩 300 字元的靜默；剩 301 字元、帶檔案、沒有 token 的不靜默
func Test_IsSilentReply(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		hasFiles bool
		want     bool
	}{
		{"token alone", "HEARTBEAT_OK", false, true},
		{"token with a mark", " HEARTBEAT_OK。 ", false, true},
		{"remainder at the limit", "HEARTBEAT_OK" + strings.Repeat("字", 300), false, true},
		{"remainder over the limit", "HEARTBEAT_OK" + strings.Repeat("字", 301), false, false},
		{"files are always sent", "HEARTBEAT_OK", true, false},
		{"no token", "部署失敗，請查看", false, false},
		{"token twice", "HEARTBEAT_OK HEARTBEAT_OK", false, true},
	}
	for _, testCase := range cases {
		if got := heartbeat.IsSilentReply(testCase.text, testCase.hasFiles); got != testCase.want {
			t.Errorf("%s: %v, want %v", testCase.name, got, testCase.want)
		}
	}
}

// Feature: 心跳清單工具
//
//	Scenario: 新增、列出、移除清單項目：新檔帶標題、重複不再加、空白被拒、可用編號或原文移除、找不到不改檔（go-heartbeat-followups: Heartbeat parity）
//	  Given 不存在的清單檔
//	  When 加入「watch  deploys」（多個空白）、再加相同項目、再加第二項、列出、以編號 1 與原文移除、移除不存在的 5
//	  Then 新檔為「# Heartbeat\n- watch deploys\n」；重複回 exists 且檔案不變；列出依檔案順序；移除後檔案只剩標題與剩下的項目；不存在的回「找不到清單項目 "5"。」
func Test_ChecklistAddListRemove(t *testing.T) {
	created, item, exists, err := heartbeat.AddItem("", true, "  watch \n deploys ")
	if err != nil || exists || item != "watch deploys" || created != "# Heartbeat\n- watch deploys\n" {
		t.Fatalf("create: %q %q %v %v", created, item, exists, err)
	}
	same, _, again, _ := heartbeat.AddItem(created, false, "watch deploys")
	second, _, _, _ := heartbeat.AddItem(created, false, "check new PRs")
	_, _, _, blank := heartbeat.AddItem(created, false, "  ")
	noNewline, _, _, _ := heartbeat.AddItem("- a", false, "b")
	if !again || same != created || !errors.Is(blank, heartbeat.ErrEmptyItem) || noNewline != "- a\n- b\n" {
		t.Fatalf("again %v %q, blank %v, %q", again, same, blank, noNewline)
	}
	if got := heartbeat.ListItems(second); !reflect.DeepEqual(got, []string{"watch deploys", "check new PRs"}) {
		t.Fatalf("items = %q", got)
	}

	afterNumber, removedNumber, numberErr := heartbeat.RemoveItem(second, "1")
	afterText, removedText, textErr := heartbeat.RemoveItem(afterNumber, "check new PRs")
	_, _, unknownErr := heartbeat.RemoveItem(second, "5")

	if numberErr != nil || removedNumber != "watch deploys" || afterNumber != "# Heartbeat\n- check new PRs\n" || textErr != nil || removedText != "check new PRs" || afterText != "# Heartbeat\n" {
		t.Fatalf("remove: %q %q / %q %q (%v %v)", afterNumber, removedNumber, afterText, removedText, numberErr, textErr)
	}
	if unknownErr == nil || unknownErr.Error() != `找不到清單項目 "5"。` {
		t.Fatalf("unknown = %v", unknownErr)
	}
}

// Feature: 心跳提示
//
//	Scenario: 心跳 prompt 以 [heartbeat] 開頭，要求照清單逐項處理，後接清單原文；HEARTBEAT_OK 的出口由 run 的開場說，這裡不再說（go-heartbeat-followups: Heartbeat parity）
//	  Given 一份清單
//	  When 組出 prompt
//	  Then 以「[heartbeat] 」開頭、要求嚴格照清單逐項處理、不含 HEARTBEAT_OK、結尾為清單
//
// spectra-scenario: heartbeat / File with content is embedded in the prompt
func Test_BuildPrompt(t *testing.T) {
	prompt := heartbeat.BuildPrompt("- check mail\n")

	if !strings.HasPrefix(prompt, "[heartbeat] ") || !strings.Contains(prompt, "嚴格依照下列 HEARTBEAT.md 清單逐項檢查並處理") ||
		strings.Contains(prompt, heartbeat.Token) || !strings.HasSuffix(prompt, "\n\n- check mail\n") {
		t.Fatalf("prompt = %q", prompt)
	}
}
