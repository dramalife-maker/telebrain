## ADDED Requirements

### Requirement: Confirmed inbox items are always written to mytodo

Every add-to-todos action for an inbox item SHALL write the todo through the built-in mytodo sink. The settings SHALL NOT contain a todo destination, an MCP server name, an MCP URL, a destination token or a destination instruction; a settings save or import containing `inbox.todo_destination`, `inbox.todo_mcp_name`, `inbox.todo_mcp_url`, `inbox.todo_mcp_token` or `inbox.todo_instruction` SHALL be rejected as an unknown field. The `app_settings` table SHALL NOT have the corresponding columns; opening a database that has them SHALL drop them through a versioned migration and keep every other setting unchanged. The settings page SHALL NOT show a todo destination section.

#### Scenario: Add writes a local todo

- **WHEN** the operator adds an inbox item to todos from Telegram or the console
- **THEN** a mytodo todo is created with the record id marker and the item stores its ref

#### Scenario: Old destination key is rejected

- **WHEN** a settings save contains `inbox.todo_destination`
- **THEN** the save is rejected with the unknown-field error and stored settings are unchanged

#### Scenario: Existing database loses the destination columns

- **GIVEN** a database whose `app_settings` has the destination columns and other non-default settings
- **WHEN** the application opens it
- **THEN** the destination columns no longer exist and every other setting has its previous value

## REMOVED Requirements

### Requirement: Todo destination is a single global setting defaulting to mytodo

**Reason**: The operator removed external todo destinations; inbox todos are always local.
**Migration**: Use a todo-sync connector to mirror mytodo to an external tool.

### Requirement: Destination Bearer token is masked in settings

**Reason**: The destination token no longer exists.
**Migration**: None; the column is dropped.

### Requirement: mcp_agent sink runs an isolated one-shot session mounting only the destination MCP

**Reason**: The `mcp_agent` sink is removed.
**Migration**: Use a todo-sync connector.

### Requirement: mcp_agent sink failure conditions

**Reason**: The `mcp_agent` sink is removed.
**Migration**: None.
