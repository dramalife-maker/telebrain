// Package command writes into the homes of the agents.
package command

import (
	"context"

	"telebrain/application/agenthome/query"
	"telebrain/domain/agenthome"
)

// SaveMemory writes the memory file of an agent.
type SaveMemory struct {
	agents *query.Agents
	files  agenthome.Files
}

// NewSaveMemory creates the command.
func NewSaveMemory(agents *query.Agents, files agenthome.Files) *SaveMemory {
	return &SaveMemory{agents: agents, files: files}
}

// Handle replaces the memory file of the agent. Text over the limit is agenthome.ErrMemoryTooLarge and a configured
// home that is gone is agenthome.ErrHomeMissing; neither writes anything. The default home is created.
func (command *SaveMemory) Handle(ctx context.Context, id int64, content string) error {
	agent, err := command.agents.Find(ctx, id)
	if err != nil {
		return err
	}
	if len(content) > agenthome.MaxMemoryBytes {
		return agenthome.ErrMemoryTooLarge
	}
	if agent.HomeDir != "" && !agenthome.IsFolder(agent.Home) {
		return agenthome.ErrHomeMissing
	}
	return command.files.WriteMemory(agent.Home, content)
}
