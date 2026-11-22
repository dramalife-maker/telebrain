package contracttests

import (
	"context"
	"net/http"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

const (
	heartbeatIntervalMin = 1
	heartbeatTimeout     = 85 * time.Second
	followupTimeout      = 45 * time.Second
	checklistItemWatch   = "watch deploys"
	checklistItemPRs     = "check new PRs"
	followupSummary      = "最終結果ABC"
	followupProgressText = "進度：還在跑"
)

// withFastHeartbeat enables a 1-minute heartbeat covering now±1h in Asia/Taipei.
func withFastHeartbeat(config map[string]any) {
	withFastScheduler(config)
	hours := harness.ActiveHoursAround(time.Now(), time.Hour, time.Hour)
	harness.EnableHeartbeat(heartbeatIntervalMin, hours)(config)
}

// withHeartbeatOutsideNow enables heartbeat whose active_hours exclude the current local time.
func withHeartbeatOutsideNow(config map[string]any) {
	withFastScheduler(config)
	hours := harness.ActiveHoursExcluding(time.Now())
	harness.EnableHeartbeat(heartbeatIntervalMin, hours)(config)
}

// startHeartbeat starts with fast heartbeat + scheduler and optional extra mutators.
func startHeartbeat(t *testing.T, extra ...func(map[string]any)) (context.Context, *harness.Instance) {
	t.Helper()
	mutate := withFastHeartbeat
	if len(extra) > 0 {
		mutate = harness.ComposeConfig(append([]func(map[string]any){withFastHeartbeat}, extra...)...)
	}
	return startWith(t, harness.Options{MutateConfig: mutate, AgentNames: []string{"fake"}})
}

// waitHeartbeatPrompt waits for the first agent prompt containing [heartbeat].
func waitHeartbeatPrompt(t *testing.T, inst *harness.Instance) string {
	t.Helper()
	return inst.Agent.WaitPrompt(t, harness.HeartbeatPromptMarker, heartbeatTimeout)
}

// putHeartbeatConfig PUTs the full settings config and applies it.
func putHeartbeatConfig(ctx context.Context, t *testing.T, inst *harness.Instance, config map[string]any, wantStatus int) map[string]any {
	t.Helper()
	resp := inst.Console.Call(ctx, t, http.MethodPut, "/settings/api/config", config)
	if resp.Status != wantStatus {
		t.Fatalf("PUT config: HTTP %d want %d: %s", resp.Status, wantStatus, resp.Body)
	}
	if wantStatus != http.StatusOK {
		return resp.DecodeObject(t)
	}
	applied := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/settings/api/apply", nil).DecodeObject(t)
	if applied["ok"] != true {
		t.Fatalf("apply: %v", applied)
	}
	return resp.DecodeObject(t)
}
