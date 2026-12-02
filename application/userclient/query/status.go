// Package query holds the read use cases of the user account: the connection status and the recent dialogs.
package query

import (
	"context"
	"time"

	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
)

// SessionChecker tells whether a file holds a session that can be reopened.
type SessionChecker interface {
	Valid(path string) bool
}

// Source is what the status and the dialogs are read from.
type Source struct {
	SessionPath string
	Settings    settingsdomain.Repository
	Sessions    SessionChecker
	Pending     *userclient.Pending
	Hub         *userclient.Hub
}

// connection reports whether the user client is configured and has a session; settings that are missing, invalid or
// unreadable count as not configured.
func (source Source) connection(ctx context.Context) (configured, connected bool) {
	configured, _ = source.account(ctx)
	return configured, configured && source.Sessions.Valid(source.SessionPath)
}

// account reads the user account flags of the stored settings: configured is the login flag, credentialsStored tells
// whether an api_id and api_hash are kept (they stay when the flag is cleared after the session was lost).
func (source Source) account(ctx context.Context) (configured, credentialsStored bool) {
	result, err := source.Settings.Load(ctx)
	if err != nil || result.State != settingsdomain.LoadStateLoaded {
		return false, false
	}
	inbox := result.Config.Inbox
	return inbox.UserClientConfigured, inbox.UserClientAPIID != nil && inbox.UserClientAPIHash != ""
}

// Status is the state of the user client as the settings page shows it. It carries neither the session nor the
// api_hash.
type Status struct {
	Connected  bool
	Configured bool
	// CredentialsStored is true when an api_id and api_hash are saved, whether or not the account is configured.
	CredentialsStored bool
	// InProgress is true while a login is waiting for the next step.
	InProgress          bool
	ReceiveActive       bool
	LastUpdateAt        *time.Time
	StallReconnectCount int64
}

// GetStatus reads the status.
type GetStatus struct{ source Source }

// NewGetStatus creates the query.
func NewGetStatus(source Source) *GetStatus { return &GetStatus{source: source} }

// Handle returns the status.
func (query *GetStatus) Handle(ctx context.Context) Status {
	configured, credentialsStored := query.source.account(ctx)
	connected := configured && query.source.Sessions.Valid(query.source.SessionPath)
	health := query.source.Hub.Health()
	return Status{
		Connected: connected, Configured: configured, CredentialsStored: credentialsStored, InProgress: query.source.Pending.Active(), ReceiveActive: health.ReceiveActive,
		LastUpdateAt: health.LastUpdateAt, StallReconnectCount: health.StallReconnectCount,
	}
}

// Dialogs is the recent conversations of the user account.
type Dialogs struct {
	Connected bool
	Dialogs   []userclient.Dialog
}

// ListDialogs reads the recent dialogs.
type ListDialogs struct{ source Source }

// NewListDialogs creates the query.
func NewListDialogs(source Source) *ListDialogs { return &ListDialogs{source: source} }

// Handle returns the dialogs the receive task listed, or none when the user client is not connected.
func (query *ListDialogs) Handle(ctx context.Context) Dialogs {
	_, connected := query.source.connection(ctx)
	if !connected {
		return Dialogs{}
	}
	return Dialogs{Connected: true, Dialogs: query.source.Hub.Dialogs()}
}
