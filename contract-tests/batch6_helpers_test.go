package contracttests

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"telebrain/contract-tests/harness"
)

const (
	projectReadonly = "readonly"
	projectWritable = "writable-proj"
	mcpAllowTitle   = "send_message"
)

// bindProject switches the main chat to project and waits until a prompted session uses that cwd.
func bindProject(t *testing.T, inst *harness.Instance, name string) {
	t.Helper()
	reply := commandReply(t, inst, 0, "/project switch "+name)
	if !containsAny([]string{reply}, projectSwitched) && !containsAny([]string{reply}, name) {
		t.Fatalf("switch reply = %q", reply)
	}
	harness.Eventually(t, eventTimeout, "cwd bound to "+name, func() bool {
		for _, session := range inst.Agent.ListPromptedSessions() {
			if samePath(session.Cwd, projectPath(inst, name)) {
				return true
			}
		}
		return false
	})
}

// askPermissionOnPrompt sets a script that asks for permission then replies, sends text, and waits for the decision.
func askPermissionOnPrompt(t *testing.T, inst *harness.Instance, prompt, kind, title string) harness.PermissionResult {
	t.Helper()
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.PermissionAskRule(prompt, kind, title, "ack"),
	}})
	before := len(inst.Agent.ListPermissions())
	say(inst, inst.UserID, 0, prompt)
	harness.Eventually(t, eventTimeout, "permission logged", func() bool {
		return len(inst.Agent.ListPermissions()) > before
	})
	results := inst.Agent.ListPermissions()
	return results[len(results)-1]
}

// disableAgentViaConfig sets agents[name].enabled=false through the settings config API and restarts.
func disableAgentViaConfig(ctx context.Context, t *testing.T, inst *harness.Instance, name string) {
	t.Helper()
	raw := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)
	config, ok := raw["config"].(map[string]any)
	if !ok {
		config = raw
	}
	agents, ok := config["agents"].(map[string]any)
	if !ok {
		t.Fatalf("config has no agents: %v", raw)
	}
	agent, ok := agents[name].(map[string]any)
	if !ok {
		t.Fatalf("agent %q missing: %v", name, agents)
	}
	agent["enabled"] = false
	saved := inst.Console.Call(ctx, t, http.MethodPut, "/settings/api/config", config)
	if saved.Status != http.StatusOK {
		t.Fatalf("PUT config: HTTP %d %s", saved.Status, saved.Body)
	}
	inst.Restart(ctx, t)
}

// boolPtr returns a pointer to value for optional JSON fields.
func boolPtr(value bool) *bool { return &value }

// ensureDir creates directory and returns its path.
func ensureDir(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// tempProjectDir creates a directory under the instance for API project tests.
func tempProjectDir(t *testing.T, inst *harness.Instance, name string) string {
	t.Helper()
	return ensureDir(t, filepath.Join(inst.Dir, "api-projects", name))
}
