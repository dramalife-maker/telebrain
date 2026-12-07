// Command fakecodex plays codex exec --json: it reads the prompt from standard input, as the last argument "-" asks for,
// appends the arguments and the prompt of every run to the file FAKECODEX_LOG names and answers with a fixed text. With
// the arguments "debug models" it plays codex debug models instead.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// adviceReply is the answer to the initial analysis of an inbox suggestion.
const adviceReply = `{"decision":"suggest","title":"確認活動範圍","duplicate_of":null,"summary":"codex 分析","facts":["來源有請求"],"questions":["範圍是什麼？"],"next_step":"回覆釐清","reply_draft":"請問細部範圍？"}`

func main() {
	if len(os.Args) == 3 && os.Args[1] == "debug" && os.Args[2] == "models" {
		listModels()
		return
	}
	if os.Args[len(os.Args)-1] != "-" {
		fmt.Fprintln(os.Stderr, "the prompt must come from standard input")
		os.Exit(1)
	}
	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	prompt := string(input)
	if err := record(prompt); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	reply := "ok"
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

// listModels plays codex debug models: it prints the content of the file FAKECODEX_MODELS_FILE names, and fails while
// that file does not exist. It counts its runs in the file FAKECODEX_MODELS_RUNS names when that is set.
func listModels() {
	if path := os.Getenv("FAKECODEX_MODELS_RUNS"); path != "" {
		if file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			_, _ = file.WriteString("run\n")
			_ = file.Close()
		}
	}
	content, err := os.ReadFile(os.Getenv("FAKECODEX_MODELS_FILE"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "codex is not signed in")
		os.Exit(1)
	}
	_, _ = os.Stdout.Write(content)
}

// record appends {"args":[...],"stdin":"...","mcp_token":"..."} as one line.
func record(prompt string) error {
	file, err := os.OpenFile(os.Getenv("FAKECODEX_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open the run log: %w", err)
	}
	defer file.Close()
	return json.NewEncoder(file).Encode(map[string]any{"args": os.Args[1:], "stdin": prompt, "mcp_token": os.Getenv("TELEBRAIN_MCP_TOKEN")})
}
