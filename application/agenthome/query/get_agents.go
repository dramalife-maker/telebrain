// Package query reads the agents and what their homes hold.
package query

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"telebrain/application/agenthome/dto"
	"telebrain/domain/agenthome"
	settingsdomain "telebrain/domain/settings"
)

// Agents answers about the stored agents, whether or not their settings are applied.
type Agents struct {
	repository settingsdomain.Repository
	homes      agenthome.Homes
	files      agenthome.Files
}

// NewAgents creates the queries.
func NewAgents(repository settingsdomain.Repository, homes agenthome.Homes, files agenthome.Files) *Agents {
	return &Agents{repository: repository, homes: homes, files: files}
}

// List is every stored agent in id order.
func (agents *Agents) List(ctx context.Context) ([]dto.Agent, error) {
	listed, err := agents.stored(ctx)
	if err != nil {
		return nil, err
	}
	for index := range listed {
		listed[index].GitignoreWarning = agents.files.IsMemoryUnignored(ctx, listed[index].Home)
	}
	return listed, nil
}

// Find is the stored agent with the id; no such agent is agenthome.ErrUnknownAgent.
func (agents *Agents) Find(ctx context.Context, id int64) (dto.Agent, error) {
	listed, err := agents.stored(ctx)
	if err != nil {
		return dto.Agent{}, err
	}
	for _, agent := range listed {
		if agent.ID == id {
			return agent, nil
		}
	}
	return dto.Agent{}, agenthome.ErrUnknownAgent
}

// Memory is the content of the memory file of the agent.
func (agents *Agents) Memory(ctx context.Context, id int64) (string, error) {
	agent, err := agents.Find(ctx, id)
	if err != nil {
		return "", err
	}
	return agents.files.ReadMemory(agent.Home)
}

// Skills are the skills in the home of the agent.
func (agents *Agents) Skills(ctx context.Context, id int64) ([]agenthome.Skill, error) {
	agent, err := agents.Find(ctx, id)
	if err != nil {
		return nil, err
	}
	return agents.files.Skills(agent.Home)
}

// Skill is one skill in the home of the agent.
func (agents *Agents) Skill(ctx context.Context, id int64, ref agenthome.SkillRef) (agenthome.SkillFile, error) {
	agent, err := agents.Find(ctx, id)
	if err != nil {
		return agenthome.SkillFile{}, err
	}
	return agents.files.ReadSkill(agent.Home, ref)
}

// stored is every stored agent without the gitignore warning.
func (agents *Agents) stored(ctx context.Context) ([]dto.Agent, error) {
	loaded, err := agents.repository.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("load stored settings: %w", err)
	}
	listed := []dto.Agent{}
	for name, config := range loaded.Config.Agents {
		if config.ID == nil {
			continue
		}
		agent := dto.Agent{ID: *config.ID, Name: name, Projects: []int64{}, ProviderKind: loaded.Config.AgentKind(name)}
		if config.HomeDir != nil {
			agent.HomeDir = *config.HomeDir
		}
		if config.Projects != nil {
			agent.Projects = append(agent.Projects, *config.Projects...)
		}
		agent.Home, agent.DefaultHome = agents.homes.Of(agent.ID, agent.HomeDir), agents.homes.Of(agent.ID, "")
		listed = append(listed, agent)
	}
	slices.SortFunc(listed, func(first, second dto.Agent) int { return cmp.Compare(first.ID, second.ID) })
	return listed, nil
}
