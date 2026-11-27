package settings

import "fmt"

// The ports a first start picks the MCP port from, both included.
const (
	FirstStartPortMin uint16 = 8765
	FirstStartPortMax uint16 = 8865
)

// NoFreePortMessage tells the operator that no port of the first-start range can be bound.
func NoFreePortMessage() string {
	return fmt.Sprintf("%d 到 %d 的 port 都被占用，請關掉占用它們的程式後再試", FirstStartPortMin, FirstStartPortMax)
}

// FirstFreePort returns the lowest port of the first-start range that isAvailable accepts; false when none does.
func FirstFreePort(isAvailable func(port uint16) bool) (uint16, bool) {
	for port := FirstStartPortMin; port <= FirstStartPortMax; port++ {
		if isAvailable(port) {
			return port, true
		}
	}
	return 0, false
}
