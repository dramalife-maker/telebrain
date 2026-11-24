package command

import (
	"context"
	"fmt"
	"strings"
	"time"

	"telebrain/domain/project"
)

// Texts of the refusals of ProposeProject.
const (
	textReasonRequired = "要說明為什麼要加這個專案，使用者才知道自己在同意什麼。"
)

// ErrProposalPending is a proposal of a name that already waits for the user.
var ErrProposalPending = project.NewError("已經有一則待確認的提議了，等使用者回覆。")

// ProposeProject records the brain's proposal to register a project; nothing is registered until the user confirms.
type ProposeProject struct {
	projects  project.Repository
	proposals project.ProposalRepository
	now       func() time.Time
}

// NewProposeProject creates the command; now is time.Now in production.
func NewProposeProject(projects project.Repository, proposals project.ProposalRepository, now func() time.Time) *ProposeProject {
	return &ProposeProject{projects: projects, proposals: proposals, now: now}
}

// Proposed is a recorded proposal: its id and the resolved folder.
type Proposed struct {
	ID   int64
	Name string
	Path string
}

// Handle records the proposal. The refusals are project errors whose text the brain reads: a blank name or reason, a
// name a registered project has, ErrProposalPending, and a path that is not an existing directory.
func (command *ProposeProject) Handle(ctx context.Context, name, path, description, reason string) (Proposed, error) {
	name, reason = strings.TrimSpace(name), strings.TrimSpace(reason)
	if name == "" {
		return Proposed{}, project.ErrEmptyName
	}
	if reason == "" {
		return Proposed{}, project.NewError(textReasonRequired)
	}
	found, err := command.projects.Find(ctx, name)
	if err != nil {
		return Proposed{}, fmt.Errorf("find project: %w", err)
	}
	if found != nil && found.Enabled {
		return Proposed{}, project.NewError(fmt.Sprintf("已經有一個註冊過的專案叫 %q 了。", name))
	}
	pending, err := command.proposals.HasPending(ctx, name)
	if err != nil {
		return Proposed{}, err
	}
	if pending {
		return Proposed{Name: name}, ErrProposalPending
	}
	resolved, err := project.ResolvePath(path)
	if err != nil {
		return Proposed{}, err
	}
	id, err := command.proposals.Add(ctx, project.Proposal{Name: name, Path: resolved, Description: description, Reason: reason}, command.now())
	if err != nil {
		return Proposed{}, err
	}
	return Proposed{ID: id, Name: name, Path: resolved}, nil
}
