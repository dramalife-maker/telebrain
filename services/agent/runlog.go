package agent

import (
	"context"
	"log/slog"
	"time"

	domain "telebrain/domain/agent"
)

// runLogMessage is the message of the line written for every AI turn.
const runLogMessage = "ai run"

// Logged returns backend whose sessions write one Info line when a turn ends, in success, failure or time-out: the kind
// of domain.RunKindOf(ctx), agentName, the model and effort the session was opened with, the duration, ok and the token
// counts the backend reports. The line carries no prompt, answer or chat. The returned backend answers the questions
// domain.RequireGated and domain.RequireAnalysis ask as backend does.
func Logged(backend domain.Backend, agentName string) domain.Backend {
	return &loggedBackend{backend: backend, agent: agentName}
}

type loggedBackend struct {
	backend domain.Backend
	agent   string
}

// Unwrap is the backend that runs the sessions.
func (logged *loggedBackend) Unwrap() domain.Backend { return logged.backend }

// EnforcesPermissionGate implements domain.GateAware.
func (logged *loggedBackend) EnforcesPermissionGate() bool {
	aware, ok := logged.backend.(domain.GateAware)
	return ok && aware.EnforcesPermissionGate()
}

// AsksBeforeEveryTool implements domain.EveryToolAsker.
func (logged *loggedBackend) AsksBeforeEveryTool() bool {
	asker, ok := logged.backend.(domain.EveryToolAsker)
	return ok && asker.AsksBeforeEveryTool()
}

// RunsIsolatedAnalysis implements domain.IsolatedAnalyzer.
func (logged *loggedBackend) RunsIsolatedAnalysis() bool {
	analyzer, ok := logged.backend.(domain.IsolatedAnalyzer)
	return ok && analyzer.RunsIsolatedAnalysis()
}

// Open implements domain.Backend.
func (logged *loggedBackend) Open(ctx context.Context, options domain.OpenOptions) (domain.Session, error) {
	session, err := logged.backend.Open(ctx, options)
	if err != nil {
		return nil, err
	}
	return logged.wrap(session, options), nil
}

// Resume implements domain.Backend.
func (logged *loggedBackend) Resume(ctx context.Context, id string, options domain.OpenOptions) (domain.Session, error) {
	session, err := logged.backend.Resume(ctx, id, options)
	if err != nil {
		return nil, err
	}
	return logged.wrap(session, options), nil
}

// wrap keeps the images of a session that takes them.
func (logged *loggedBackend) wrap(session domain.Session, options domain.OpenOptions) domain.Session {
	wrapped := &loggedSession{Session: session, agent: logged.agent, model: "default"}
	if options.Model != nil && *options.Model != "" {
		wrapped.model = *options.Model
	}
	if options.Effort != nil {
		wrapped.effort = *options.Effort
	}
	if images, ok := session.(domain.ImageSession); ok {
		return &loggedImageSession{loggedSession: wrapped, images: images}
	}
	return wrapped
}

type loggedSession struct {
	domain.Session
	agent, model, effort string
}

// Prompt implements domain.Session.
func (logged *loggedSession) Prompt(ctx context.Context, text string) (domain.Finished, error) {
	started := time.Now()
	finished, err := logged.Session.Prompt(ctx, text)
	logged.record(ctx, started, finished, err)
	return finished, err
}

func (logged *loggedSession) record(ctx context.Context, started time.Time, finished domain.Finished, err error) {
	attributes := []any{
		"kind", string(domain.RunKindOf(ctx)), "agent", logged.agent, "model", logged.model, "effort", logged.effort,
		"duration_ms", time.Since(started).Milliseconds(), "ok", err == nil,
	}
	if usage := finished.Usage; usage != nil {
		for _, count := range []struct {
			name  string
			value *int64
		}{
			{"input_tokens", usage.InputTokens}, {"output_tokens", usage.OutputTokens},
			{"cache_read_tokens", usage.CacheReadTokens}, {"cache_write_tokens", usage.CacheWriteTokens},
		} {
			if count.value != nil {
				attributes = append(attributes, count.name, *count.value)
			}
		}
	}
	slog.InfoContext(context.WithoutCancel(ctx), runLogMessage, attributes...)
}

type loggedImageSession struct {
	*loggedSession
	images domain.ImageSession
}

var _ domain.ImageSession = (*loggedImageSession)(nil)

// PromptWithImages implements domain.ImageSession.
func (logged *loggedImageSession) PromptWithImages(ctx context.Context, text string, images []string) (domain.Finished, error) {
	started := time.Now()
	finished, err := logged.images.PromptWithImages(ctx, text, images)
	logged.record(ctx, started, finished, err)
	return finished, err
}
