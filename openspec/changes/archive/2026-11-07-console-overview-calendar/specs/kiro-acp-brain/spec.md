## MODIFIED Requirements

### Requirement: Personal todo MCP tools use the mytodo prefix

Telebrain SHALL expose personal-todo MCP tools under the names `mytodo_add`, `mytodo_list`, `mytodo_start`, `mytodo_complete`, and `mytodo_cancel`. `mytodo_list` SHALL list todos with status `open` and `doing` by default and each row SHALL show its status. `mytodo_start` SHALL set a todo to `doing`. It SHALL NOT register MCP tools named `todo_add`, `todo_list`, `todo_complete`, or `todo_cancel`. Brain briefing text and permission allowlists SHALL use the `mytodo_*` names.

#### Scenario: MCP tool list uses mytodo names only

- **WHEN** a client lists tools on the telebrain MCP server
- **THEN** the list SHALL include `mytodo_list` and SHALL NOT include `todo_list`

#### Scenario: Legacy todo tool names are absent

- **WHEN** a client attempts to call `todo_add` on the telebrain MCP server
- **THEN** the server SHALL not expose that tool name

#### Scenario: Started todo stays in the default list

- **WHEN** a client calls `mytodo_start` for a todo and then `mytodo_list` without a status
- **THEN** the list includes that todo marked `doing`
