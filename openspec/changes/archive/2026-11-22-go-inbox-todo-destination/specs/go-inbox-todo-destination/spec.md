## Purpose

Requires the Go reimplementation's inbox todo destination to behave like the Rust implementation, as verified by the ninth contract test batch, with the idempotency and secret-handling rules from `docs/design/go-inbox-db.md`.

## ADDED Requirements

### Requirement: Todo destination parity

The Go implementation SHALL keep the todo destination as one global setting defaulting to mytodo, SHALL mask the destination Bearer token in settings as the Rust implementation does, SHALL have every sink return an opaque reference and leave the record unprocessed on failure, SHALL include the record id marker in the todo content, and SHALL run the `mcp_agent` sink as an isolated one-shot agent session that mounts only the destination MCP server, with the same failure conditions as the Rust implementation.

#### Scenario: Destination contract tests

- **WHEN** `Test_Inbox_TodoDestination_MytodoMarker` and `Test_Inbox_TodoDestination_McpAgent` run against the Go executable
- **THEN** they pass

### Requirement: Sinks are idempotent and do not leak the token

The mytodo sink SHALL return the existing todo id when a todo from the same inbox source already exists. The `mcp_agent` sink SHALL rely on the record id marker for idempotency. Error text stored in `last_error`, the audit log or logs SHALL have the destination token replaced. Switching the destination away from `mcp_agent` SHALL clear the stored MCP URL and token. The token SHALL be passed to the mounted MCP server through a header or environment variable, never a command-line argument.

#### Scenario: Retried add returns the same todo

- **GIVEN** a candidate whose add created a todo and then crashed before the candidate was marked captured
- **WHEN** the add is retried after the claim lease expires
- **THEN** the mytodo sink returns the existing todo id and no second todo is created

#### Scenario: Token not in errors

- **GIVEN** an `mcp_agent` destination whose agent output echoes the token in its error
- **WHEN** the sink fails
- **THEN** the stored `last_error` and logs do not contain the token
