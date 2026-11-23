package query

import (
	"context"
	"errors"
	"time"

	"telebrain/domain/todosync"
)

// SuggestTimeout is how long the analysis of a tool list may take.
const SuggestTimeout = 120 * time.Second

// ToolLister lists the tools of a server; *ProbeTools is one.
type ToolLister interface {
	Handle(ctx context.Context, probe Probe) ([]todosync.RemoteTool, error)
}

// Suggester asks an agent, in a session that has no tools, for the answer to a prompt.
type Suggester interface {
	Suggest(ctx context.Context, prompt string) (string, error)
}

// AnalysisError is a suggestion that could not be made although the server answered: the agent failed, was too slow, or
// proposed settings that do not fit the tools. Message never carries the token of the server.
type AnalysisError struct {
	Message  string
	TimedOut bool
}

// Error implements error.
func (err *AnalysisError) Error() string { return err.Message }

// SuggestConnector proposes the settings of a connector for the tools of a server. It stores nothing and calls no tool of
// the server.
type SuggestConnector struct {
	tools     ToolLister
	suggester Suggester
	timeout   time.Duration
}

// NewSuggestConnector creates the query.
func NewSuggestConnector(tools ToolLister, suggester Suggester) *SuggestConnector {
	return &SuggestConnector{tools: tools, suggester: suggester, timeout: SuggestTimeout}
}

// WithTimeout sets how long the analysis may take and returns the query.
func (query *SuggestConnector) WithTimeout(timeout time.Duration) *SuggestConnector {
	query.timeout = timeout
	return query
}

// Handle lists the tools of the server as ProbeTools does (its errors are returned as they are), has the agent propose
// the settings for them and checks the proposal against the tool names, the templates and the status map. A failed
// analysis is an *AnalysisError.
func (query *SuggestConnector) Handle(ctx context.Context, probe Probe) (todosync.Suggestion, error) {
	tools, err := query.tools.Handle(ctx, probe)
	if err != nil {
		return todosync.Suggestion{}, err
	}
	token := ""
	if probe.Token != nil {
		token = *probe.Token
	}
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	analysisCtx, cancel := context.WithTimeout(ctx, query.timeout)
	defer cancel()
	answer, err := query.suggester.Suggest(analysisCtx, todosync.BuildSuggestPrompt(tools))
	switch {
	case errors.Is(analysisCtx.Err(), context.DeadlineExceeded):
		return todosync.Suggestion{}, &AnalysisError{Message: "分析逾時", TimedOut: true}
	case err != nil:
		return todosync.Suggestion{}, &AnalysisError{Message: todosync.ScrubSecret(err.Error(), token)}
	}
	suggestion, err := todosync.ParseSuggestion(answer, names)
	if err != nil {
		return todosync.Suggestion{}, &AnalysisError{Message: todosync.ScrubSecret(err.Error(), token)}
	}
	return suggestion, nil
}
