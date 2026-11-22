package inbox

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"telebrain/domain/agent"
)

// isolatedTurn is one prompt of an agent in a new session in a temporary directory, with no MCP server and every
// permission refused; the session is closed again afterwards. The agent must honor the permission gate.
type isolatedTurn struct {
	// DirectoryPrefix names the temporary directory.
	DirectoryPrefix string
	Timeout         time.Duration
	// OpenFailed and PromptFailed prefix the error of a session that did not open and of a prompt that failed; blank
	// prefixes leave the error as it is.
	OpenFailed, PromptFailed string
}

// run sends prompt and returns the text the agent answered.
func (turn isolatedTurn) run(ctx context.Context, resolved agent.Resolved, prompt string) (string, error) {
	directory, err := os.MkdirTemp("", turn.DirectoryPrefix)
	if err != nil {
		return "", fmt.Errorf("create the %s directory: %w", turn.DirectoryPrefix, err)
	}
	defer os.RemoveAll(directory)

	var mutex sync.Mutex
	var chunks []string
	session, err := resolved.Backend.Open(ctx, agent.OpenOptions{
		Cwd: directory, Mode: agent.ModeAuto, Gate: denyAll{}, Model: resolved.Model, Effort: resolved.Effort,
		OnEvent: func(event agent.Event) {
			if event.Kind == agent.EventText {
				mutex.Lock()
				chunks = append(chunks, event.Text)
				mutex.Unlock()
			}
		},
	})
	if err != nil {
		return "", prefixed(turn.OpenFailed, err)
	}
	turnCtx, cancel := context.WithTimeout(ctx, turn.Timeout)
	_, promptErr := session.Prompt(turnCtx, prompt)
	cancel()
	_ = session.Close(context.WithoutCancel(ctx))
	if promptErr != nil {
		return "", prefixed(turn.PromptFailed, promptErr)
	}
	mutex.Lock()
	defer mutex.Unlock()
	return strings.Join(chunks, ""), nil
}

func prefixed(prefix string, err error) error {
	if prefix == "" {
		return err
	}
	return fmt.Errorf("%s%w", prefix, err)
}
