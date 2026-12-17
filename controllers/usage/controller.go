// Package usage serves the AI usage API of the console.
package usage

import (
	"log/slog"
	"time"

	usagequery "telebrain/application/usage/query"
	"telebrain/controllers/handler"

	errorpkg "pkg/error"
	"pkg/taipei"
)

// Controller handles /api/usage.
type Controller struct {
	usage *usagequery.GetUsage
}

// NewController creates the controller.
func NewController(getUsage *usagequery.GetUsage) *Controller {
	return &Controller{usage: getUsage}
}

// Query is the query string of GET /api/usage.
type Query struct {
	Range string `query:"range"`
}

// Tokens is the token sums of the reported turns.
type Tokens struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
	Total      int64 `json:"total"`
}

// Totals is the totals of the range.
type Totals struct {
	Runs           int64  `json:"runs"`
	Failed         int64  `json:"failed"`
	ToolCalls      int64  `json:"tool_calls"`
	AvgDurationMS  *int64 `json:"avg_duration_ms"`
	Tokens         Tokens `json:"tokens"`
	UnreportedRuns int64  `json:"unreported_runs"`
}

// Source is the turns of one use; TokensTotal is null when none of them reported tokens.
type Source struct {
	Key            string `json:"key"`
	Kind           string `json:"kind"`
	Label          string `json:"label"`
	Runs           int64  `json:"runs"`
	Failed         int64  `json:"failed"`
	ToolCalls      int64  `json:"tool_calls"`
	AvgDurationMS  *int64 `json:"avg_duration_ms"`
	TokensTotal    *int64 `json:"tokens_total"`
	UnreportedRuns int64  `json:"unreported_runs"`
}

// Backend is the turns of one agent and model; TokensTotal is null when none of them reported tokens.
type Backend struct {
	Agent          string `json:"agent"`
	Model          string `json:"model"`
	Runs           int64  `json:"runs"`
	Failed         int64  `json:"failed"`
	AvgDurationMS  *int64 `json:"avg_duration_ms"`
	TokensTotal    *int64 `json:"tokens_total"`
	UnreportedRuns int64  `json:"unreported_runs"`
}

// Point is the turns of one hour (HH:00) or one day (YYYY-MM-DD).
type Point struct {
	Bucket         string `json:"bucket"`
	Runs           int64  `json:"runs"`
	TokensTotal    *int64 `json:"tokens_total"`
	UnreportedRuns int64  `json:"unreported_runs"`
}

// Response is the body of GET /api/usage. Times are RFC 3339 in Taiwan time; FirstRecordedAt is null when nothing is
// stored.
type Response struct {
	Range           string    `json:"range"`
	Since           string    `json:"since"`
	FirstRecordedAt *string   `json:"first_recorded_at"`
	Totals          Totals    `json:"totals"`
	BySource        []Source  `json:"by_source"`
	ByBackend       []Backend `json:"by_backend"`
	Series          []Point   `json:"series"`
}

// Get returns the AI usage of today, the last 7 days or the last 30 days.
func (controller *Controller) Get(req *handler.QueryRequest[Query]) (Response, error) {
	result, err := controller.usage.Handle(req.Ctx.Context(), req.Query.Range)
	if err != nil {
		slog.Error("could not read the ai usage", "error", err)
		return Response{}, errorpkg.ErrUnknown.Err().WithMessage("讀取 AI 用量失敗").WithCause(err)
	}
	return newResponse(result), nil
}

func newResponse(result usagequery.Usage) Response {
	totals := result.Totals
	response := Response{
		Range: string(result.Range),
		Since: rfc3339(result.Since),
		Totals: Totals{
			Runs: totals.Runs, Failed: totals.Failed, ToolCalls: totals.ToolCalls, AvgDurationMS: totals.AvgDurationMS,
			Tokens:         Tokens{Input: totals.Tokens.Input, Output: totals.Tokens.Output, CacheRead: totals.Tokens.CacheRead, CacheWrite: totals.Tokens.CacheWrite, Total: totals.Tokens.Total},
			UnreportedRuns: totals.Unreported,
		},
		BySource:  make([]Source, 0, len(result.Sources)),
		ByBackend: make([]Backend, 0, len(result.Backends)),
		Series:    make([]Point, 0, len(result.Series)),
	}
	if result.FirstRecordedAt != nil {
		first := rfc3339(*result.FirstRecordedAt)
		response.FirstRecordedAt = &first
	}
	for _, source := range result.Sources {
		response.BySource = append(response.BySource, Source{
			Key: source.Key, Kind: source.Kind, Label: source.Label, Runs: source.Runs, Failed: source.Failed, ToolCalls: source.ToolCalls,
			AvgDurationMS: source.AvgDurationMS, TokensTotal: source.TokensTotal(), UnreportedRuns: source.Unreported,
		})
	}
	for _, backend := range result.Backends {
		response.ByBackend = append(response.ByBackend, Backend{
			Agent: backend.Agent, Model: backend.Model, Runs: backend.Runs, Failed: backend.Failed,
			AvgDurationMS: backend.AvgDurationMS, TokensTotal: backend.TokensTotal(), UnreportedRuns: backend.Unreported,
		})
	}
	for _, point := range result.Series {
		response.Series = append(response.Series, Point{Bucket: point.Bucket, Runs: point.Runs, TokensTotal: point.TokensTotal(), UnreportedRuns: point.Unreported})
	}
	return response
}

func rfc3339(at time.Time) string { return taipei.In(at).Format(time.RFC3339) }
