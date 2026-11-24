package environment

import "testing"

// Feature: 測試用 tick 觸發路由的開關
//
//	Scenario: 只有 TELEBRAIN_TEST_TICK_TRIGGERS 的值為 1 時才啟用（go-inbox-advice: Proactive advice parity）
//	  Given 不同的環境變數值
//	  When 呼叫 ResolveTestTickTriggers
//	  Then 1 與前後有空白的 1 啟用；未設、空白、0、true、11 都不啟用
func Test_ResolveTestTickTriggers(t *testing.T) {
	tests := map[string]bool{"": false, "  ": false, "0": false, "true": false, "11": false, "1": true, " 1 ": true}
	for value, want := range tests {
		got := ResolveTestTickTriggers(func(name string) string {
			if name != EnvTestTickTriggers {
				t.Fatalf("read %q", name)
			}
			return value
		})
		if got != want {
			t.Errorf("value %q: enabled = %v, want %v", value, got, want)
		}
	}
}
