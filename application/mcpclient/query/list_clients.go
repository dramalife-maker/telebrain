// Package query reads the clients of the external MCP gateway.
package query

import (
	"context"

	"telebrain/domain/mcpclient"
)

// ListClients reads the clients by name.
type ListClients struct {
	clients mcpclient.Repository
}

// NewListClients creates the query.
func NewListClients(clients mcpclient.Repository) *ListClients {
	return &ListClients{clients: clients}
}

// Handle returns every client.
func (query *ListClients) Handle(ctx context.Context) ([]mcpclient.Client, error) {
	return query.clients.List(ctx)
}
