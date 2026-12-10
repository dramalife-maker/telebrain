package contracttests

import (
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: ai-run-log — every AI turn writes one usage line in the log
func Test_AIRunLog_ChatTurnIsLoggedWithoutItsText(t *testing.T) {
	verifies(t, "ai-run-log", "Every AI turn writes one usage log line")
	_, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})

	inst.Bot.SendText(inst.ChatID, inst.UserID, "ping")
	inst.Bot.WaitExactDelivered(t, inst.ChatID, "pong", eventTimeout)

	var lines []string
	harness.Eventually(t, eventTimeout, "the chat turn is logged", func() bool {
		lines = nil
		// console mode writes the log to standard output; the tray writes the same lines to the daily file
		for _, line := range strings.Split(inst.ReadOutput(), "\n") {
			if strings.Contains(line, `msg="ai run"`) {
				lines = append(lines, line)
			}
		}
		return strings.Contains(strings.Join(lines, "\n"), "kind=chat")
	})
	for _, line := range lines {
		for _, want := range []string{"agent=fake", "model=", "duration_ms=", "ok=true"} {
			if !strings.Contains(line, want) {
				t.Errorf("line lacks %s: %s", want, line)
			}
		}
		if strings.Contains(line, "ping") || strings.Contains(line, "pong") || strings.Contains(line, "kind=unknown") {
			t.Errorf("line carries text or has no kind: %s", line)
		}
	}
	if !strings.Contains(strings.Join(lines, "\n"), "kind=session_open") {
		t.Errorf("the silent turns of the new session are not logged: %q", lines)
	}
}
