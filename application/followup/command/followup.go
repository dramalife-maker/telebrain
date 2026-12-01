// Package command holds the followup write use cases.
package command

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	scheduling "telebrain/application/schedule"
	agentdomain "telebrain/domain/agent"
	"telebrain/domain/followup"
	"telebrain/domain/schedule"
)

func rejected(message string) error { return &followup.RuleError{Message: message} }

// NewInput is a followup as the brain typed it.
type NewInput struct {
	Title           string
	Prompt          string
	ChatID          string
	ThreadID        *string
	AgentType       string
	AgentModel      *string
	Project         *string
	IntervalSeconds *int64
}

// CreateFollowup stores a new followup, first due one interval from now.
type CreateFollowup struct {
	repository followup.Repository
	settings   scheduling.SettingsSource
	projects   schedule.ProjectLookup
	now        func() time.Time
}

// NewCreateFollowup creates the command; now is time.Now in production.
func NewCreateFollowup(repository followup.Repository, settings scheduling.SettingsSource, projects schedule.ProjectLookup, now func() time.Time) *CreateFollowup {
	return &CreateFollowup{repository: repository, settings: settings, projects: projects, now: now}
}

// Handle validates the input and returns the followup as stored; a rejected input is a *followup.RuleError.
func (command *CreateFollowup) Handle(ctx context.Context, input NewInput) (followup.Followup, error) {
	title, prompt, chat, agent := strings.TrimSpace(input.Title), strings.TrimSpace(input.Prompt), strings.TrimSpace(input.ChatID), strings.TrimSpace(input.AgentType)
	switch {
	case title == "":
		return followup.Followup{}, rejected("title 不能是空的。")
	case prompt == "":
		return followup.Followup{}, rejected("prompt 不能是空的。")
	case chat == "":
		return followup.Followup{}, rejected("chat_id 不能是空的。")
	case agent == "":
		return followup.Followup{}, rejected("agent_type 不能是空的。")
	}
	settings, err := command.settings.Handle(ctx)
	if err != nil {
		return followup.Followup{}, err
	}
	if !settings.AllowsChat(chat) {
		return followup.Followup{}, rejected(schedule.OutsideAllowlist)
	}
	if !contains(settings.Agents, agent) {
		return followup.Followup{}, rejected(fmt.Sprintf("沒有 %q 這個 agent。可用的是：%s", agent, followup.DebugList(settings.Agents)))
	}
	interval := followup.DefaultIntervalSeconds
	if input.IntervalSeconds != nil {
		interval = *input.IntervalSeconds
	}
	if interval < followup.MinIntervalSeconds {
		return followup.Followup{}, rejected(fmt.Sprintf("interval_seconds 下限為 %d。", followup.MinIntervalSeconds))
	}
	chatID, err := strconv.ParseInt(chat, 10, 64)
	if err != nil {
		return followup.Followup{}, rejected("chat_id 必須是整數。")
	}
	threadID, err := optionalIdentifier(input.ThreadID)
	if err != nil {
		return followup.Followup{}, rejected("message_thread_id 必須是整數。")
	}
	if input.AgentModel != nil && !agentdomain.ValidModelValue(*input.AgentModel) {
		return followup.Followup{}, rejected("agent_model " + agentdomain.ModelValueRule + "。")
	}
	var projectID *int64
	if input.Project != nil {
		resolved, err := schedule.ResolveProject(ctx, command.projects, *input.Project)
		if err != nil {
			var rule *schedule.RuleError
			if errors.As(err, &rule) {
				return followup.Followup{}, rejected(strings.TrimPrefix(rule.Message, "錯誤："))
			}
			return followup.Followup{}, err
		}
		projectID = &resolved
	}
	now := command.now()
	id, err := command.repository.Add(ctx, followup.Draft{
		Title: title, Prompt: prompt, ChatID: chatID, ThreadID: threadID, AgentType: agent, AgentModel: input.AgentModel,
		ProjectID: projectID, NextRun: now.Add(time.Duration(interval) * time.Second), IntervalSeconds: interval,
	}, now)
	if err != nil {
		return followup.Followup{}, fmt.Errorf("create followup: %w", err)
	}
	row, err := command.repository.Get(ctx, id)
	if err != nil || row == nil {
		return followup.Followup{}, fmt.Errorf("read the new followup %d: %v", id, err)
	}
	return *row, nil
}

func contains(names []string, name string) bool {
	for _, candidate := range names {
		if candidate == name {
			return true
		}
	}
	return false
}

// optionalIdentifier reads a thread identifier that may be absent or blank.
func optionalIdentifier(text *string) (*int64, error) {
	if text == nil || strings.TrimSpace(*text) == "" {
		return nil, nil
	}
	number, err := strconv.ParseInt(strings.TrimSpace(*text), 10, 64)
	if err != nil {
		return nil, err
	}
	return &number, nil
}

// CancelFollowup stops an active followup.
type CancelFollowup struct{ repository followup.Repository }

// NewCancelFollowup creates the command.
func NewCancelFollowup(repository followup.Repository) *CancelFollowup {
	return &CancelFollowup{repository: repository}
}

// Handle reports whether an active followup was cancelled.
func (command *CancelFollowup) Handle(ctx context.Context, id int64) (bool, error) {
	return command.repository.Cancel(ctx, id)
}

// ReplyQueue takes the reply a followup leaves for its conversation.
type ReplyQueue interface {
	PutIfAbsent(chatID string, threadID *string, text, format string) bool
}

// CompleteFollowup finishes an active followup with its final result.
type CompleteFollowup struct {
	repository followup.Repository
	replies    ReplyQueue
	notifier   followup.Notifier
}

// NewCompleteFollowup creates the command; notifier may be nil, then the result waits for the next turn of the brain.
func NewCompleteFollowup(repository followup.Repository, replies ReplyQueue, notifier followup.Notifier) *CompleteFollowup {
	return &CompleteFollowup{repository: repository, replies: replies, notifier: notifier}
}

// Handle stores the result, queues it as the reply of the conversation unless a reply is queued already, and gives it
// to the brain session; it returns nil when the followup is not active. A blank result is a *followup.RuleError.
func (command *CompleteFollowup) Handle(ctx context.Context, id int64, summary string) (*followup.Followup, error) {
	summary = strings.TrimSpace(summary)
	if summary == "" {
		return nil, rejected("result_summary 不能是空的。")
	}
	row, err := command.repository.Complete(ctx, id, summary)
	if err != nil || row == nil {
		return nil, err
	}
	chatID := strconv.FormatInt(row.ChatID, 10)
	var threadID *string
	if row.ThreadID != nil {
		thread := strconv.FormatInt(*row.ThreadID, 10)
		threadID = &thread
	}
	command.replies.PutIfAbsent(chatID, threadID, summary, "plain")
	if command.notifier != nil {
		command.notifier.Deliver(ctx, chatID, threadID)
	}
	return row, nil
}

// ClaimFollowup takes a due followup for one runner.
type ClaimFollowup struct{ repository followup.Repository }

// NewClaimFollowup creates the command.
func NewClaimFollowup(repository followup.Repository) *ClaimFollowup {
	return &ClaimFollowup{repository: repository}
}

// Handle counts an attempt and moves the next run on, only while the followup is active and due at expectedNext; it
// returns the claimed followup, or nil when another runner got it.
func (command *ClaimFollowup) Handle(ctx context.Context, id int64, expectedNext, next time.Time) (*followup.Followup, error) {
	return command.repository.Claim(ctx, id, expectedNext, next)
}

// AbandonFollowup gives up a followup that has used every attempt.
type AbandonFollowup struct{ repository followup.Repository }

// NewAbandonFollowup creates the command.
func NewAbandonFollowup(repository followup.Repository) *AbandonFollowup {
	return &AbandonFollowup{repository: repository}
}

// Handle reports whether an active followup with every attempt used was abandoned.
func (command *AbandonFollowup) Handle(ctx context.Context, id int64) (bool, error) {
	return command.repository.AbandonAtLimit(ctx, id)
}

// MarkFollowupNotified records that the brain was given the result of a followup.
type MarkFollowupNotified struct{ repository followup.Repository }

// NewMarkFollowupNotified creates the command.
func NewMarkFollowupNotified(repository followup.Repository) *MarkFollowupNotified {
	return &MarkFollowupNotified{repository: repository}
}

// Handle reports whether the followup changed.
func (command *MarkFollowupNotified) Handle(ctx context.Context, id int64) (bool, error) {
	return command.repository.MarkNotified(ctx, id)
}
