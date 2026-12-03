package command

import (
	"context"

	"telebrain/application/agenthome/dto"
	"telebrain/application/agenthome/query"
	"telebrain/domain/agenthome"
	settingsdomain "telebrain/domain/settings"
)

// ManageSkills adds, saves and deletes the skills in the home of an agent. A configured home that is gone is
// agenthome.ErrHomeMissing and nothing is written.
type ManageSkills struct {
	agents *query.Agents
	files  agenthome.Files
}

// NewManageSkills creates the command.
func NewManageSkills(agents *query.Agents, files agenthome.Files) *ManageSkills {
	return &ManageSkills{agents: agents, files: files}
}

// Create adds a skill: to .agents\skills for an agent of a codex provider, to .claude\skills otherwise.
func (command *ManageSkills) Create(ctx context.Context, id int64, draft agenthome.SkillDraft) (agenthome.Skill, error) {
	agent, err := command.find(ctx, id)
	if err != nil {
		return agenthome.Skill{}, err
	}
	root := agenthome.ClaudeSkills
	if agent.ProviderKind == settingsdomain.ProfileCodex {
		root = agenthome.AgentsSkills
	}
	return command.files.CreateSkill(agent.Home, root, draft)
}

// Save writes draft over the skill of ref.
func (command *ManageSkills) Save(ctx context.Context, id int64, ref agenthome.SkillRef, draft agenthome.SkillDraft) (agenthome.Skill, error) {
	agent, err := command.find(ctx, id)
	if err != nil {
		return agenthome.Skill{}, err
	}
	return command.files.SaveSkill(agent.Home, ref, draft)
}

// Delete removes the skill of ref.
func (command *ManageSkills) Delete(ctx context.Context, id int64, ref agenthome.SkillRef) error {
	agent, err := command.find(ctx, id)
	if err != nil {
		return err
	}
	return command.files.DeleteSkill(agent.Home, ref)
}

// find is the agent whose home can be written.
func (command *ManageSkills) find(ctx context.Context, id int64) (dto.Agent, error) {
	agent, err := command.agents.Find(ctx, id)
	if err != nil {
		return dto.Agent{}, err
	}
	if agent.HomeDir != "" && !agenthome.IsFolder(agent.Home) {
		return dto.Agent{}, agenthome.ErrHomeMissing
	}
	return agent, nil
}
