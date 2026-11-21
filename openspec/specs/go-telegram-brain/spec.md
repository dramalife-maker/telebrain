# go-telegram-brain Specification

## Purpose

Requires the Go reimplementation's Telegram message intake, allowlist, ACP agent sessions and brain conversation round trip to behave like the Rust implementation, as verified by the contract tests.

## Requirements

### Requirement: Telegram intake and allowlist parity

The Go implementation SHALL deliver an incoming Telegram message to the brain only when its chat, sender and optional thread match the saved chat allowlist with the same rules as the Rust implementation. A message failing the allowlist SHALL NOT reach the agent and SHALL NOT cause any bot request to that chat.

#### Scenario: Allowlist contract test

- **WHEN** the contract test `Test_Telegram_Allowlist_IgnoresDisallowedSenders` runs against the Go executable
- **THEN** it passes


<!-- @trace
source: go-telegram-brain
updated: 2026-11-21
code:
  - application/session
  - contract-tests/harness/instance.go
  - controllers/middleware/ready.go
  - database/repository/session.go
  - domain/agent
  - domain/chat
  - domain/relay
  - domain/session
  - routers/console.go
  - services/agent
  - services/brain
  - services/conversation
  - services/mcp/message_tools.go
  - services/telegram
tests:
  - contract-tests/todos_api_test.go
-->

---
### Requirement: Agent session and brain round trip parity

The Go implementation SHALL open an ACP session over stdio with the configured agent command and arguments for the `claude-code` profile, passing the local MCP server to the session as the Rust implementation does, and SHALL persist the session in the `sessions` table. The brain SHALL send the allowed user's message to the agent with the same briefing and message prefix format as the Rust implementation, SHALL provide the MCP `send_message` tool with the same arguments and relay behavior, and SHALL deliver relayed replies to the originating chat as a new message or as an edit of the placeholder message, as the Rust implementation does.

#### Scenario: Round trip contract test

- **WHEN** the contract test `Test_Telegram_RoundTrip_AllowedUser` runs against the Go executable
- **THEN** it passes

#### Scenario: Session is persisted

- **WHEN** an allowed user's first message opens an agent session
- **THEN** the `sessions` table holds a row for that chat with the ACP session id and agent name


<!-- @trace
source: go-telegram-brain
updated: 2026-11-21
code:
  - application/session
  - contract-tests/harness/instance.go
  - controllers/middleware/ready.go
  - database/repository/session.go
  - domain/agent
  - domain/chat
  - domain/relay
  - domain/session
  - routers/console.go
  - services/agent
  - services/brain
  - services/conversation
  - services/mcp/message_tools.go
  - services/telegram
tests:
  - contract-tests/todos_api_test.go
-->

---
### Requirement: Setup mode data API unavailability parity

While the Go implementation is in setup mode, the todo, todo type and other data APIs that the Rust implementation answers with HTTP 503 before the runtime is ready SHALL also answer with HTTP 503 and the same JSON error shape, and SHALL NOT read or write data. The contract tests SHALL include a scenario, added on the main branch, that verifies this for `/api/todos` against both implementations.

#### Scenario: Todos unavailable before setup completes

- **GIVEN** an instance still in setup mode
- **WHEN** the console requests `GET /api/todos`
- **THEN** the response is HTTP 503 with the same JSON error shape as the Rust implementation

<!-- @trace
source: go-telegram-brain
updated: 2026-11-21
code:
  - application/session
  - contract-tests/harness/instance.go
  - controllers/middleware/ready.go
  - database/repository/session.go
  - domain/agent
  - domain/chat
  - domain/relay
  - domain/session
  - routers/console.go
  - services/agent
  - services/brain
  - services/conversation
  - services/mcp/message_tools.go
  - services/telegram
tests:
  - contract-tests/todos_api_test.go
-->