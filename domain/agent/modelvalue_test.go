package agent_test

import (
	"strings"
	"testing"

	"telebrain/domain/agent"
)

// Feature: model 與 effort 的輸入檢查
//
//	Scenario: 只收英數與 . _ : / - [ ]，最多 128 個字元；空字串代表沒有指定（go-agent-backends: Agent model and effort values are validated on input）
//	  Given 各家實際的模型 ID、effort，以及含 shell 字元、空白、非 ASCII 或超長的值
//	  When 檢查
//	  Then 前者通過，後者不通過
func Test_ValidModelValue(t *testing.T) {
	valid := []string{"", "opus", "claude-opus-4-1[1m]", "gpt-5.5", "claude-haiku-4.5", "gemini-3.8-flash-high", "openai/gpt-5:high", "model_x", "high", strings.Repeat("a", 128)}
	invalid := []string{"x&calc", "x&echo>injected", "a|b", "a<b", "a>b", "a^b", `a"b`, "a%PATH%", "a b", " opus", "opus\n", "a;b", "a(b)", "a!b", "a'b", "a`b", `a\b`, "a=b", "a,b", "a*", "模型", strings.Repeat("a", 129)}
	for _, value := range valid {
		if !agent.ValidModelValue(value) {
			t.Errorf("%q was refused", value)
		}
	}
	for _, value := range invalid {
		if agent.ValidModelValue(value) {
			t.Errorf("%q was accepted", value)
		}
	}
}
