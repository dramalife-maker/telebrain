package inbox

import (
	"context"
	"time"

	"telebrain/domain/agent"
	domain "telebrain/domain/inbox"
	agentservice "telebrain/services/agent"
)

// DefaultAdviceTimeout is how long one analysis or re-evaluation turn may run; it is shorter than the retry delay.
const DefaultAdviceTimeout = 5 * time.Minute

// AdviceAnalyzer runs the text-only turns of the advice analysis and returns the raw answer of the agent.
type AdviceAnalyzer interface {
	// Analyze judges the snapshot of a new batch; open are the unresolved advice a duplicate may refer to. photos are the
	// photos of the turn, as for the other turns; the turn may read the loaded ones and no other file.
	Analyze(ctx context.Context, snapshot string, open, skipped []domain.OpenSuggestion, photos []domain.PromptPhoto) (string, error)
	// Reevaluate judges the new messages of a topic against one delivered advice.
	Reevaluate(ctx context.Context, input string, level domain.ReevalLevel, today string, photos []domain.PromptPhoto) (string, error)
	// ReevaluateGroup judges the new messages of a topic against its group of delivered advice.
	ReevaluateGroup(ctx context.Context, input string, levels map[int64]domain.ReevalLevel, today string, photos []domain.PromptPhoto) (string, error)
}

// AgentAdviceAnalyzer runs every turn as an isolated session of the agent the brain runs on: a new session in a
// temporary directory, no MCP server and every permission refused except reading the photos of the turn. The turns
// carry untrusted chat text, so the agent must pass domain.RequireAnalysis.
type AgentAdviceAnalyzer struct {
	Resolver agent.Resolver
	// AgentName is the agent that answers; it is read for every turn.
	AgentName func(ctx context.Context) (string, error)
	// Timeout bounds one turn; zero is DefaultAdviceTimeout.
	Timeout time.Duration
}

var (
	_ AdviceAnalyzer = (*AgentAdviceAnalyzer)(nil)
	_ QuestionWriter = (*AgentAdviceAnalyzer)(nil)
)

// Analyze implements AdviceAnalyzer.
func (analyzer *AgentAdviceAnalyzer) Analyze(ctx context.Context, snapshot string, open, skipped []domain.OpenSuggestion, photos []domain.PromptPhoto) (string, error) {
	return analyzer.run(ctx, domain.BuildAdvicePrompt(snapshot, open, skipped), photos)
}

// Reevaluate implements AdviceAnalyzer.
func (analyzer *AgentAdviceAnalyzer) Reevaluate(ctx context.Context, input string, level domain.ReevalLevel, today string, photos []domain.PromptPhoto) (string, error) {
	return analyzer.run(ctx, domain.BuildReevalPrompt(input, level, today), photos)
}

// ReevaluateGroup implements AdviceAnalyzer.
func (analyzer *AgentAdviceAnalyzer) ReevaluateGroup(ctx context.Context, input string, levels map[int64]domain.ReevalLevel, today string, photos []domain.PromptPhoto) (string, error) {
	return analyzer.run(ctx, domain.BuildGroupReevalPrompt(input, levels, today), photos)
}

// Write implements QuestionWriter: one isolated turn that holds the input snapshot of one advice and nothing else.
func (analyzer *AgentAdviceAnalyzer) Write(ctx context.Context, snapshot string) (string, error) {
	return analyzer.run(ctx, domain.BuildAutoQuestionPrompt(snapshot), nil)
}

func (analyzer *AgentAdviceAnalyzer) run(ctx context.Context, prompt string, photos []domain.PromptPhoto) (string, error) {
	name, err := analyzer.AgentName(ctx)
	if err != nil {
		return "", err
	}
	resolved, err := analyzer.Resolver.Resolve(ctx, name)
	if err != nil {
		return "", err
	}
	if err := agent.RequireAnalysis(name, resolved); err != nil {
		return "", err
	}
	timeout := analyzer.Timeout
	if timeout <= 0 {
		timeout = DefaultAdviceTimeout
	}
	return agentservice.IsolatedTurn{
		Analysis:        true,
		Images:          domain.PhotoPaths(photos),
		DirectoryPrefix: "telebrain-advice-", Timeout: timeout,
		OpenFailed: "開啟 ACP 分析 session 失敗：", PromptFailed: "ACP 分析推論失敗：",
	}.Run(ctx, resolved, prompt+domain.PhotoSection(photos))
}
