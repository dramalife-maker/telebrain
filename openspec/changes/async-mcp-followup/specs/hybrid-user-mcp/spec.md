## MODIFIED Requirements

### Requirement: User MCP strategy is always hybrid

For scheduled agent sessions and for followup short-lived agent sessions, telebrain SHALL use a hybrid MCP strategy: telebrain SHALL NOT prevent the agent process from loading its own user-scope MCP configuration, AND telebrain SHALL attach the telebrain built-in MCP server via ACP `mcp_servers` so tools such as `mytodo_*`, `schedule_*`, and `followup_*` are available when those tools are registered. Telebrain SHALL NOT expose a configuration switch that selects pure-native or pure-inject modes. Telebrain SHALL NOT resolve or re-inject the operator's full user-scope MCP list as the inject payload for this strategy.

#### Scenario: Hybrid attach is telebrain only for scheduled agents

- **WHEN** a caller builds the hybrid inject list for a scheduled agent session
- **THEN** the list contains the telebrain built-in MCP server reference and does not contain servers copied from the operator's Cursor or Claude user MCP config files

#### Scenario: Hybrid attach is telebrain only for followup agents

- **WHEN** a caller builds the hybrid inject list for a due followup agent session
- **THEN** the list contains the telebrain built-in MCP server reference and does not contain servers copied from the operator's Cursor or Claude user MCP config files

#### Scenario: Attaching telebrain does not imply replacing user MCP

- **WHEN** an ACP session is opened with `mcp_servers` set to the telebrain built-in server only
- **THEN** telebrain treats that argument as an additive attach for the telebrain tools (per verified Cursor and Claude ACP merge behavior) and does not implement a user-MCP wipe as part of this strategy
