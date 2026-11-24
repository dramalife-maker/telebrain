# go-user-client Specification

## Purpose

Requires the Go reimplementation to provide the Telegram user-client login, session persistence and long-lived receive that feed the inbox, matching the Rust implementation's external behavior.

## Requirements

### Requirement: User-client login API parity

The Go implementation SHALL provide `/settings/api/user-client/status`, `/settings/api/user-client/start`, `/settings/api/user-client/code` and `/settings/api/user-client/password` with the same paths, JSON shapes, status codes and texts as the Rust implementation, using an MTProto client to request the login code, submit the code and submit a 2FA password. On success it SHALL persist a reopenable session in its own file under the data directory and SHALL persist `api_id` and `api_hash` in the settings store. Status responses SHALL NOT contain session material or the raw `api_hash`.

#### Scenario: Status does not leak secrets

- **GIVEN** a completed login
- **WHEN** a client calls `GET /settings/api/user-client/status`
- **THEN** the response reports connected and contains neither the session content nor the `api_hash`

#### Scenario: Restart reuses the session

- **GIVEN** a completed login
- **WHEN** the process restarts
- **THEN** the user client connects with the saved session and credentials without a new code


<!-- @trace
source: go-user-client
updated: 2026-11-24
code:
  - contract-tests/README.md
  - src/inbox/gate.rs
  - src/inbox/mod.rs
  - src/main.rs
  - src/telegram_user/mod.rs
  - src/telegram_user/receive.rs
tests:
  - contract-tests/batch2_helpers_test.go
  - contract-tests/command_reply_race_test.go
  - src/inbox/test_feed.rs
  - src/telegram_user/test_feed.rs
-->

---
### Requirement: Long-lived receive produces observed messages

When a valid session and credentials exist and the user-client configured flag is true, the Go implementation SHALL run a receive task that converts each incoming or outgoing message update into an observed message with the same fields as the Rust implementation's observed-message shape and hands it to a replaceable downstream consumer without blocking the update pump. The task SHALL reconnect after an idle stall, SHALL retry within a bounded budget, and when the budget is exhausted SHALL stop, disable the inbox, send one alert through the bot to the configured home, and mark the settings status as requiring re-login. It SHALL stop through the shared shutdown path.

#### Scenario: Update mapped to an observed message

- **GIVEN** a group text message update from chat `-100777` thread `6`
- **WHEN** the receive task processes it
- **THEN** the consumer receives an observed message with the chat id, thread id, sender, text, date and operator mention flags filled as the Rust implementation does

#### Scenario: Retry budget exhausted

- **WHEN** the session fails to connect more times than the retry budget allows
- **THEN** the receive task stops, the inbox is disabled, exactly one alert is sent to the home, and the status reports re-login required


<!-- @trace
source: go-user-client
updated: 2026-11-24
code:
  - contract-tests/README.md
  - src/inbox/gate.rs
  - src/inbox/mod.rs
  - src/main.rs
  - src/telegram_user/mod.rs
  - src/telegram_user/receive.rs
tests:
  - contract-tests/batch2_helpers_test.go
  - contract-tests/command_reply_race_test.go
  - src/inbox/test_feed.rs
  - src/telegram_user/test_feed.rs
-->

---
### Requirement: Recent dialogs are listed

The Go implementation SHALL list recent dialogs from the connected user client with the same fields as the Rust implementation for the settings page, and SHALL report the user client as unavailable when it is not connected.

#### Scenario: Not connected

- **WHEN** recent dialogs are requested without a connected user client
- **THEN** the response reports the user client as unavailable with the Rust status code and text

<!-- @trace
source: go-user-client
updated: 2026-11-24
code:
  - contract-tests/README.md
  - src/inbox/gate.rs
  - src/inbox/mod.rs
  - src/main.rs
  - src/telegram_user/mod.rs
  - src/telegram_user/receive.rs
tests:
  - contract-tests/batch2_helpers_test.go
  - contract-tests/command_reply_race_test.go
  - src/inbox/test_feed.rs
  - src/telegram_user/test_feed.rs
-->