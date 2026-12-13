// Package dto holds the bodies of the external AI connection APIs.
package dto

import "time"

// Client is a client as the console lists it; neither its token nor the hash is part of it.
type Client struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Enabled bool     `json:"enabled"`
	Tools   []string `json:"tools"`
	Tags    []string `json:"tags"`
	// TokenHint is the first characters of the token after its prefix.
	TokenHint  string     `json:"token_hint"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	// LockdownAt is when a lockdown paused the client, null unless it is paused by one.
	LockdownAt *time.Time `json:"lockdown_at"`
}

// ListResponse is the body of GET /settings/api/mcp-clients.
type ListResponse struct {
	OK             bool     `json:"ok"`
	Clients        []Client `json:"clients"`
	AvailableTools []string `json:"available_tools"`
	// AvailableTags are the memory tags a client can be given.
	AvailableTags []string `json:"available_tags"`
	// LockdownAt is the latest lockdown time among the clients, null when none carries one.
	LockdownAt *time.Time `json:"lockdown_at"`
}

// CreateRequest is the body of POST /settings/api/mcp-clients.
type CreateRequest struct {
	Name  string   `json:"name"`
	Tools []string `json:"tools"`
	Tags  []string `json:"tags"`
}

// UpdateRequest is the body of PATCH /settings/api/mcp-clients/:id; an absent field stays as it is.
type UpdateRequest struct {
	Enabled *bool     `json:"enabled"`
	Tools   *[]string `json:"tools"`
	Tags    *[]string `json:"tags"`
}

// TokenResponse carries a new token: the only time it can be read.
type TokenResponse struct {
	OK    bool   `json:"ok"`
	ID    int64  `json:"id"`
	Token string `json:"token"`
}

// RestoreResponse is the body of POST /settings/api/mcp-clients/lockdown/restore.
type RestoreResponse struct {
	OK       bool  `json:"ok"`
	Restored int64 `json:"restored"`
}

// OKResponse is the body of a change that returns nothing.
type OKResponse struct {
	OK bool `json:"ok"`
}
