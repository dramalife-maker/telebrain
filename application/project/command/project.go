// Package command holds the project write use cases; each publishes the projects topic after its write succeeds.
package command

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"telebrain/domain/event"
	"telebrain/domain/project"
)

// prepare validates a draft: the name is trimmed and not empty, the path is an existing directory made absolute,
// and a blank system prompt is none.
func prepare(draft project.Draft) (project.Draft, error) {
	draft.Name = strings.TrimSpace(draft.Name)
	if draft.Name == "" {
		return project.Draft{}, project.ErrEmptyName
	}
	resolved, err := project.ResolvePath(draft.Path)
	if err != nil {
		return project.Draft{}, err
	}
	draft.Path = resolved
	draft.SystemPrompt = cleanPrompt(draft.SystemPrompt)
	return draft, nil
}

func cleanPrompt(prompt *string) *string {
	if prompt == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*prompt)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// CreateProject registers a project.
type CreateProject struct {
	repository project.Repository
	publisher  event.Publisher
	now        func() time.Time
}

// NewCreateProject creates the command; now is time.Now in production.
func NewCreateProject(repository project.Repository, publisher event.Publisher, now func() time.Time) *CreateProject {
	return &CreateProject{repository: repository, publisher: publisher, now: now}
}

// Handle stores the project and returns its id; failures are project.ErrEmptyName, a path that is not a directory
// and project.DuplicateName.
func (command *CreateProject) Handle(ctx context.Context, draft project.Draft) (int64, error) {
	prepared, err := prepare(draft)
	if err != nil {
		return 0, err
	}
	id, err := command.repository.Create(ctx, prepared, command.now())
	if err != nil {
		return 0, wrap(err, "create project")
	}
	command.publisher.Publish(event.TopicProjects)
	return id, nil
}

// UpdateProject replaces the fields of a project.
type UpdateProject struct {
	repository project.Repository
	publisher  event.Publisher
}

// NewUpdateProject creates the command.
func NewUpdateProject(repository project.Repository, publisher event.Publisher) *UpdateProject {
	return &UpdateProject{repository: repository, publisher: publisher}
}

// Handle replaces every field of the project with the draft; a missing id is project.NotFoundID.
func (command *UpdateProject) Handle(ctx context.Context, id int64, draft project.Draft) error {
	prepared, err := prepare(draft)
	if err != nil {
		return err
	}
	if err := command.repository.Update(ctx, id, prepared); err != nil {
		return wrap(err, "update project")
	}
	command.publisher.Publish(event.TopicProjects)
	return nil
}

// DeleteProject removes a project.
type DeleteProject struct {
	repository project.Repository
	publisher  event.Publisher
}

// NewDeleteProject creates the command.
func NewDeleteProject(repository project.Repository, publisher event.Publisher) *DeleteProject {
	return &DeleteProject{repository: repository, publisher: publisher}
}

// Handle removes the project; a missing id is project.NotFoundID.
func (command *DeleteProject) Handle(ctx context.Context, id int64) error {
	if err := command.repository.Delete(ctx, id); err != nil {
		return wrap(err, "delete project")
	}
	command.publisher.Publish(event.TopicProjects)
	return nil
}

// SetProjectSystemPrompt sets or clears the default system prompt of a project.
type SetProjectSystemPrompt struct {
	repository project.Repository
	publisher  event.Publisher
}

// NewSetProjectSystemPrompt creates the command.
func NewSetProjectSystemPrompt(repository project.Repository, publisher event.Publisher) *SetProjectSystemPrompt {
	return &SetProjectSystemPrompt{repository: repository, publisher: publisher}
}

// Handle stores the prompt of the project called name as it is; an empty prompt clears it and an unknown name is
// project.NotFoundName.
func (command *SetProjectSystemPrompt) Handle(ctx context.Context, name string, prompt string) error {
	var value *string
	if prompt != "" {
		value = &prompt
	}
	if err := command.repository.SetSystemPrompt(ctx, name, value); err != nil {
		return wrap(err, "set project system prompt")
	}
	command.publisher.Publish(event.TopicProjects)
	return nil
}

// SetProjectWritable switches the writable flag of a project.
type SetProjectWritable struct {
	repository project.Repository
	publisher  event.Publisher
}

// NewSetProjectWritable creates the command.
func NewSetProjectWritable(repository project.Repository, publisher event.Publisher) *SetProjectWritable {
	return &SetProjectWritable{repository: repository, publisher: publisher}
}

// Handle sets the writable flag of the project called name; an unknown name is project.NotFoundName.
func (command *SetProjectWritable) Handle(ctx context.Context, name string, writable bool) error {
	if err := command.repository.SetWritable(ctx, name, writable); err != nil {
		return wrap(err, "set project writable")
	}
	command.publisher.Publish(event.TopicProjects)
	return nil
}

// RemoveProject removes a project by its name.
type RemoveProject struct {
	repository project.Repository
	publisher  event.Publisher
}

// NewRemoveProject creates the command.
func NewRemoveProject(repository project.Repository, publisher event.Publisher) *RemoveProject {
	return &RemoveProject{repository: repository, publisher: publisher}
}

// Handle removes the project called name, enabled or not, as DeleteProject removes it by id; an unknown name is
// project.NotFoundName.
func (command *RemoveProject) Handle(ctx context.Context, name string) error {
	found, err := command.repository.Find(ctx, name)
	if err != nil {
		return fmt.Errorf("find project: %w", err)
	}
	if found == nil {
		return project.NotFoundName(name)
	}
	if err := command.repository.Delete(ctx, found.ID); err != nil {
		return wrap(err, "remove project")
	}
	command.publisher.Publish(event.TopicProjects)
	return nil
}

// wrap adds context to an unexpected failure; a project.Error is kept as it is because its text is shown to the user.
func wrap(err error, action string) error {
	var projectErr *project.Error
	if errors.As(err, &projectErr) {
		return err
	}
	return fmt.Errorf("%s: %w", action, err)
}
