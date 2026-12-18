package agent

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/domain/usage"

	"pkg/taipei"
)

// runLogMessage is the message of the line written for every AI turn.
const runLogMessage = "ai run"

// Logged returns backend whose sessions write one Info line when a turn ends, in success, failure or time-out: the kind
// of domain.RunKindOf(ctx), agentName, the model and effort the session was opened with, the duration, ok and the token
// counts the backend reports. The line carries no prompt, answer or chat. Each turn is also given to recorder as a
// usage.Run with the tool calls the backend streamed during it (those streamed before the turn, as a resumed session
// replays its history, do not count) and, for a schedule turn, domain.ScheduleRefOf(ctx) and, for a studio turn,
// domain.StudioRefOf(ctx), on a context that ignores the
// turn's cancellation; a recorder error is a Warn line and never fails the turn. A nil recorder stores nothing. The
// returned backend answers the questions domain.RequireGated and domain.RequireAnalysis ask as backend does.
func Logged(backend domain.Backend, agentName string, recorder usage.Recorder) domain.Backend {
	return &loggedBackend{backend: backend, agent: agentName, recorder: recorder}
}

type loggedBackend struct {
	backend  domain.Backend
	agent    string
	recorder usage.Recorder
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
	tools := new(atomic.Int64)
	session, err := logged.backend.Open(ctx, countingTools(options, tools))
	if err != nil {
		return nil, err
	}
	return logged.wrap(session, options, tools), nil
}

// Resume implements domain.Backend.
func (logged *loggedBackend) Resume(ctx context.Context, id string, options domain.OpenOptions) (domain.Session, error) {
	tools := new(atomic.Int64)
	session, err := logged.backend.Resume(ctx, id, countingTools(options, tools))
	if err != nil {
		return nil, err
	}
	return logged.wrap(session, options, tools), nil
}

// countingTools is options whose event sink adds one to tools for every tool start, then passes the event on.
func countingTools(options domain.OpenOptions, tools *atomic.Int64) domain.OpenOptions {
	sink := options.OnEvent
	options.OnEvent = func(event domain.Event) {
		if event.Kind == domain.EventTool {
			tools.Add(1)
		}
		if sink != nil {
			sink(event)
		}
	}
	return options
}

// wrap keeps the images of a session that takes them.
func (logged *loggedBackend) wrap(session domain.Session, options domain.OpenOptions, tools *atomic.Int64) domain.Session {
	wrapped := &loggedSession{Session: session, agent: logged.agent, model: "default", recorder: logged.recorder, tools: tools}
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
	recorder             usage.Recorder
	tools                *atomic.Int64
}

// Prompt implements domain.Session.
func (logged *loggedSession) Prompt(ctx context.Context, text string) (domain.Finished, error) {
	logged.tools.Store(0)
	started := time.Now()
	finished, err := logged.Session.Prompt(ctx, text)
	logged.record(ctx, started, finished, err)
	return finished, err
}

func (logged *loggedSession) record(ctx context.Context, started time.Time, finished domain.Finished, err error) {
	duration := time.Since(started).Milliseconds()
	toolCalls := logged.tools.Swap(0)
	attributes := []any{
		"kind", string(domain.RunKindOf(ctx)), "agent", logged.agent, "model", logged.model, "effort", logged.effort,
		"duration_ms", duration, "ok", err == nil,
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
	logged.store(ctx, duration, toolCalls, finished, err)
}

// store gives the turn to the recorder.
func (logged *loggedSession) store(ctx context.Context, duration, toolCalls int64, finished domain.Finished, err error) {
	if logged.recorder == nil {
		return
	}
	kind := domain.RunKindOf(ctx)
	run := usage.Run{
		EndedAt: taipei.Now(), Kind: string(kind), Agent: logged.agent, Model: logged.model, Effort: logged.effort,
		DurationMS: duration, OK: err == nil, ToolCalls: toolCalls,
	}
	if ref, ok := domain.ScheduleRefOf(ctx); ok && kind == domain.RunSchedule {
		run.ScheduleID, run.ScheduleTitle = &ref.ID, &ref.Title
	}
	if ref, ok := domain.StudioRefOf(ctx); ok && isStudioKind(kind) {
		run.StudioID, run.StudioName = &ref.ID, &ref.Name
	}
	run.InputTokens, run.OutputTokens, run.CacheReadTokens, run.CacheWriteTokens = usage.NormalizedUsage(finished.Usage)
	storeCtx := context.WithoutCancel(ctx)
	if storeErr := logged.recorder.Record(storeCtx, run); storeErr != nil {
		slog.WarnContext(storeCtx, "ai run not stored", "kind", string(kind), "error", storeErr)
	}
}

// isStudioKind tells whether kind is the job of a studio session or of the turn that reads its report.
func isStudioKind(kind domain.RunKind) bool {
	return kind == domain.RunStudioWindow || kind == domain.RunStudioWorker || kind == domain.RunStudioResult
}

type loggedImageSession struct {
	*loggedSession
	images domain.ImageSession
}

var _ domain.ImageSession = (*loggedImageSession)(nil)

// PromptWithImages implements domain.ImageSession.
func (logged *loggedImageSession) PromptWithImages(ctx context.Context, text string, images []string) (domain.Finished, error) {
	logged.tools.Store(0)
	started := time.Now()
	finished, err := logged.images.PromptWithImages(ctx, text, images)
	logged.record(ctx, started, finished, err)
	return finished, err
}
