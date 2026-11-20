# contract-tests Specification

## Purpose

Defines a black-box contract test suite, written in Go, that drives a built telebrain executable only through its external interfaces with fake external services, so the same scenarios verify the Rust implementation and any reimplementation.

## Requirements

### Requirement: Contract test suite execution

The repository SHALL contain a Go module in `contract-tests/` whose tests run with `go test ./...` from that directory against the executable named by the environment variable `TELEBRAIN_BIN`. When `TELEBRAIN_BIN` is unset the tests SHALL fail with a message explaining how to set it. Each test SHALL start its own executable instance in a fresh temporary directory with an empty database, SHALL interact with it only through HTTP, MCP, the fake Telegram Bot API and the fake agent, and SHALL stop the instance and remove the directory when it ends. Tests SHALL NOT read or modify any database other than their own temporary one, and SHALL NOT contact the real Telegram API or any network host other than loopback. `contract-tests/README.md` SHALL describe how to build the executable and run the suite.

#### Scenario: Missing binary path

- **WHEN** `go test ./...` runs without `TELEBRAIN_BIN`
- **THEN** the tests fail with a message naming `TELEBRAIN_BIN`

#### Scenario: Isolated instances

- **WHEN** two tests run
- **THEN** each uses its own temporary directory, database and port, and both directories are removed afterwards


<!-- @trace
source: contract-tests-foundation
updated: 2026-11-20
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/go.mod
  - contract-tests/harness/bin.go
  - contract-tests/harness/console.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
  - contract-tests/internal/mcpclient/client.go
  - contract-tests/internal/sse/sse.go
tests:
  - contract-tests/events_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/hostguard_test.go
  - contract-tests/main_test.go
  - contract-tests/mcp_todos_test.go
  - contract-tests/startup_test.go
  - contract-tests/telegram_test.go
  - contract-tests/todos_api_test.go
-->

---
### Requirement: Fake external services

The suite SHALL provide a fake Telegram Bot API reached through `TELEBRAIN_TELEGRAM_API_URL` that answers the requests telebrain makes at startup and during conversations, lets a test inject a user message or callback for a given chat and user, and records every request the bot sends. It SHALL provide a fake agent executable speaking ACP over stdio that follows a per-test script of actions, including replying with text and calling a telebrain MCP tool through the MCP server passed at session creation, and records the prompts it receives. The fake agent SHALL be selected through the agent configuration saved by `PUT /settings/api/config`.

#### Scenario: Fake agent calls an MCP tool

- **GIVEN** a script telling the fake agent to call `send_message` with text `pong`
- **WHEN** an allowed user sends `ping` through the fake Bot API
- **THEN** the fake agent records a prompt containing `ping` and the fake Bot API records text `pong` delivered to the same chat, as a `sendMessage` or as an `editMessageText` of the placeholder message the bot sent earlier


<!-- @trace
source: contract-tests-foundation
updated: 2026-11-20
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/go.mod
  - contract-tests/harness/bin.go
  - contract-tests/harness/console.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
  - contract-tests/internal/mcpclient/client.go
  - contract-tests/internal/sse/sse.go
tests:
  - contract-tests/events_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/hostguard_test.go
  - contract-tests/main_test.go
  - contract-tests/mcp_todos_test.go
  - contract-tests/startup_test.go
  - contract-tests/telegram_test.go
  - contract-tests/todos_api_test.go
-->

---
### Requirement: First scenario batch

The suite SHALL include passing tests against the Rust executable for: reaching running mode through the settings API from an empty database; creating, listing, updating and completing a todo through `/api/todos`; adding, updating and completing a todo through the MCP todo tools with the result beginning with the confirmation card first line; receiving a `todos` event on `/api/events` after a todo is created through MCP; rejecting an API request whose Host header fails the same-origin check; a Telegram round trip from an allowed user to the agent and back; and ignoring a message from a user outside the allowed list. Each test SHALL name, in its function name or a comment, the `openspec/specs` capability and Requirement it verifies.

#### Scenario: Suite is green on Rust

- **WHEN** the suite runs twice against the current Rust executable
- **THEN** every test passes both times

#### Scenario: Disallowed user is ignored

- **WHEN** a user outside the allowed list sends a message through the fake Bot API
- **THEN** the fake agent receives no prompt and the bot sends no reply to that chat

<!-- @trace
source: contract-tests-foundation
updated: 2026-11-20
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/go.mod
  - contract-tests/harness/bin.go
  - contract-tests/harness/console.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/fakebot.go
  - contract-tests/harness/instance.go
  - contract-tests/internal/agentscript/script.go
  - contract-tests/internal/mcpclient/client.go
  - contract-tests/internal/sse/sse.go
tests:
  - contract-tests/events_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/hostguard_test.go
  - contract-tests/main_test.go
  - contract-tests/mcp_todos_test.go
  - contract-tests/startup_test.go
  - contract-tests/telegram_test.go
  - contract-tests/todos_api_test.go
-->