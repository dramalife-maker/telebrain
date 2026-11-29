package settings

import (
	"slices"
	"unicode/utf8"
)

// SecretMask is returned in place of a secret; receiving it on save means "keep the stored value".
const SecretMask = "__KEEP__"

const secretHintMinLength = 8
const secretHintLength = 4

// Masked returns a copy safe to send to clients: mcp.token and every provider environment variable are always masked,
// the other secrets only when set. The copy shares no provider with config.
func (config Config) Masked() Config {
	masked := config
	if masked.Chat.Token != "" {
		masked.Chat.Token = SecretMask
	}
	masked.MCP.Token = SecretMask
	if masked.Inbox.UserClientAPIHash != "" {
		masked.Inbox.UserClientAPIHash = SecretMask
	}
	masked.Providers = slices.Clone(config.Providers)
	for index := range masked.Providers {
		masked.Providers[index].Env = masked.Providers[index].Env.masked()
	}
	return masked
}

// KeepMaskedSecrets replaces every secret equal to SecretMask with the value in original. A provider variable is the
// one with the same name of the provider with the same id; a mask with nothing to keep stays.
func (config *Config) KeepMaskedSecrets(original Config) {
	for _, provider := range config.Providers {
		stored, _ := original.Provider(provider.ID)
		for name, value := range provider.Env {
			if kept, isStored := stored.Env[name]; isStored && value == SecretMask {
				provider.Env[name] = kept
			}
		}
	}
	if config.Chat.Token == SecretMask {
		config.Chat.Token = original.Chat.Token
	}
	if config.MCP.Token == SecretMask {
		config.MCP.Token = original.MCP.Token
	}
	if config.Inbox.UserClientAPIHash == SecretMask {
		config.Inbox.UserClientAPIHash = original.Inbox.UserClientAPIHash
	}
}

// SecretHints returns the last four characters of each client-visible secret
// that has at least eight characters; the others map to nil.
func (config Config) SecretHints() map[string]*string {
	return map[string]*string{
		"chat.token":                 suffixHint(config.Chat.Token),
		"inbox.user_client_api_hash": suffixHint(config.Inbox.UserClientAPIHash),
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
