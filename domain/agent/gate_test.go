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
//	Scenario: 後端不尊重權限閘門時被拒絕，錯誤點名 agent 並說明原因；沒有宣告的後端與明確尊重的後端放行（go-inbox-advice: Untrusted inbox content never reaches an ungated agent）
//	  Given 宣告不尊重閘門的後端、宣告尊重的後端、沒有宣告的後端
//	  When 檢查是否可處理不可信內容
//	  Then 第一個回 ErrUngatedAgent 且訊息含 agent 名稱與「不可信」；其餘沒有錯誤
func Test_RequireGated(t *testing.T) {
	bypassed := agent.RequireGated("codex-main", agent.Resolved{Backend: bypassBackend{}})
	enforced := agent.RequireGated("claude", agent.Resolved{Backend: gatedBackend{}})
	undeclared := agent.RequireGated("claude", agent.Resolved{Backend: plainBackend{}})

	if bypassed == nil || !strings.Contains(bypassed.Error(), `"codex-main"`) || !strings.Contains(bypassed.Error(), "不可信") || !errorsIs(bypassed, agent.ErrUngatedAgent) {
		t.Fatalf("bypass error = %v", bypassed)
	}
	if enforced != nil || undeclared != nil {
		t.Fatalf("gated errors: %v / %v", enforced, undeclared)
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
