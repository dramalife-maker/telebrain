package contracttests

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// adviceTimeout covers one inbox runtime poll (30s) plus analysis/delivery.
const adviceTimeout = 75 * time.Second

// startInboxAdvice starts with fake feed, whitelist, and advice_enabled.
func startInboxAdvice(t *testing.T, dm, group []int64, extra ...func(map[string]any)) (context.Context, *harness.Instance, *harness.FakeInboxFeed) {
	t.Helper()
	feed := harness.NewFakeInboxFeed(t)
	ctx := harness.NewContext(t, 3*time.Minute)
	mutate := harness.EnableInboxAdvice(dm, group)
	if len(extra) > 0 {
		base := mutate
		extras := append([]func(map[string]any){}, extra...)
		mutate = func(config map[string]any) {
			base(config)
			for _, fn := range extras {
				fn(config)
			}
		}
	}
	inst := harness.Start(ctx, t, harness.Options{
		InboxFeed:    feed,
		MutateConfig: mutate,
	})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.AdviceSuggestRule(),
		harness.ClassifierYesRule(),
		pingRule(),
	}})
	return ctx, inst, feed
}

// chatJSONLCount returns current JSONL line count (0 if the file is missing).
func chatJSONLCount(t *testing.T, inst *harness.Instance, chatID int64) int {
	t.Helper()
	if _, err := os.Stat(inst.ChatJSONLPath(chatID)); err != nil {
		return 0
	}
	return len(inst.ReadChatJSONL(t, chatID))
}

// ensureInboxConfigured restores the user client state flag after a feed exhaustion disable.
func ensureInboxConfigured(ctx context.Context, t *testing.T, inst *harness.Instance) {
	t.Helper()
	cfg := loadConfigObject(ctx, t, inst)
	inbox, _ := cfg["inbox"].(map[string]any)
	if inbox == nil {
		t.Fatal("inbox config missing")
	}
	if inbox["user_client_configured"] == true {
		return
	}
	// the settings API ignores the flag; the login of the account writes it
	inst.SetUserClientConfigured(t, true)
	putInboxConfig(ctx, t, inst, cfg, http.StatusOK)
	applied := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/settings/api/apply", nil).DecodeObject(t)
	if applied["ok"] != true {
		t.Fatalf("re-apply after ensureInboxConfigured: %v", applied)
	}
	harness.Eventually(t, startTimeoutLike(), "mode running after re-enable inbox", func() bool {
		status, err := inst.Console.GetStatus(ctx)
		return err == nil && status["mode"] == "running"
	})
}

func startTimeoutLike() time.Duration { return 45 * time.Second }

// forceAdviceTick restarts so the inbox runtime's first advice tick runs again.
func forceAdviceTick(ctx context.Context, t *testing.T, inst *harness.Instance) {
	t.Helper()
	inst.Restart(ctx, t)
	ensureInboxConfigured(ctx, t, inst)
}

// captureThenAdviceTick pushes messages, waits for JSONL, restarts to force an advice tick.
func captureThenAdviceTick(ctx context.Context, t *testing.T, inst *harness.Instance, feed *harness.FakeInboxFeed, chatID int64, messages ...harness.ObservedMessage) {
	t.Helper()
	before := chatJSONLCount(t, inst, chatID)
	feed.Push(messages...)
	inst.WaitChatJSONL(t, chatID, before+len(messages), eventTimeout)
	forceAdviceTick(ctx, t, inst)
}

// waitAdviceNotice waits for a home sendMessage containing the Advice marker.
func waitAdviceNotice(t *testing.T, inst *harness.Instance) harness.BotRequest {
	t.Helper()
	return inst.Bot.WaitDelivered(t, inst.ChatID, "（直接回覆此訊息以接續討論）", adviceTimeout)
}

// listAdvice returns GET /api/inbox advice entries.
func listAdvice(ctx context.Context, t *testing.T, inst *harness.Instance) []map[string]any {
	t.Helper()
	return harness.ReadAdviceList(t, getInbox(ctx, t, inst))
}

// getAdviceThread calls GET /api/inbox/advice/{id}/thread.
func getAdviceThread(ctx context.Context, t *testing.T, inst *harness.Instance, id int64, wantStatus int) map[string]any {
	t.Helper()
	path := "/api/inbox/advice/" + formatTodoID(float64(id)) + "/thread"
	return inst.Console.Expect(ctx, t, wantStatus, http.MethodGet, path, nil).DecodeObject(t)
}

// putInboxConfig PUTs a full settings config body (caller supplies the config object).
func putInboxConfig(ctx context.Context, t *testing.T, inst *harness.Instance, config map[string]any, wantStatus int) map[string]any {
	t.Helper()
	resp := inst.Console.Call(ctx, t, http.MethodPut, "/settings/api/config", config)
	if resp.Status != wantStatus {
		t.Fatalf("PUT config HTTP %d want %d: %s", resp.Status, wantStatus, resp.Body)
	}
	return resp.DecodeObject(t)
}

// loadConfigObject returns the nested config map from GET /settings/api/config.
func loadConfigObject(ctx context.Context, t *testing.T, inst *harness.Instance) map[string]any {
	t.Helper()
	raw := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)
	cfg, ok := raw["config"].(map[string]any)
	if !ok {
		t.Fatalf("config missing: %v", raw)
	}
	return cfg
}
