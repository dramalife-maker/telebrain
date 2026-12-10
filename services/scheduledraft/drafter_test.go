package scheduledraft_test

import (
	"context"
	"errors"
	"os"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/scheduledraft"
)

type session struct {
	options domain.OpenOptions
	prompts []string
	// kinds are the run kinds of the contexts of prompts, in the same order.
	kinds []domain.RunKind
}

func (active *session) ID() string                   { return "s1" }
func (active *session) Cancel(context.Context) error { return nil }
func (active *session) Close(context.Context) error  { return nil }
func (active *session) Prompt(ctx context.Context, text string) (domain.Finished, error) {
	active.prompts = append(active.prompts, text)
	active.kinds = append(active.kinds, domain.RunKindOf(ctx))
	active.options.OnEvent(domain.Event{Kind: domain.EventText, Text: `{"title":`})
	active.options.OnEvent(domain.Event{Kind: domain.EventText, Text: `"x"}`})
	return domain.Finished{StopReason: "end_turn"}, nil
}

type backend struct{ opened []*session }

func (fake *backend) Open(_ context.Context, options domain.OpenOptions) (domain.Session, error) {
	active := &session{options: options}
	fake.opened = append(fake.opened, active)
	return active, nil
}

func (fake *backend) Resume(context.Context, string, domain.OpenOptions) (domain.Session, error) {
	return nil, errors.New("never resumed")
}

type resolver struct {
	backend *backend
	err     error
}

func (fake resolver) Resolve(context.Context, string) (domain.Resolved, error) {
	if fake.err != nil {
		return domain.Resolved{}, fake.err
	}
	model := "agent-model"
	return domain.Resolved{Backend: fake.backend, Model: &model}, nil
}

// Feature: 排程草稿
//
//	Scenario: 草稿的 agent 回合在新的暫存目錄 session 裡跑：不掛 MCP、拒絕所有權限、model 用大腦的、結束後暫存目錄已刪、回傳串流的文字（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 一個會串流兩段文字的假 agent，大腦 model 為 brain-model
//	  When 草稿
//	  Then 只開一個 session，cwd 是存在過但現在已刪除的暫存目錄、沒有 MCP 伺服器、閘門拒絕任何請求、model 為 brain-model、提示原樣送出；回傳兩段文字接起來
func Test_AgentDrafter_RunsInAnIsolatedSession(t *testing.T) {
	fake := &backend{}
	brain := "brain-model"

	answer, err := scheduledraft.AgentDrafter{Resolver: resolver{backend: fake}}.Draft(t.Context(), "整理這句", "fake", &brain)

	if err != nil || answer != `{"title":"x"}` || len(fake.opened) != 1 {
		t.Fatalf("answer %q, err %v, sessions %d", answer, err, len(fake.opened))
	}
	options := fake.opened[0].options
	if _, statErr := os.Stat(options.Cwd); !os.IsNotExist(statErr) || len(options.MCPServers) != 0 || options.Gate.Allow(t.Context(), domain.PermissionAsk{Title: "mcp__telebrain__send_message", Kind: "other"}) ||
		options.Model == nil || *options.Model != brain || options.Mode != domain.ModeAuto || fake.opened[0].prompts[0] != "整理這句" || fake.opened[0].kinds[0] != domain.RunScheduleDraft {
		t.Fatalf("options = %+v, prompts %v", options, fake.opened[0].prompts)
	}
}

// Feature: 排程草稿
//
//	Scenario: 找不到或停用的 agent 直接回錯誤，不開 session；沒有指定 model 時用 agent 自己的（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 一個解析失敗的 resolver；一個解析成功的 resolver
//	  When 草稿（沒有 model 覆寫）
//	  Then 前者回解析的錯誤、沒有 session；後者使用 agent-model
func Test_AgentDrafter_ResolveFailureAndModelFallback(t *testing.T) {
	missing := &backend{}
	_, missingErr := scheduledraft.AgentDrafter{Resolver: resolver{backend: missing, err: errors.New("找不到 agent")}}.Draft(t.Context(), "x", "ghost", nil)
	fake := &backend{}
	_, _ = scheduledraft.AgentDrafter{Resolver: resolver{backend: fake}}.Draft(t.Context(), "x", "fake", nil)

	if missingErr == nil || missingErr.Error() != "找不到 agent" || len(missing.opened) != 0 || fake.opened[0].options.Model == nil || *fake.opened[0].options.Model != "agent-model" {
		t.Fatalf("missing %v (sessions %d), model %v", missingErr, len(missing.opened), fake.opened[0].options.Model)
	}
}

// askingBackend is the fake agent declaring that it can be told to ask before every tool.
type askingBackend struct{ *backend }

func (askingBackend) AsksBeforeEveryTool() bool { return true }

type resolveTo struct{ backend domain.Backend }

func (fake resolveTo) Resolve(context.Context, string) (domain.Resolved, error) {
	return domain.Resolved{Backend: fake.backend}, nil
}

// Feature: 排程草稿
//
//	Scenario: 草稿處理操作者自己的句子，只在後端做得到時要求每個工具都徵詢，做不到的 agent 照常能用（go-inbox-advice: Untrusted turns need a backend that asks before every tool）
//	  Given 能與不能每個工具都徵詢的假 agent
//	  When 各草稿一次
//	  Then 兩者都開出 session；只有前者的 session 要求每個工具都徵詢
func Test_AgentDrafter_AsksBeforeEveryToolOnlyWhereTheBackendCan(t *testing.T) {
	asking, plain := &backend{}, &backend{}

	_, askingErr := scheduledraft.AgentDrafter{Resolver: resolveTo{askingBackend{asking}}}.Draft(t.Context(), "x", "claude", nil)
	_, plainErr := scheduledraft.AgentDrafter{Resolver: resolveTo{plain}}.Draft(t.Context(), "x", "cursor", nil)

	if askingErr != nil || plainErr != nil || len(asking.opened) != 1 || len(plain.opened) != 1 ||
		!asking.opened[0].options.AskBeforeEveryTool || plain.opened[0].options.AskBeforeEveryTool {
		t.Fatalf("errors %v %v, opened %d %d", askingErr, plainErr, len(asking.opened), len(plain.opened))
	}
}
