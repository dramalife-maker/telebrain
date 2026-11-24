package agent_test

import (
	"context"
	"strings"
	"testing"

	"telebrain/domain/agent"
)

type plainBackend struct{}

func (plainBackend) Open(context.Context, agent.OpenOptions) (agent.Session, error) { return nil, nil }

func (plainBackend) Resume(context.Context, string, agent.OpenOptions) (agent.Session, error) {
	return nil, nil
}

type bypassBackend struct{ plainBackend }

func (bypassBackend) EnforcesPermissionGate() bool { return false }

type gatedBackend struct{ plainBackend }

func (gatedBackend) EnforcesPermissionGate() bool { return true }

// Feature: 不可信內容只交給尊重權限閘門的後端
//
//	Scenario: 後端沒有明確宣告尊重權限閘門就被拒絕，錯誤點名 agent 並說明原因；只有明確宣告的後端放行（go-inbox-advice-thread: Backends are untrusted unless they declare gate enforcement）
//	  Given 宣告不尊重閘門的後端、宣告尊重的後端、沒有宣告的後端
//	  When 檢查是否可處理不可信內容
//	  Then 宣告不尊重與沒有宣告的都回 ErrUngatedAgent 且訊息含 agent 名稱；宣告尊重的沒有錯誤
func Test_RequireGated(t *testing.T) {
	bypassed := agent.RequireGated("codex-main", agent.Resolved{Backend: bypassBackend{}})
	enforced := agent.RequireGated("claude", agent.Resolved{Backend: gatedBackend{}})
	undeclared := agent.RequireGated("claude", agent.Resolved{Backend: plainBackend{}})

	if bypassed == nil || !strings.Contains(bypassed.Error(), `"codex-main"`) || !strings.Contains(bypassed.Error(), "不可信") || !errorsIs(bypassed, agent.ErrUngatedAgent) {
		t.Fatalf("bypass error = %v", bypassed)
	}
	if enforced != nil {
		t.Fatalf("a backend that declares the gate is refused: %v", enforced)
	}
	if undeclared == nil || !errorsIs(undeclared, agent.ErrUngatedAgent) || !strings.Contains(undeclared.Error(), `"claude"`) {
		t.Fatalf("a backend that declares nothing is trusted: %v", undeclared)
	}
}

func errorsIs(err, target error) bool {
	for err != nil {
		if err == target {
			return true
		}
		unwrapped, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = unwrapped.Unwrap()
	}
	return false
}
