package settings

import "unicode/utf8"

// SecretMask is returned in place of a secret; receiving it on save means "keep the stored value".
const SecretMask = "__KEEP__"

const secretHintMinLength = 8
const secretHintLength = 4

// Masked returns a copy safe to send to clients: mcp.token is always masked,
// the other secrets only when set.
func (config Config) Masked() Config {
	masked := config
	if masked.Chat.Token != "" {
		masked.Chat.Token = SecretMask
	}
	masked.MCP.Token = SecretMask
	if masked.Inbox.UserClientAPIHash != "" {
		masked.Inbox.UserClientAPIHash = SecretMask
	}
	if masked.Inbox.TodoMCPToken != "" {
		masked.Inbox.TodoMCPToken = SecretMask
	}
	return masked
}

// KeepMaskedSecrets replaces every secret equal to SecretMask with the value in original.
func (config *Config) KeepMaskedSecrets(original Config) {
	if config.Chat.Token == SecretMask {
		config.Chat.Token = original.Chat.Token
	}
	if config.MCP.Token == SecretMask {
		config.MCP.Token = original.MCP.Token
	}
	if config.Inbox.UserClientAPIHash == SecretMask {
		config.Inbox.UserClientAPIHash = original.Inbox.UserClientAPIHash
	}
	if config.Inbox.TodoMCPToken == SecretMask {
		config.Inbox.TodoMCPToken = original.Inbox.TodoMCPToken
	}
}

// ClearUnusedDestination empties the MCP name, URL and token of the todo destination when the destination is not
// mcp_agent, so a token that is no longer used is not kept.
func (config *Config) ClearUnusedDestination() {
	if config.Inbox.TodoDestination == TodoDestinationMCPAgent {
		return
	}
	config.Inbox.TodoMCPName, config.Inbox.TodoMCPURL, config.Inbox.TodoMCPToken = "", "", ""
}

// SecretHints returns the last four characters of each client-visible secret
// that has at least eight characters; the others map to nil.
func (config Config) SecretHints() map[string]*string {
	return map[string]*string{
		"chat.token":                 suffixHint(config.Chat.Token),
		"inbox.user_client_api_hash": suffixHint(config.Inbox.UserClientAPIHash),
		"inbox.todo_mcp_token":       suffixHint(config.Inbox.TodoMCPToken),
	}
}

func suffixHint(secret string) *string {
	runes := []rune(secret)
	if utf8.RuneCountInString(secret) < secretHintMinLength {
		return nil
	}
	hint := string(runes[len(runes)-secretHintLength:])
	return &hint
}
