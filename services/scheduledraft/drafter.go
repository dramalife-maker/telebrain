// Package scheduledraft asks an agent to draft a schedule.
package scheduledraft

import (
	"context"
	"time"

	"telebrain/application/scheduledraft"
	domain "telebrain/domain/agent"
	agentservice "telebrain/services/agent"
)

// AgentDrafter asks the agent in an isolated session: new, in a temporary directory, no MCP server and every permission
// refused. The sentence is the operator's own, so the agent need not pass domain.RequireGated.
type AgentDrafter struct {
	Resolver domain.Resolver
	// Timeout bounds one draft; zero is scheduledraft.DefaultTimeout.
	Timeout time.Duration
}

var _ scheduledraft.Drafter = AgentDrafter{}

// Draft implements scheduledraft.Drafter.
func (drafter AgentDrafter) Draft(ctx context.Context, prompt, agent string, model *string) (string, error) {
	resolved, err := drafter.Resolver.Resolve(ctx, agent)
	if err != nil {
		return "", err
	}
	if model != nil {
		resolved.Model = model
	}
	timeout := drafter.Timeout
	if timeout <= 0 {
		timeout = scheduledraft.DefaultTimeout
	}
	return agentservice.IsolatedTurn{DirectoryPrefix: "telebrain-draft-", Timeout: timeout, OwnPrompt: true, Kind: domain.RunScheduleDraft}.Run(ctx, resolved, prompt)
}
