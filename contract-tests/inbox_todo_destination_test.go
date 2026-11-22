package contracttests

import (
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

const secretMask = "__KEEP__"

// Feature: inbox-todo-destination — defaults and validation
func Test_Inbox_TodoDestination_DefaultsAndRejects(t *testing.T) {
	verifies(t, "inbox-todo-destination", "Todo destination is a single global setting defaulting to mytodo")
	verifies(t, "inbox-todo-destination", "Destination Bearer token is masked in settings")

	ctx, inst := startInstance(t)
	cfg := loadConfigObject(ctx, t, inst)
	inbox := cfg["inbox"].(map[string]any)
	if inbox["todo_destination"] != "mytodo" {
		t.Fatalf("default destination = %v", inbox["todo_destination"])
	}

	inbox["todo_destination"] = "mcp_agent"
	inbox["todo_mcp_name"] = "notion"
	inbox["todo_mcp_url"] = ""
	inbox["todo_mcp_token"] = "secret-abc"
	putInboxConfig(ctx, t, inst, cfg, http.StatusBadRequest)

	cfg = loadConfigObject(ctx, t, inst)
	inbox = cfg["inbox"].(map[string]any)
	if inbox["todo_destination"] != "mytodo" {
		t.Fatalf("destination after bad save = %v", inbox["todo_destination"])
	}

	inbox["todo_destination"] = "mcp_agent"
	inbox["todo_mcp_name"] = "notion"
	inbox["todo_mcp_url"] = "http://127.0.0.1:9/"
	inbox["todo_mcp_token"] = ""
	putInboxConfig(ctx, t, inst, cfg, http.StatusBadRequest)

	inbox["todo_mcp_token"] = "secret-abc"
	putInboxConfig(ctx, t, inst, cfg, http.StatusOK)
	cfg = loadConfigObject(ctx, t, inst)
	inbox = cfg["inbox"].(map[string]any)
	if inbox["todo_mcp_token"] != secretMask {
		t.Fatalf("token not masked: %v", inbox["todo_mcp_token"])
	}
	inbox["todo_mcp_token"] = secretMask
	inbox["todo_instruction"] = "寫進收件匣資料庫"
	putInboxConfig(ctx, t, inst, cfg, http.StatusOK)
}

// Feature: inbox-todo-destination — mytodo marker via advice accept
func Test_Inbox_TodoDestination_MytodoMarker(t *testing.T) {
	verifies(t, "inbox-todo-destination", "Todo content carries a record id marker")
	verifies(t, "inbox-todo-destination", "Sinks return an opaque ref and failures leave the record unprocessed")

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(930, inboxGroupID, true, "@alice 請加入待辦標記", true),
	)
	_ = waitAdviceNotice(t, inst)
	adviceID := int64(readNumber(t, listAdvice(ctx, t, inst)[0], "id"))

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost,
		"/api/inbox/advice/"+formatTodoID(float64(adviceID))+"/accept", nil)
	harness.Eventually(t, eventTimeout, "todo with id marker", func() bool {
		body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todos", nil).DecodeObject(t)
		for _, item := range readList(t, body, "todos") {
			todo, _ := item.(map[string]any)
			content := formatAny(todo["content"])
			if strings.Contains(content, "id: ") && strings.Contains(content, formatTodoID(float64(inboxGroupID))) {
				return true
			}
		}
		return false
	})
	items := listAdvice(ctx, t, inst)
	for _, item := range items {
		if int64(readNumber(t, item, "id")) == adviceID {
			if item["todo_ref"] == nil || item["todo_ref"] == "" {
				t.Fatalf("todo_ref missing after mytodo accept: %v", item)
			}
			return
		}
	}
	t.Fatalf("advice %d missing after accept", adviceID)
}

// Feature: inbox-todo-destination — mcp_agent sink via advice accept
func Test_Inbox_TodoDestination_McpAgent(t *testing.T) {
	verifies(t, "inbox-todo-destination", "mcp_agent sink runs an isolated one-shot session mounting only the destination MCP")
	verifies(t, "inbox-todo-destination", "mcp_agent sink failure conditions")
	verifies(t, "contract-tests", "mcp_agent destination")

	mcp := harness.NewFakeMCP(t)
	mcp.RequireAuth("sink-token")
	mcp.SetTools([]map[string]any{{
		"name":        "create_task",
		"description": "create",
		"inputSchema": map[string]any{"type": "object"},
	}})
	mcp.SetScripts([]harness.MCPToolScript{{
		Match: "create_task", ResultJSON: map[string]any{"id": "EXT-42"},
	}})

	ctx, inst, feed := startInboxAdvice(t, nil, []int64{inboxGroupID},
		harness.EnableTodoDestinationMcpAgent("notion", mcp.URL(), "sink-token", "寫進收件匣資料庫"),
	)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.AdviceSuggestRule(),
		harness.ClassifierYesRule(),
		harness.McpAgentMissingRefRule(),
		pingRule(),
	}})
	captureThenAdviceTick(ctx, t, inst, feed, inboxGroupID,
		harness.ObservedText(940, inboxGroupID, true, "@alice 請寫到 notion", true),
	)
	_ = waitAdviceNotice(t, inst)
	adviceID := int64(readNumber(t, listAdvice(ctx, t, inst)[0], "id"))

	failResp := inst.Console.Call(ctx, t, http.MethodPost,
		"/api/inbox/advice/"+formatTodoID(float64(adviceID))+"/accept", nil)
	t.Logf("missing REF accept HTTP %d: %s", failResp.Status, failResp.Body)
	harness.Eventually(t, adviceTimeout, "failed sink keeps null todo_ref", func() bool {
		for _, item := range listAdvice(ctx, t, inst) {
			if int64(readNumber(t, item, "id")) == adviceID {
				return item["todo_ref"] == nil || item["todo_ref"] == ""
			}
		}
		return false
	})

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		harness.AdviceSuggestRule(),
		harness.ClassifierYesRule(),
		harness.McpAgentRefRule("https://notion.example/p1"),
		pingRule(),
	}})
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost,
		"/api/inbox/advice/"+formatTodoID(float64(adviceID))+"/accept", nil)
	harness.Eventually(t, adviceTimeout, "advice todo_ref from mcp_agent", func() bool {
		for _, item := range listAdvice(ctx, t, inst) {
			if int64(readNumber(t, item, "id")) == adviceID {
				ref, _ := item["todo_ref"].(string)
				return ref == "https://notion.example/p1"
			}
		}
		return false
	})
	prompt := inst.Agent.WaitPrompt(t, "<<<INBOX_ITEM_BEGIN>>>", adviceTimeout)
	if !strings.Contains(prompt, "id:") || !strings.Contains(prompt, "寫進收件匣資料庫") {
		t.Fatalf("mcp_agent prompt missing marker/instruction")
	}
	if !strings.Contains(prompt, "REF:") {
		t.Fatal("mcp_agent prompt missing REF instruction")
	}
}

func minLen(s string, n int) int {
	if len(s) < n {
		return len(s)
	}
	return n
}
