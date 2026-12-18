package agent

import (
	"errors"
	"fmt"
)

// ErrUngatedAgent is an agent whose backend cannot put every tool call through the permission gate, asked to handle
// untrusted content.
var ErrUngatedAgent = errors.New("agent does not enforce the permission gate")

// ErrProviderUnusable is an AI Provider that does not exist or is not of the kind a caller may use; the wrapping error
// names it.
var ErrProviderUnusable = errors.New("AI Provider 不能用")

// GateAware is implemented by a Backend that says whether it asks the permission gate before it runs a tool. A Backend
// that does not implement it is not trusted with untrusted content: a new Backend must declare it.
type GateAware interface {
	EnforcesPermissionGate() bool
}

// EveryToolAsker is implemented by a Backend that says whether OpenOptions.AskBeforeEveryTool makes its agent ask the
// permission gate before every tool call. A Backend that does not implement it cannot.
type EveryToolAsker interface {
	AsksBeforeEveryTool() bool
}

// AsksBeforeEveryTool reports whether the backend of the resolved agent declares that it can be told to ask before every
// tool call.
func AsksBeforeEveryTool(resolved Resolved) bool {
	asker, ok := resolved.Backend.(EveryToolAsker)
	return ok && asker.AsksBeforeEveryTool()
}

// isGated reports whether the backend declares both that it enforces the permission gate and that it can ask before
// every tool call.
func isGated(resolved Resolved) bool {
	aware, ok := resolved.Backend.(GateAware)
	return ok && aware.EnforcesPermissionGate() && AsksBeforeEveryTool(resolved)
}

// RequireGated fails with ErrUngatedAgent unless the backend of the resolved agent declares both that it enforces the
// permission gate and that it can ask before every tool call. A turn whose prompt carries untrusted content (messages
// written by other people) must not start on any other agent; only the turns of RequireAnalysis have another way in.
func RequireGated(name string, resolved Resolved) error {
	if isGated(resolved) {
		return nil
	}
	return fmt.Errorf("agent %q 不能保證每個工具都先經過權限閘門，不可信的收件匣內容在這個功能只能交給能保證的 agent（claude-code；codex 只能做收件匣分類與主動建議分析）：%w", name, ErrUngatedAgent)
}

// IsolatedAnalyzer is implemented by a Backend that says whether it runs a turn with OpenOptions.IsolatedAnalysis
// without shell or write access. It says nothing about any other turn.
type IsolatedAnalyzer interface {
	RunsIsolatedAnalysis() bool
}

// RequireAnalysis is the condition of a turn that only analyses untrusted content and is opened with
// OpenOptions.IsolatedAnalysis: the digest classifier, the advice analysis and the re-evaluations. It fails with
// ErrUngatedAgent unless RequireGated would pass or the backend is an IsolatedAnalyzer.
func RequireAnalysis(name string, resolved Resolved) error {
	if analyzer, ok := resolved.Backend.(IsolatedAnalyzer); isGated(resolved) || ok && analyzer.RunsIsolatedAnalysis() {
		return nil
	}
	return fmt.Errorf("agent %q 不能分析不可信的收件匣內容：agent 要能讓每個工具都先經過權限閘門（claude-code），或能在沒有 shell、不能改檔的隔離回合分析（codex）：%w", name, ErrUngatedAgent)
}
