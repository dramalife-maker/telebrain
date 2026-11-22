package contracttests

import (
	"context"
	"net/http"
	"testing"

	"telebrain/contract-tests/harness"
)

const (
	inboxGroupID = int64(-100777)
	inboxDMID    = int64(111)
)

// startInbox starts an instance with fake feed and inbox enabled for the given whitelists.
func startInbox(t *testing.T, dm, group []int64) (context.Context, *harness.Instance, *harness.FakeInboxFeed) {
	t.Helper()
	feed := harness.NewFakeInboxFeed(t)
	ctx := harness.NewContext(t, testTimeout)
	inst := harness.Start(ctx, t, harness.Options{
		InboxFeed:    feed,
		MutateConfig: harness.EnableInbox(dm, group),
	})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.ClassifierYesRule(),
		pingRule(),
	}})
	return ctx, inst, feed
}

// runDigest calls inbox_digest_run via MCP and returns the tool text.
func runDigest(ctx context.Context, t *testing.T, inst *harness.Instance) string {
	t.Helper()
	client := inst.NewMCPClient(ctx, t)
	return inst.CallTool(ctx, t, client, "inbox_digest_run", nil)
}

// getInbox calls GET /api/inbox.
func getInbox(ctx context.Context, t *testing.T, inst *harness.Instance) map[string]any {
	t.Helper()
	return inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/inbox", nil).DecodeObject(t)
}
