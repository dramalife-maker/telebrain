package query

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"telebrain/domain/todosync"
)

// SuggestTimeout is how long the analysis of a tool list may take.
const SuggestTimeout = 120 * time.Second

// ToolLister lists the tools of a server; *ProbeTools is one.
type ToolLister interface {
	Handle(ctx context.Context, probe Probe) ([]todosync.RemoteTool, error)
}

// ToolServer lists the tools of a server and calls one of them with the credentials of the probe; *ProbeTools is one.
type ToolServer interface {
	ToolLister
	Call(ctx context.Context, probe Probe, tool string, args map[string]any) (todosync.ToolResult, error)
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

// SuggestConnector proposes the settings of a connector for the tools of a server. It stores nothing and calls only the
// read-only tools that are the options source of a suggested parameter.
type SuggestConnector struct {
	tools     ToolServer
	suggester Suggester
	timeout   time.Duration
}

// NewSuggestConnector creates the query.
func NewSuggestConnector(tools ToolServer, suggester Suggester) *SuggestConnector {
	return &SuggestConnector{tools: tools, suggester: suggester, timeout: SuggestTimeout}
}

// WithTimeout sets how long the analysis may take and returns the query.
func (query *SuggestConnector) WithTimeout(timeout time.Duration) *SuggestConnector {
	query.timeout = timeout
	return query
}

// Handle lists the tools of the server as ProbeTools does (its errors are returned as they are), has the agent propose
// the settings for them and checks the proposal against the tool names, the templates and the status map. A failed
// analysis is an *AnalysisError. Then every parameter with an options source is sampled (see sampleParam); sampling
// never fails the suggestion and stays within the timeout of the analysis.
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
	query.sampleOptions(analysisCtx, probe, token, tools, &suggestion)
	return suggestion, nil
}

// sampleOptions fills suggestion.Sampled for the parameters that have an options source.
func (query *SuggestConnector) sampleOptions(ctx context.Context, probe Probe, token string, tools []todosync.RemoteTool, suggestion *todosync.Suggestion) {
	for index := range suggestion.Params {
		param := &suggestion.Params[index]
		if param.OptionsSource == nil {
			continue
		}
		if suggestion.Sampled == nil {
			suggestion.Sampled = map[string]todosync.SampledOptions{}
		}
		suggestion.Sampled[param.Name] = query.sampleParam(ctx, probe, token, tools, param)
	}
}

// sampleParam calls the tool of the options source of param once when it is read-only, has the agent choose the paths
// from the shape of the result and parses the result with them. When the parse succeeds param takes the chosen paths and
// the options are returned; in every other case param keeps its paths and the note says why.
func (query *SuggestConnector) sampleParam(ctx context.Context, probe Probe, token string, tools []todosync.RemoteTool, param *todosync.Param) todosync.SampledOptions {
	source := *param.OptionsSource
	if !slices.ContainsFunc(tools, func(tool todosync.RemoteTool) bool { return tool.Name == source.Tool && tool.ReadOnly() }) {
		return todosync.SampledOptions{Note: todosync.NotReadOnlyNote}
	}
	failed := func(note, logged string) todosync.SampledOptions {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			note = "分析逾時"
		}
		slog.WarnContext(ctx, "sampling the options of a suggested parameter failed", "param", param.Name, "tool", source.Tool, "error", logged)
		return todosync.SampledOptions{Note: note}
	}
	result, err := query.tools.Call(ctx, probe, source.Tool, source.Args)
	if err == nil && result.IsError {
		err = &todosync.ToolError{Text: result.Text}
	}
	if err != nil {
		return failed(todosync.OptionsErrorText(err, token), todosync.OptionsLogText(err, token))
	}
	shape := todosync.ResultShape(result)
	if shape == "" {
		options, err := todosync.ParseOptions(source, result)
		if err != nil {
			return failed(todosync.OptionsErrorText(err, token), todosync.OptionsLogText(err, token))
		}
		return todosync.SampledOptions{Options: options}
	}
	answer, err := query.suggester.Suggest(ctx, todosync.BuildOptionsPathsPrompt(*param, source.Tool, shape))
	if err != nil {
		return failed("分析選項路徑失敗："+todosync.OptionsErrorText(err, token), "分析選項路徑失敗")
	}
	picked := source
	if picked.ListPath, picked.ValuePath, picked.LabelPath, err = todosync.ParseOptionsPaths(answer); err != nil {
		return failed(todosync.OptionsErrorText(err, token), todosync.OptionsLogText(err, token))
	}
	options, err := todosync.ParseOptions(picked, result)
	if err != nil {
		return failed(todosync.OptionsErrorText(err, token), todosync.OptionsLogText(err, token))
	}
	if len(options) == 0 {
		return failed("選項來源回傳的清單是空的", "選項來源回傳的清單是空的")
	}
	param.OptionsSource = &picked
	return todosync.SampledOptions{Options: options}
}
