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

func (gatedBackend) AsksBeforeEveryTool() bool { return true }

// onlyGatedBackend enforces the gate and says nothing about asking before every tool.
type onlyGatedBackend struct{ plainBackend }

func (onlyGatedBackend) EnforcesPermissionGate() bool { return true }

// unaskingBackend enforces the gate but cannot be told to ask before every tool.
type unaskingBackend struct{ onlyGatedBackend }

func (unaskingBackend) AsksBeforeEveryTool() bool { return false }

// onlyAskingBackend can ask before every tool and does not declare that it enforces the gate.
type onlyAskingBackend struct{ plainBackend }

func (onlyAskingBackend) AsksBeforeEveryTool() bool { return true }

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

// Feature: 不可信回合的後端條件
//
//	Scenario: 尊重權限閘門與每個工具都徵詢缺一不可（go-inbox-advice: Untrusted turns need a backend that asks before every tool）
//	  Given 只宣告尊重閘門、宣告無法每個工具都徵詢、只宣告可以每個工具都徵詢的後端
//	  When 檢查是否可處理不可信內容
//	  Then 三者都回 ErrUngatedAgent 且點名 agent
func Test_RequireGated_NeedsBothDeclarations(t *testing.T) {
	for name, backend := range map[string]agent.Backend{"only gated": onlyGatedBackend{}, "cannot ask": unaskingBackend{}, "only asking": onlyAskingBackend{}} {
		t.Run(name, func(t *testing.T) {
			err := agent.RequireGated("cursor-main", agent.Resolved{Backend: backend})

			if !errorsIs(err, agent.ErrUngatedAgent) || !strings.Contains(err.Error(), `"cursor-main"`) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// isolatedBackend does not enforce the gate and says it can run an isolated analysis turn.
type isolatedBackend struct{ plainBackend }

func (isolatedBackend) EnforcesPermissionGate() bool { return false }

func (isolatedBackend) RunsIsolatedAnalysis() bool { return true }

// deniedIsolationBackend says it cannot run an isolated analysis turn.
type deniedIsolationBackend struct{ plainBackend }

func (deniedIsolationBackend) RunsIsolatedAnalysis() bool { return false }

// Feature: 隔離分析回合的後端條件
//
//	Scenario: 分析回合接受過得了閘門的後端，或能跑隔離分析回合的後端；其他不可信回合仍要兩個閘門宣告（go-inbox-advice: Codex runs isolated inbox analysis turns without shell or write access）
//	  Given 過得了閘門的、只能跑隔離分析的、兩者都不行的後端
//	  When 分別檢查分析回合與其他不可信回合
//	  Then 分析回合接受前兩種；其他不可信回合只接受第一種
//
// spectra-scenario: go-inbox-advice / Discussion still refused
func Test_RequireAnalysis(t *testing.T) {
	tests := []struct {
		name                string
		backend             agent.Backend
		analysisOK, gatedOK bool
	}{
		{name: "gated", backend: gatedBackend{}, analysisOK: true, gatedOK: true},
		{name: "isolated analysis only", backend: isolatedBackend{}, analysisOK: true},
		{name: "isolation denied", backend: deniedIsolationBackend{}},
		{name: "declares nothing", backend: plainBackend{}},
		{name: "gate bypassed", backend: bypassBackend{}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			resolved := agent.Resolved{Backend: testCase.backend}

			analysis, gated := agent.RequireAnalysis("codex-main", resolved), agent.RequireGated("codex-main", resolved)

			if (analysis == nil) != testCase.analysisOK || (gated == nil) != testCase.gatedOK {
				t.Fatalf("analysis %v, gated %v", analysis, gated)
			}
			for _, err := range []error{analysis, gated} {
				if err != nil && (!errorsIs(err, agent.ErrUngatedAgent) || !strings.Contains(err.Error(), `"codex-main"`) || !strings.Contains(err.Error(), "不可信")) {
					t.Fatalf("err = %v", err)
				}
			}
		})
	}
}
