// Package command changes the clients of the external MCP gateway.
package command

import (
	"context"
	"time"

	"telebrain/domain/mcpclient"
)

// ManageClients creates, changes and deletes clients. A token is returned only by the call that made it: what is stored
// is its hash and hint.
type ManageClients struct {
	clients mcpclient.Repository
	// tools are the tools a client may be given.
	tools []string
	now   func() time.Time
}

// NewManageClients creates the command.
func NewManageClients(clients mcpclient.Repository, tools []string, now func() time.Time) *ManageClients {
	return &ManageClients{clients: clients, tools: tools, now: now}
}

// AvailableTools are the tools a client may be given.
func (command *ManageClients) AvailableTools() []string { return command.tools }

// Create stores an enabled client and returns its id and token. A rule broken is *mcpclient.InvalidError, a name in use
// mcpclient.ErrNameTaken; nothing is written then.
func (command *ManageClients) Create(ctx context.Context, name string, tools, tags []string) (int64, string, error) {
	name, err := mcpclient.CleanName(name)
	if err != nil {
		return 0, "", err
	}
	if tools, err = mcpclient.CleanTools(tools, command.tools); err != nil {
		return 0, "", err
	}
	if tags, err = mcpclient.CleanTags(tags); err != nil {
		return 0, "", err
	}
	token, err := mcpclient.NewToken()
	if err != nil {
		return 0, "", err
	}
	id, err := command.clients.Add(ctx, mcpclient.NewClient{
		Name: name, TokenSHA256: mcpclient.HashOf(token), TokenHint: mcpclient.HintOf(token), Tools: tools, Tags: tags, CreatedAt: command.now(),
	})
	if err != nil {
		return 0, "", err
	}
	return id, token, nil
}

// Update replaces what change gives of the client, under the rules of Create.
func (command *ManageClients) Update(ctx context.Context, id int64, change mcpclient.Change) error {
	if change.Tools != nil {
		tools, err := mcpclient.CleanTools(*change.Tools, command.tools)
		if err != nil {
			return err
		}
		change.Tools = &tools
	}
	if change.Tags != nil {
		tags, err := mcpclient.CleanTags(*change.Tags)
		if err != nil {
			return err
		}
		change.Tags = &tags
	}
	return command.clients.Update(ctx, id, change)
}

// Rotate gives the client a new token; the previous one stops working.
func (command *ManageClients) Rotate(ctx context.Context, id int64) (string, error) {
	token, err := mcpclient.NewToken()
	if err != nil {
		return "", err
	}
	if err := command.clients.Rotate(ctx, id, mcpclient.HashOf(token), mcpclient.HintOf(token)); err != nil {
		return "", err
	}
	return token, nil
}

// Lockdown pauses every enabled client and returns how many it paused.
func (command *ManageClients) Lockdown(ctx context.Context) (int64, error) {
	return command.clients.Lockdown(ctx, command.now())
}

// RestoreLockdown enables the clients a lockdown paused and returns how many there were.
func (command *ManageClients) RestoreLockdown(ctx context.Context) (int64, error) {
	return command.clients.RestoreLockdown(ctx)
}

// DismissLockdown clears the lockdown marks and enables nobody.
func (command *ManageClients) DismissLockdown(ctx context.Context) error {
	return command.clients.DismissLockdown(ctx)
}

// Delete removes the client and its records.
func (command *ManageClients) Delete(ctx context.Context, id int64) error {
	return command.clients.Remove(ctx, id)
}
