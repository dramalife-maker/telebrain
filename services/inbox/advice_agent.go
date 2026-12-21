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
	// DraftNudge drafts the nudge of a tracked advice from its re-evaluation input.
	DraftNudge(ctx context.Context, input string) (string, error)
}

// AgentAdviceAnalyzer runs every turn as an isolated session of the analysis agent of the inbox: a new session in a
// temporary directory, no MCP server and every permission refused except reading the photos of the turn. The turns
// carry untrusted chat text, so the agent must pass domain.RequireAnalysis.
type AgentAdviceAnalyzer struct {
	Resolver agent.Resolver
	// AgentName is the agent that answers; it is read for every turn.
	AgentName func(ctx context.Context) (string, error)
	// Timeout bounds one turn; zero is DefaultAdviceTimeout.
	Timeout time.Duration
	// Owner is who the advice is made for, read for every advice turn; nil names nobody.
	Owner func(ctx context.Context) domain.PromptOwner
	// Now is the clock of the date a prompt states; nil is time.Now.
	Now func() time.Time
}

// withOwner adds the owner block to an advice prompt; see domain.WithOwner.
func (analyzer *AgentAdviceAnalyzer) withOwner(ctx context.Context, prompt string, today string, directions bool) string {
	var owner domain.PromptOwner
	if analyzer.Owner != nil {
		owner = analyzer.Owner(ctx)
	}
	return domain.WithOwner(prompt, owner, today, directions)
}

func (analyzer *AgentAdviceAnalyzer) today() string {
	now := time.Now
	if analyzer.Now != nil {
		now = analyzer.Now
	}
	return taiwanDay(now())
}

var (
	_ AdviceAnalyzer = (*AgentAdviceAnalyzer)(nil)
	_ HabitAnalyzer  = (*AgentAdviceAnalyzer)(nil)
	_ Screener       = (*AgentAdviceAnalyzer)(nil)
)

// Analyze implements AdviceAnalyzer.
func (analyzer *AgentAdviceAnalyzer) Analyze(ctx context.Context, snapshot string, open, skipped []domain.OpenSuggestion, photos []domain.PromptPhoto, habits ...string) (string, error) {
	return analyzer.run(ctx, agent.RunAdviceAnalysis, domain.WithOwnerHabits(analyzer.withOwner(ctx, domain.BuildAdvicePrompt(snapshot, open, skipped), analyzer.today(), true), habits), photos)
}

// Reevaluate implements AdviceAnalyzer.
func (analyzer *AgentAdviceAnalyzer) Reevaluate(ctx context.Context, input string, level domain.ReevalLevel, today string, photos []domain.PromptPhoto, habits ...string) (string, error) {
	return analyzer.run(ctx, agent.RunAdviceReeval, domain.WithOwnerHabits(analyzer.withOwner(ctx, domain.BuildReevalPrompt(input, level, today), "", false), habits), photos)
}

// ReevaluateGroup implements AdviceAnalyzer.
func (analyzer *AgentAdviceAnalyzer) ReevaluateGroup(ctx context.Context, input string, levels map[int64]domain.ReevalLevel, today string, photos []domain.PromptPhoto, habits ...string) (string, error) {
	return analyzer.run(ctx, agent.RunAdviceReeval, domain.WithOwnerHabits(analyzer.withOwner(ctx, domain.BuildGroupReevalPrompt(input, levels, today), "", false), habits), photos)
}

// DraftNudge implements AdviceAnalyzer.
func (analyzer *AgentAdviceAnalyzer) DraftNudge(ctx context.Context, input string) (string, error) {
	return analyzer.run(ctx, agent.RunAdviceReeval, analyzer.withOwner(ctx, domain.BuildNudgePrompt(input), "", false), nil)
}

// Screen implements Screener: the prompt gets the owner block, with the date and who outbound and inbound are.
func (analyzer *AgentAdviceAnalyzer) Screen(ctx context.Context, prompt string) (string, error) {
	return analyzer.run(ctx, agent.RunAdviceScreen, analyzer.withOwner(ctx, prompt, analyzer.today(), true), nil)
}

// ProposeHabits implements HabitAnalyzer.
func (analyzer *AgentAdviceAnalyzer) ProposeHabits(ctx context.Context, input domain.HabitInput) (string, error) {
	return analyzer.run(ctx, agent.RunHabitLearning, domain.BuildHabitPrompt(input), nil)
}

func (analyzer *AgentAdviceAnalyzer) run(ctx context.Context, kind agent.RunKind, prompt string, photos []domain.PromptPhoto) (string, error) {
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
		Kind:            kind,
		Images:          domain.PhotoPaths(photos),
		DirectoryPrefix: "telebrain-advice-", Timeout: timeout,
		OpenFailed: "開啟 ACP 分析 session 失敗：", PromptFailed: "ACP 分析推論失敗：",
	}.Run(ctx, resolved, prompt+domain.PhotoSection(photos))
}
