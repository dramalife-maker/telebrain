package query

import (
	"context"

	settingsdomain "telebrain/domain/settings"
)

// ListClaudeAccounts reads the account of every claude-code provider: its state, email and plan, never a token.
type ListClaudeAccounts struct {
	reader settingsdomain.ClaudeAccountReader
}

// NewListClaudeAccounts creates the query.
func NewListClaudeAccounts(reader settingsdomain.ClaudeAccountReader) *ListClaudeAccounts {
	return &ListClaudeAccounts{reader: reader}
}

// Handle lists the accounts by provider id.
func (query *ListClaudeAccounts) Handle(ctx context.Context) ([]settingsdomain.ClaudeAccount, error) {
	return query.reader.ClaudeAccounts(ctx)
}
