package acp

import (
	"context"
	"fmt"
)

// RPC is how a Profile talks to the agent: one request, one reply decoded into result when it is not nil.
type RPC interface {
	Call(ctx context.Context, method string, params, result any) error
}

// Call implements RPC.
func (conn *connection) Call(ctx context.Context, method string, params, result any) error {
	return conn.call(ctx, method, params, result)
}

var _ RPC = (*connection)(nil)

// SessionParams are the arguments of the requests that open or continue a session.
type SessionParams struct {
	SessionID  string           `json:"sessionId,omitempty"`
	Cwd        string           `json:"cwd"`
	MCPServers []mcpServerParam `json:"mcpServers"`
	// Meta carries what only one agent adapter reads.
	Meta map[string]any `json:"_meta,omitempty"`
}

// setSessionMode asks the agent to switch to the session mode with modeID.
func setSessionMode(ctx context.Context, rpc RPC, sessionID, modeID string) error {
	if err := rpc.Call(ctx, methodSetMode, setModeParams{SessionID: sessionID, ModeID: modeID}, nil); err != nil {
		return fmt.Errorf("set agent mode: %w", err)
	}
	return nil
}

// resumeWith asks the agent to continue the stored session with method.
func resumeWith(ctx context.Context, rpc RPC, method, sessionID string, params SessionParams) error {
	params.SessionID = sessionID
	if err := rpc.Call(ctx, method, params, nil); err != nil {
		return fmt.Errorf("resume agent session: %w", err)
	}
	return nil
}

// setModelAndEffort sets the model and then the effort as session config options; a nil value is skipped.
func setModelAndEffort(ctx context.Context, rpc RPC, sessionID string, model, effort *string) error {
	for _, option := range []struct {
		name  string
		value *string
	}{{"model", model}, {"effort", effort}} {
		if option.value == nil {
			continue
		}
		params := configOptionParams{SessionID: sessionID, ConfigID: option.name, Value: *option.value}
		if err := rpc.Call(ctx, methodSetConfigOption, params, nil); err != nil {
			return fmt.Errorf("set agent %s: %w", option.name, err)
		}
	}
	return nil
}
