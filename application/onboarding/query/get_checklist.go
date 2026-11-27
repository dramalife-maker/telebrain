// Package query reads the state of the next-steps checklist.
package query

import (
	"context"
	"fmt"
	"log/slog"

	userclientquery "telebrain/application/userclient/query"
	onboardingdomain "telebrain/domain/onboarding"
	"telebrain/domain/project"
	settingsdomain "telebrain/domain/settings"
)

// TurnSource gives the outcome of the brain turns.
type TurnSource interface {
	Turns() onboardingdomain.BrainTurns
}

// UserClientStatus gives the state of the Telegram user account.
type UserClientStatus interface {
	Handle(ctx context.Context) userclientquery.Status
}

// ProjectLister lists every registered project.
type ProjectLister interface {
	Handle(ctx context.Context) ([]project.Project, error)
}

// Checklist is what each item of the next-steps checklist is checked against.
type Checklist struct {
	BrainReplied bool
	// BrainFailure is why the latest brain turn failed, empty when it did not.
	BrainFailure string
	// BrainProfile is the profile of the agent of the failed turn, else of the brain agent; empty when that agent is
	// not configured.
	BrainProfile settingsdomain.ProfileName
	// InboxConnected is a connected user account that watches at least one chat.
	InboxConnected bool
	ProjectCount   int
	AutoStart      bool
}

// GetChecklist reads the Checklist.
type GetChecklist struct {
	settings   settingsdomain.Repository
	turns      TurnSource
	userClient UserClientStatus
	projects   ProjectLister
	autoStart  onboardingdomain.AutoStartReader
}

// NewGetChecklist creates the query.
func NewGetChecklist(settings settingsdomain.Repository, turns TurnSource, userClient UserClientStatus, projects ProjectLister, autoStart onboardingdomain.AutoStartReader) *GetChecklist {
	return &GetChecklist{settings: settings, turns: turns, userClient: userClient, projects: projects, autoStart: autoStart}
}

// Handle reads the current state; an auto-start value that cannot be read counts as not set.
func (query *GetChecklist) Handle(ctx context.Context) (Checklist, error) {
	stored, err := query.settings.Load(ctx)
	if err != nil {
		return Checklist{}, fmt.Errorf("load settings: %w", err)
	}
	projects, err := query.projects.Handle(ctx)
	if err != nil {
		return Checklist{}, fmt.Errorf("list projects: %w", err)
	}
	turns := query.turns.Turns()
	config := stored.Config
	agent := config.Brain.Agent
	if turns.Failure != "" {
		agent = turns.FailedAgent
	}
	watched := len(config.Inbox.DMWhitelist) + len(config.Inbox.GroupWhitelist)
	autoStart, err := query.autoStart.Enabled()
	if err != nil {
		slog.DebugContext(ctx, "could not read the auto-start value", "error", err)
		autoStart = false
	}
	return Checklist{
		BrainReplied: turns.HasReplied, BrainFailure: turns.Failure, BrainProfile: config.Agents[agent].Profile,
		InboxConnected: watched > 0 && query.userClient.Handle(ctx).Connected,
		ProjectCount:   len(projects), AutoStart: autoStart,
	}, nil
}
