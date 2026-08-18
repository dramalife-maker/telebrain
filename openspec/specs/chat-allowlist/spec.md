# chat-allowlist Specification

## Purpose

TBD - created by archiving change 'thread-scoped-chat-allowlist'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/config.rs`（`ChatAccess`／`allowed`／`admin_id`／
`thread_ids` 驗證）、`src/chat/telegram.rs`（白名單過濾、`is_thread_allowed`）、
`src/main.rs`（`_route` 裡 admin_id 檢查與 mention gate）。

## Requirements

### Requirement: Inbound allowlist is chat, user, and optional thread

The system SHALL admit an inbound Telegram text message or slash command into processing only when all of the following hold for the message's chat:

1. The chat id is a key under `config.chat.allowed`.
2. The sender user id is listed in that chat's `user_ids`.
3. If that chat's access defines a non-empty `thread_ids` list, the message's internal `thread_id` (as produced by the same normalization used for session keys: Telegram General `message_thread_id` of `1` maps to `None`) is a member of that list; membership of `None` in the list admits General.

If any check fails, the system SHALL discard the update silently from the user's perspective and SHALL emit a warning log. The system SHALL NOT deliver a Telegram reply for a discarded update.

When `thread_ids` is omitted for a chat, the system SHALL NOT apply a thread membership check for that chat (any thread, including General, is admitted after chat and user checks).

#### Scenario: Message in an allowlisted topic is admitted

- **WHEN** an allowed user sends a message in chat `C` on topic whose internal `thread_id` is `"42"`, and `C`'s access lists `thread_ids: [42]`
- **THEN** the message enters the inbound inbox for further routing

##### Example: topic match

- **GIVEN** `allowed[-100].user_ids = [975702961]` and `allowed[-100].thread_ids = [42]`
- **WHEN** user `975702961` posts in chat `-100` with Telegram `message_thread_id = 42`
- **THEN** the adapter enqueues an `IncomingMessage` with `thread_id = "42"`

#### Scenario: Message outside allowlisted topics is discarded

- **WHEN** an allowed user sends a message in chat `C` on a topic whose internal `thread_id` is not in `C`'s `thread_ids`
- **THEN** the update is discarded with a warning log and no Telegram reply

##### Example: wrong topic

- **GIVEN** `allowed[-100].user_ids = [975702961]` and `allowed[-100].thread_ids = [42]`
- **WHEN** user `975702961` posts in chat `-100` with Telegram `message_thread_id = 99`
- **THEN** no `IncomingMessage` is enqueued

#### Scenario: Omitted thread_ids preserves chat-wide admission

- **WHEN** an allowed user sends a message in any topic (including General) of a chat whose access omits `thread_ids`
- **THEN** the message is admitted after the chat and user checks (same behavior as before this capability)

#### Scenario: General requires explicit null in thread_ids

- **WHEN** a chat's `thread_ids` is set and does not include `null`, and an allowed user posts in General (Telegram `message_thread_id` absent or `1`, internal `thread_id` `None`)
- **THEN** the update is discarded

##### Example: General with null listed

- **GIVEN** `allowed[-100].thread_ids = [null, 42]`
- **WHEN** an allowed user posts in General of that chat
- **THEN** the message is admitted with `thread_id = None`


<!-- @trace
source: thread-scoped-chat-allowlist
updated: 2026-08-06
code:
  - src/telebrain/__main__.py
  - config.example.yaml
  - src/telebrain/chat/telegram.py
  - uv.lock
  - src/telebrain/config.py
tests:
  - tests/test_logging.py
  - tests/test_config.py
  - tests/test_mcp_tools.py
  - tests/test_telegram.py
-->

---
### Requirement: thread_ids configuration shape and validation

`ChatAccess` SHALL allow an optional `thread_ids` field. When present, `thread_ids` MUST be a non-empty list whose elements are each either an integer topic id other than `1`, or `null` (YAML/JSON null) meaning General. Config load MUST fail fast if `thread_ids` is present but empty, or if any element is the integer `1`.

#### Scenario: Reject literal 1 in thread_ids

- **WHEN** config sets `thread_ids: [1]` for any chat
- **THEN** configuration loading fails with a validation error

#### Scenario: Reject empty thread_ids list

- **WHEN** config sets `thread_ids: []` for any chat
- **THEN** configuration loading fails with a validation error

#### Scenario: Accept null and positive topic ids

- **WHEN** config sets `thread_ids: [null, 42]` for a chat
- **THEN** configuration loading succeeds and that chat admits General and topic `42`


<!-- @trace
source: thread-scoped-chat-allowlist
updated: 2026-08-06
code:
  - src/telebrain/__main__.py
  - config.example.yaml
  - src/telebrain/chat/telegram.py
  - uv.lock
  - src/telebrain/config.py
tests:
  - tests/test_logging.py
  - tests/test_config.py
  - tests/test_mcp_tools.py
  - tests/test_telegram.py
-->

---
### Requirement: New topics are not automatically allowlisted

When a chat defines `thread_ids`, the system SHALL NOT automatically add a newly created forum topic (including one opened by `/task`) to that chat's allowlist. Messages in a new topic are admitted only if that topic's id is already present in `thread_ids` (after the usual user check).

#### Scenario: /task topic outside the list is not admitted later

- **WHEN** an allowed user in an already-allowlisted thread of chat `C` issues `/task` and the system opens topic `T`, and `T` is not in `C`'s `thread_ids`
- **THEN** subsequent user messages in topic `T` are discarded by the inbound allowlist until `T` is added to config and the process reloads configuration


<!-- @trace
source: thread-scoped-chat-allowlist
updated: 2026-08-06
code:
  - src/telebrain/__main__.py
  - config.example.yaml
  - src/telebrain/chat/telegram.py
  - uv.lock
  - src/telebrain/config.py
tests:
  - tests/test_logging.py
  - tests/test_config.py
  - tests/test_mcp_tools.py
  - tests/test_telegram.py
-->

---
### Requirement: Outbound paths do not re-check the chat allowlist

`send_message`, `send_file`, and other outbound delivery paths SHALL NOT re-validate `config.chat.allowed` (including `thread_ids`). Inbound admission remains the gate, consistent with the existing agent reply channel rules for `chat_id`.

#### Scenario: send_message does not consult thread_ids

- **WHEN** `send_message` is invoked with any `chat_id` / `thread_id` pair
- **THEN** the call does not query or enforce `config.chat.allowed` / `thread_ids` as a precondition of accepting the tool call

#### Scenario: send_file does not consult thread_ids

- **WHEN** `send_file` is invoked with any `chat_id` / `thread_id` pair
- **THEN** the call does not query or enforce `config.chat.allowed` / `thread_ids` as a precondition of accepting the tool call


<!-- @trace
source: mcp-send-file
updated: 2026-08-18
code:
  - src/scheduler.rs
  - src/projects.rs
  - src/chat/telegram.rs
  - src/mcp/relay.rs
  - src/mcp/server.rs
  - src/brain.rs
  - src/mcp/tools.rs
  - src/chat/mod.rs
  - src/db/userdata.rs
-->

---
### Requirement: config.chat.admin_id is required and must be a member of some chat's user_ids

`ChatConfig` SHALL require an `admin_id: int` field, global across all chats in `config.chat.allowed`. Configuration loading SHALL fail with a validation error when `admin_id` is missing, and SHALL also fail when `admin_id` does not appear in the `user_ids` of at least one entry in `config.chat.allowed`.

#### Scenario: Missing admin_id fails config load

- **WHEN** `config.yaml`'s `chat` section omits `admin_id`
- **THEN** configuration loading fails with a validation error

#### Scenario: admin_id not present in any chat's user_ids fails config load

- **WHEN** `config.yaml` sets `chat.admin_id` to a value that does not appear in any `chat.allowed.<chat_id>.user_ids` list
- **THEN** configuration loading fails with a validation error

#### Scenario: admin_id present in at least one chat's user_ids loads successfully

- **WHEN** `config.yaml` sets `chat.admin_id` to a value that appears in `chat.allowed.<chat_id>.user_ids` for at least one `chat_id`
- **THEN** configuration loading succeeds


<!-- @trace
source: admin-only-commands
updated: 2026-08-06
code:
  - config.example.yaml
  - src/telebrain/brain.py
  - src/telebrain/projects.py
  - src/telebrain/db/schema.sql
  - src/telebrain/commands.py
  - src/telebrain/db/store.py
  - src/telebrain/__main__.py
  - uv.lock
  - src/telebrain/config.py
  - src/telebrain/db/userdata.py
tests:
  - tests/test_main.py
  - tests/test_config.py
  - tests/test_commands.py
  - tests/test_projects.py
  - tests/test_brain.py
  - tests/test_notion_reporter_config.py
  - tests/test_sessions_store.py
-->

---
### Requirement: Only the configured admin can trigger slash commands

For an inbound message that already passed the existing chat/user/thread allowlist and that looks like a slash command (`commands.looks_like_command()` is true), the system SHALL further require that the message's sender id equals `config.chat.admin_id`. When the sender is not the admin, the system SHALL discard the message silently from the user's perspective — it SHALL NOT be parsed as a command, SHALL NOT produce a reply, and SHALL NOT be forwarded to the brain as an ordinary conversation message — and SHALL emit a warning log. This check applies to every slash command uniformly; there is no per-command exception. Messages that do not look like a slash command are unaffected by this requirement and continue to be governed solely by the existing chat/user/thread allowlist.

#### Scenario: The admin can use slash commands

- **WHEN** the user whose id equals `config.chat.admin_id` sends `/task 到 crm-tool 專案中，執行 crm 更新流程` in an allowed chat
- **THEN** the message is parsed and dispatched as a command as before this requirement

#### Scenario: A non-admin allowed user cannot use slash commands

- **WHEN** a user who is in `chat.allowed.<chat_id>.user_ids` but whose id does not equal `config.chat.admin_id` sends `/task <description>` in an allowed chat
- **THEN** the message is not parsed as a command
- **AND** no reply is sent
- **AND** a warning is logged

#### Scenario: A non-admin's command text is not forwarded to the brain

- **WHEN** a non-admin allowed user sends a message starting with `/`
- **THEN** the message is not forwarded to `Brain.handle()` or any other ordinary-conversation path

#### Scenario: Non-admin ordinary conversation is unaffected

- **WHEN** a non-admin allowed user sends a message that does not start with `/`
- **THEN** the message is processed exactly as it was before this requirement, governed only by the existing chat/user/thread allowlist

<!-- @trace
source: admin-only-commands
updated: 2026-08-06
code:
  - config.example.yaml
  - src/telebrain/brain.py
  - src/telebrain/projects.py
  - src/telebrain/db/schema.sql
  - src/telebrain/commands.py
  - src/telebrain/db/store.py
  - src/telebrain/__main__.py
  - uv.lock
  - src/telebrain/config.py
  - src/telebrain/db/userdata.py
tests:
  - tests/test_main.py
  - tests/test_config.py
  - tests/test_commands.py
  - tests/test_projects.py
  - tests/test_brain.py
  - tests/test_notion_reporter_config.py
  - tests/test_sessions_store.py
-->

---
### Requirement: home_thread_id configuration validation

`ChatConfig` SHALL allow an optional `home_thread_id` field at the same level as `group_id`. When present and non-null, the value MUST be an integer topic id other than `1`. Config load MUST fail fast if `home_thread_id` is the integer `1`. Omitted or null `home_thread_id` SHALL be accepted and mean operator home thread `None`. This field does not replace per-chat `thread_ids` allowlisting.

#### Scenario: Reject literal 1 in home_thread_id

- **WHEN** config sets `chat.home_thread_id: 1`
- **THEN** config load fails with a validation error naming `home_thread_id`

#### Scenario: Accept null or omitted home_thread_id

- **WHEN** config omits `home_thread_id` or sets `home_thread_id: null`
- **THEN** config load succeeds and operator home thread is `None`

#### Scenario: Accept non-1 integer home_thread_id

- **WHEN** config sets `chat.home_thread_id: 42`
- **THEN** config load succeeds

<!-- @trace
source: configurable-home-thread
updated: 2026-08-09
code:
  - src/brain.rs
  - src/main.rs
  - README.md
  - config.example.yaml
  - src/config.rs
-->