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
	// photos of the turn, as for the other turns; the turn may read the loaded ones and no other file. habits, in every
	// turn, are the owner habits for the source chat, from domain.PromptHabits.
	Analyze(ctx context.Context, snapshot string, open, skipped []domain.OpenSuggestion, photos []domain.PromptPhoto, habits ...string) (string, error)
	// Reevaluate judges the new messages of a topic against one delivered advice.
	Reevaluate(ctx context.Context, input string, level domain.ReevalLevel, today string, photos []domain.PromptPhoto, habits ...string) (string, error)
	// ReevaluateGroup judges the new messages of a topic against its group of delivered advice.
	ReevaluateGroup(ctx context.Context, input string, levels map[int64]domain.ReevalLevel, today string, photos []domain.PromptPhoto, habits ...string) (string, error)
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
	_ HabitAnalyzer  = (*AgentAdviceAnalyzer)(nil)
)

// Analyze implements AdviceAnalyzer.
func (analyzer *AgentAdviceAnalyzer) Analyze(ctx context.Context, snapshot string, open, skipped []domain.OpenSuggestion, photos []domain.PromptPhoto, habits ...string) (string, error) {
	return analyzer.run(ctx, domain.WithOwnerHabits(domain.BuildAdvicePrompt(snapshot, open, skipped), habits), photos)
}

// Reevaluate implements AdviceAnalyzer.
func (analyzer *AgentAdviceAnalyzer) Reevaluate(ctx context.Context, input string, level domain.ReevalLevel, today string, photos []domain.PromptPhoto, habits ...string) (string, error) {
	return analyzer.run(ctx, domain.WithOwnerHabits(domain.BuildReevalPrompt(input, level, today), habits), photos)
}

// ReevaluateGroup implements AdviceAnalyzer.
func (analyzer *AgentAdviceAnalyzer) ReevaluateGroup(ctx context.Context, input string, levels map[int64]domain.ReevalLevel, today string, photos []domain.PromptPhoto, habits ...string) (string, error) {
	return analyzer.run(ctx, domain.WithOwnerHabits(domain.BuildGroupReevalPrompt(input, levels, today), habits), photos)
}

// Write implements QuestionWriter: one isolated turn that holds the input snapshot of one advice and nothing else.
func (analyzer *AgentAdviceAnalyzer) Write(ctx context.Context, snapshot string, habits ...string) (string, error) {
	return analyzer.run(ctx, domain.WithOwnerHabits(domain.BuildAutoQuestionPrompt(snapshot), habits), nil)
}

// ProposeHabits implements HabitAnalyzer.
func (analyzer *AgentAdviceAnalyzer) ProposeHabits(ctx context.Context, input domain.HabitInput) (string, error) {
	return analyzer.run(ctx, domain.BuildHabitPrompt(input), nil)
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
