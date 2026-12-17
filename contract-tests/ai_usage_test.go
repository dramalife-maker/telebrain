package contracttests

import (
	"net/http"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: ai-usage — every AI turn is stored and summed by the usage API
func Test_AIUsage_ChatTurnIsCountedByTheUsageAPI(t *testing.T) {
	verifies(t, "ai-usage", "Every AI turn is stored as a usage row")
	verifies(t, "ai-usage", "Usage API")
	ctx, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})

	inst.Bot.SendText(inst.ChatID, inst.UserID, "ping")
	inst.Bot.WaitExactDelivered(t, inst.ChatID, "pong", eventTimeout)

	var chat map[string]any
	var body map[string]any
	harness.Eventually(t, eventTimeout, "the chat turn is counted", func() bool {
		body = inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/usage?range=today", nil).DecodeObject(t)
		chat = nil
		for _, element := range readList(t, body, "by_source") {
			if source := element.(map[string]any); source["key"] == "chat" {
				chat = source
			}
		}
		return chat != nil
	})
	if body["range"] != "today" || body["first_recorded_at"] == nil {
		t.Fatalf("usage = %v", body)
	}
	if readString(t, chat, "label") != "主對話" || readNumber(t, chat, "runs") < 1 {
		t.Fatalf("chat source = %v", chat)
	}
	totals := readObject(t, body, "totals")
	if readNumber(t, totals, "runs") < readNumber(t, chat, "runs") {
		t.Fatalf("totals = %v", totals)
	}
	if len(readList(t, body, "series")) == 0 {
		t.Fatalf("series empty: %v", body)
	}

	fallback := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/usage?range=year", nil).DecodeObject(t)
	if fallback["range"] != "7d" || len(readList(t, fallback, "series")) != 7 {
		t.Fatalf("unknown range = %v", fallback)
	}
}
