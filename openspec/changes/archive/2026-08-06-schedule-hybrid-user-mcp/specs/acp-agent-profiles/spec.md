## ADDED Requirements

### Requirement: Scheduled sessions attach telebrain MCP without parsing user MCP files

Callers that open scheduled agent ACP sessions SHALL obtain the telebrain built-in `McpServerRef` from application wiring (the same MCP URL/token/name used by the resident brain path) and SHALL pass it as `mcp_servers`. Those callers SHALL NOT parse Cursor or Claude user-scope MCP config files at the schedule call site. Agent-family protocol quirks remain owned by the agent profile; the hybrid attach of telebrain MCP is independent of per-profile user-MCP file resolvers.

#### Scenario: Scheduler does not parse Cursor or Claude MCP files

- **WHEN** a scheduled agent session is opened for a catalog agent
- **THEN** the `mcp_servers` argument includes the telebrain built-in server supplied by app wiring, and the scheduler module does not read `.cursor/mcp.json` or Claude JSON `mcpServers` to build that list
