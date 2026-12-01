// Command fakecodex plays codex exec --json: it appends the arguments of every run to the file FAKECODEX_LOG names and
// answers the prompt, its last argument, with a fixed text.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// adviceReply is the answer to the initial analysis of an inbox suggestion.
const adviceReply = `{"decision":"suggest","duplicate_of":null,"summary":"codex 分析","facts":["來源有請求"],"questions":["範圍是什麼？"],"next_step":"回覆釐清","reply_draft":"請問細部範圍？"}`

func main() {
	if err := record(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	reply := "ok"
	prompt := os.Args[len(os.Args)-1]
	switch {
	case strings.Contains(prompt, "inbox discussion advisor"):
		reply = adviceReply
	case strings.Contains(prompt, "請求或待辦"):
		reply = "yes"
	}
	encoder := json.NewEncoder(os.Stdout)
	for _, event := range []any{
		map[string]any{"type": "thread.started", "thread_id": "fake-thread"},
		map[string]any{"type": "item.completed", "item": map[string]any{"id": "item_0", "type": "agent_message", "text": reply}},
		map[string]any{"type": "turn.completed"},
	} {
		_ = encoder.Encode(event)
	}
}

// record appends {"args":[...],"mcp_token":"..."} as one line.
func record() error {
	file, err := os.OpenFile(os.Getenv("FAKECODEX_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open the run log: %w", err)
	}
	defer file.Close()
	return json.NewEncoder(file).Encode(map[string]any{"args": os.Args[1:], "mcp_token": os.Getenv("TELEBRAIN_MCP_TOKEN")})
}
