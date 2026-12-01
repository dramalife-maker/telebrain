package codex

import (
	"strings"

	domain "telebrain/domain/agent"
)

// tokenEnvPrefix names the environment variable that carries the bearer token of an MCP server.
const tokenEnvPrefix = "TELEBRAIN_MCP_TOKEN"

// tokenEnvName is the variable of server: a single server uses the prefix alone, several are told apart by their upper case name.
func tokenEnvName(servers []domain.MCPServer, server domain.MCPServer) string {
	if len(servers) == 1 {
		return tokenEnvPrefix
	}
	return tokenEnvPrefix + "_" + strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(server.Name))
}

// mcpOverrides are the -c arguments that give codex the servers; the tokens are not among them. The values are not
// quoted: codex takes a value that is not TOML as the string itself, and a quote is not allowed in a batch launch.
func mcpOverrides(servers []domain.MCPServer) []string {
	var args []string
	for _, server := range servers {
		key := "mcp_servers." + server.Name
		args = append(args,
			"-c", key+".url="+server.URL,
			"-c", key+".bearer_token_env_var="+tokenEnvName(servers, server),
		)
	}
	return args
}

// mcpEnvironment are the environment entries that carry the tokens of servers.
func mcpEnvironment(servers []domain.MCPServer) []string {
	var entries []string
	for _, server := range servers {
		entries = append(entries, tokenEnvName(servers, server)+"="+server.Token)
	}
	return entries
}
