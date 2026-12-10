package todosync_test

import (
	"context"
	"errors"
	"testing"

	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/todosync"
)

type suggestSession struct {
	options domain.OpenOptions
	// kind is the run kind of the context of the prompt.
	kind domain.RunKind
}

func (active *suggestSession) ID() string                   { return "s1" }
func (active *suggestSession) Cancel(context.Context) error { return nil }
func (active *suggestSession) Close(context.Context) error  { return nil }
func (active *suggestSession) Prompt(ctx context.Context, _ string) (domain.Finished, error) {
	active.kind = domain.RunKindOf(ctx)
	active.options.OnEvent(domain.Event{Kind: domain.EventText, Text: "答案"})
	return domain.Finished{StopReason: "end_turn"}, nil
}

// backend opens suggestSessions; gated says whether it declares that it enforces the permission gate.
type backend struct {
	opened []*suggestSession
}

func (fake *backend) Open(_ context.Context, options domain.OpenOptions) (domain.Session, error) {
	active := &suggestSession{options: options}
	fake.opened = append(fake.opened, active)
	return active, nil
}

func (fake *backend) Resume(context.Context, string, domain.OpenOptions) (domain.Session, error) {
	return nil, errors.New("never resumed")
}

type gatedBackend struct{ backend }

func (*gatedBackend) EnforcesPermissionGate() bool { return true }

func (*gatedBackend) AsksBeforeEveryTool() bool { return true }

type suggestResolver struct{ backend domain.Backend }

func (fake suggestResolver) Resolve(context.Context, string) (domain.Resolved, error) {
	model := "agent-model"
	return domain.Resolved{Backend: fake.backend, Model: &model}, nil
}

type brainSettings struct{ model *string }

func (fake brainSettings) Load(context.Context) (settingsdomain.LoadResult, error) {
	config := settingsdomain.NewFirstRunConfig()
	config.Brain.Agent, config.Brain.Model = "fake", fake.model
	return settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}, nil
}

func (brainSettings) Save(context.Context, settingsdomain.Config) error { return nil }

// Feature: 連接器建議
//
//	Scenario: 建議回合只在宣告尊重權限閘門的 agent 上跑，且跑在沒有 MCP、拒絕所有權限的新 session；model 用大腦設定的（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 宣告尊重閘門的 agent、大腦 model 為 brain-model
//	  When 建議
//	  Then 只開一個 session，沒有 MCP 伺服器、閘門拒絕任何請求、model 為 brain-model；回傳 agent 的文字
func Test_AgentSuggester_RunsOnAGatedAgentWithoutTools(t *testing.T) {
	gated := &gatedBackend{}
	brain := "brain-model"

	answer, err := todosync.AgentSuggester{Resolver: suggestResolver{backend: gated}, Settings: brainSettings{model: &brain}}.Suggest(t.Context(), "分析")

	if err != nil || answer != "答案" || len(gated.opened) != 1 {
		t.Fatalf("answer %q, err %v, sessions %d", answer, err, len(gated.opened))
	}
	options := gated.opened[0].options
	if len(options.MCPServers) != 0 || options.Gate.Allow(t.Context(), domain.PermissionAsk{Title: "mcp__x__y", Kind: "other"}) || options.Model == nil || *options.Model != brain {
		t.Fatalf("options = %+v", options)
	}
	if gated.opened[0].kind != domain.RunTodosyncSuggest {
		t.Fatalf("run kind = %q, want todosync_suggest", gated.opened[0].kind)
	}
}

// Feature: 連接器建議
//
//	Scenario: 不尊重（或沒宣告）權限閘門的 agent 被拒，連 session 都不開（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 沒有宣告閘門行為的 agent
//	  When 建議
//	  Then 回 ErrUngatedAgent，沒有開任何 session
func Test_AgentSuggester_RefusesAnUngatedAgent(t *testing.T) {
	ungated := &backend{}

	_, err := todosync.AgentSuggester{Resolver: suggestResolver{backend: ungated}, Settings: brainSettings{}}.Suggest(t.Context(), "分析")

	if !errors.Is(err, domain.ErrUngatedAgent) || len(ungated.opened) != 0 {
		t.Fatalf("err %v, sessions %d", err, len(ungated.opened))
	}
}
