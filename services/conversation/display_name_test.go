package conversation

import (
	"strings"
	"testing"
)

// Feature: 助理顯示名稱
//
//	Scenario: /project writable 的提醒用顯示名稱（assistant-display-name: Operator-facing text uses the display name）
//	  Given 顯示名稱「小美」與沒有設定名稱的指令執行器
//	  When 把專案改成唯讀
//	  Then 前者提醒「若小美還記得舊權限」，後者「若助理還記得舊權限」
func Test_Commands_DisplayName_InTheResetHint(t *testing.T) {
	named, _, _ := newProjectRunner(t)
	named.WithAssistantName("小美")
	plain, _, _ := newProjectRunner(t)

	namedReply := named.Run(t.Context(), topicMessage("/project writable alpha off", ""))
	plainReply := plain.Run(t.Context(), topicMessage("/project writable alpha off", ""))

	if !strings.Contains(namedReply, "\n若小美還記得舊權限，打 /reset 清脈絡。") || !strings.Contains(plainReply, "\n若助理還記得舊權限，打 /reset 清脈絡。") {
		t.Fatalf("named %q, plain %q", namedReply, plainReply)
	}
}
