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

---
### Requirement: Session file is separate and tolerates unreadable content

The Go implementation SHALL store the user-client session in its own file `telegram_user.gotd.session` under the data directory, never in the file name used by the former Rust implementation. A session file that cannot be parsed SHALL be treated as no session: the status SHALL report that login is required, a login attempt SHALL proceed to request the code and SHALL overwrite the file with the new session, and the inbox SHALL stay inactive until a valid session exists. The process SHALL log one warning naming the file, without its content. When `telegram_user.gotd.session` does not exist and the old `telegram_user.session` parses as a gotd session, it SHALL be renamed to the new name once at startup; a file that does not parse SHALL be left untouched.

#### Scenario: Leftover file in another format

- **GIVEN** `telegram_user.gotd.session` contains bytes that are not a valid session
- **WHEN** the operator starts a login from the settings page
- **THEN** the code request succeeds and the completed login replaces the file with a valid session

#### Scenario: A Go session under the old name is moved once

- **GIVEN** `telegram_user.gotd.session` does not exist and `telegram_user.session` is a valid gotd session
- **WHEN** the user client starts
- **THEN** the file is renamed to `telegram_user.gotd.session` and used without a new login

#### Scenario: Rust session file is ignored

- **GIVEN** a `telegram_user.session` file left by the former Rust implementation and no `telegram_user.gotd.session`
- **WHEN** the status is requested
- **THEN** it reports that login is required and the old file is not modified

<!-- @trace
source: go-user-client-session-file
updated: 2026-11-25
code:
  - AGENTS.md
  - domain/userclient/userclient.go
  - services/userclient/connection.go
tests:
  - services/userclient/session_storage_test.go
  - services/userclient/session_test.go
-->

---
### Requirement: Private chat names do not depend on update entities

When an observed private-chat message's update carries no entity for the other user, the user client SHALL fill the chat title and the sender name from names it already knows for that user id: users seen in earlier updates, the recent dialogs, or a lookup through the existing live connection. A lookup SHALL NOT open another session and SHALL NOT delay delivering the observed message to the inbox for more than five seconds. When no name is found, the title and sender SHALL stay empty and the message SHALL still be observed.

#### Scenario: Short private message without entities

- **GIVEN** the user client has seen user `998298415` named `小美` in an earlier update or in the recent dialogs
- **WHEN** a private message from that user arrives as a short update with no user entity
- **THEN** the observed message has chat title `小美` and sender `小美`

#### Scenario: Unknown user still observed

- **GIVEN** no name is known or found for user `555`
- **WHEN** a private message from that user arrives without entities
- **THEN** the message is observed with no chat title and no sender name


<!-- @trace
source: go-inbox-private-chat-names
updated: 2026-11-27
code:
  - AGENTS.md
  - cmd/server/providers.go
  - domain/userclient/state.go
  - services/inbox/advice.go
  - services/inbox/names.go
  - services/userclient/live_source.go
  - services/userclient/names.go
  - services/userclient/receive.go
  - services/userclient/service.go
  - services/userclient/source.go
tests:
  - services/inbox/advice_chat_titles_test.go
  - services/userclient/names_test.go
  - services/userclient/receive_test.go
  - services/userclient/service_log_test.go
-->

---
### Requirement: Observed-message log records values

The log entry written for each observed message SHALL record the thread id and chat title as their values, and as empty when absent, never as memory addresses. It SHALL NOT include the message text.

#### Scenario: Log of a topic message

- **WHEN** a message in topic `42` of chat `工作群` is observed
- **THEN** the log entry has `thread_id=42` and `chat_title=工作群`

<!-- @trace
source: go-inbox-private-chat-names
updated: 2026-11-27
code:
  - AGENTS.md
  - cmd/server/providers.go
  - domain/userclient/state.go
  - services/inbox/advice.go
  - services/inbox/names.go
  - services/userclient/live_source.go
  - services/userclient/names.go
  - services/userclient/receive.go
  - services/userclient/service.go
  - services/userclient/source.go
tests:
  - services/inbox/advice_chat_titles_test.go
  - services/userclient/names_test.go
  - services/userclient/receive_test.go
  - services/userclient/service_log_test.go
-->