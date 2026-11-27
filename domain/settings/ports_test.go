package settings

import "testing"

// Feature: 首次啟動的 port
//
//	Scenario: 取範圍內第一個可用的 port（setup-wizard: Free MCP port on first start）
//	  Given 範圍 8765–8865 的各種占用情形
//	  When 找第一個可用的 port
//	  Then 取最小的可用值；上下界都算在內；全滿時回 false；範圍外的 port 不會被問到
func Test_FirstFreePort_Table(t *testing.T) {
	tests := []struct {
		name   string
		isFree func(port uint16) bool
		want   uint16
		found  bool
	}{
		{name: "default free", isFree: func(uint16) bool { return true }, want: 8765, found: true},
		{name: "default taken", isFree: func(port uint16) bool { return port != 8765 }, want: 8766, found: true},
		{name: "only the last one free", isFree: func(port uint16) bool { return port == 8865 }, want: 8865, found: true},
		{name: "all taken", isFree: func(uint16) bool { return false }},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var asked []uint16

			port, found := FirstFreePort(func(candidate uint16) bool {
				asked = append(asked, candidate)
				return testCase.isFree(candidate)
			})

			if port != testCase.want || found != testCase.found {
				t.Fatalf("FirstFreePort = %d, %v", port, found)
			}
			for _, candidate := range asked {
				if candidate < 8765 || candidate > 8865 {
					t.Fatalf("asked about %d", candidate)
				}
			}
		})
	}
}
