package agent

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	domain "telebrain/domain/agent"
)

// IsolatedTurn is one prompt of an agent in a new session in a temporary directory, with no MCP server and every
// permission refused except reading Images; the session is closed again afterwards. Unless OwnPrompt is set the session requires the agent to
// ask before every tool, and a caller must first check domain.RequireGated, or domain.RequireAnalysis when it sets
// Analysis.
type IsolatedTurn struct {
	// DirectoryPrefix names the temporary directory.
	DirectoryPrefix string
	Timeout         time.Duration
	// OpenFailed and PromptFailed prefix the error of a session that did not open and of a prompt that failed; blank
	// prefixes leave the error as it is.
	OpenFailed, PromptFailed string
	// OwnPrompt says that the prompt holds only the operator's own words: the session then asks before every tool only
	// where the backend can. False means that the prompt may carry text of others.
	OwnPrompt bool
	// Analysis opens the session as domain.OpenOptions.IsolatedAnalysis: the turn only analyses untrusted content and
	// needs no tool.
	Analysis bool
	// Images are the absolute paths of the image files the turn may read.
	Images []string
	// Kind names the job of the turn in the usage log; blank leaves the kind of ctx.
	Kind domain.RunKind
}

// refuseAll is the permission gate of an isolated turn.
type refuseAll struct{}

func (refuseAll) Allow(context.Context, domain.PermissionAsk) bool { return false }

// Run sends prompt and returns the text the agent answered.
func (turn IsolatedTurn) Run(ctx context.Context, resolved domain.Resolved, prompt string) (string, error) {
	directory, err := os.MkdirTemp("", turn.DirectoryPrefix)
	if err != nil {
		return "", fmt.Errorf("create the %s directory: %w", turn.DirectoryPrefix, err)
	}
	defer os.RemoveAll(directory)

	var mutex sync.Mutex
	var chunks []string
	session, err := resolved.Backend.Open(ctx, domain.OpenOptions{
		Cwd: directory, Mode: domain.ModeAuto, Gate: turn.gate(), Model: resolved.Model, Effort: resolved.Effort,
		AskBeforeEveryTool: !turn.OwnPrompt || domain.AsksBeforeEveryTool(resolved),
		IsolatedAnalysis:   turn.Analysis,
		ReadsImages:        len(turn.Images) > 0,
		OnEvent: func(event domain.Event) {
			if event.Kind == domain.EventText {
				mutex.Lock()
				chunks = append(chunks, event.Text)
				mutex.Unlock()
			}
		},
	})
	if err != nil {
		return "", prefixed(turn.OpenFailed, err)
	}
	if turn.Kind != "" {
		ctx = domain.WithRunKind(ctx, turn.Kind)
	}
	turnCtx, cancel := context.WithTimeout(ctx, turn.Timeout)
	promptErr := turn.promptTurn(turnCtx, session, directory, prompt)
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
