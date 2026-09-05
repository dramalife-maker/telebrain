# mtproto-receive Specification

## Purpose

TBD - created by archiving change 'grammers-inbox-receive'. Update Purpose after archive.

## Requirements

### Requirement: Long-lived user client receives updates when session is valid

When a valid grammers-reopenable user-client session exists, the system SHALL run a long-lived receive loop in the same process as the bot. The loop SHALL consume MTProto updates and feed eligible messages into the inbox capture pipeline. When no valid session exists, the system SHALL NOT run the receive loop.

#### Scenario: Valid session starts receive loop

- **WHEN** the application is running with a valid user-client session
- **THEN** a receive loop is active and can observe new messages for whitelisted chats

#### Scenario: No session skips receive loop

- **WHEN** the application is running without a valid user-client session
- **THEN** no user-client receive loop is started
- **THEN** the bot continues to handle Bot API traffic

#### Scenario: Shutdown stops receive loop

- **WHEN** the application shuts down or applies a settings restart
- **THEN** the receive loop is stopped with the other background tasks


<!-- @trace
source: grammers-inbox-receive
updated: 2026-09-05
code:
  - src/inbox/gate.rs
  - src/telegram_user/session_store.rs
  - src/inbox/capture.rs
  - src/db/schema.sql
  - src/settings/page.html
  - src/db/settings.rs
  - src/inbox/digest.rs
  - src/inbox/mod.rs
  - src/settings/tests.rs
  - src/telegram_user/grammers_login.rs
  - src/telegram_user/mod.rs
  - src/inbox/schedule.rs
  - Cargo.toml
  - src/brain.rs
  - src/inbox/candidates.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/db/store.rs
  - src/inbox/confirm.rs
  - src/telegram_user/supervision.rs
  - src/config.rs
  - src/settings/state.rs
  - src/inbox/record.rs
  - src/inbox/names.rs
  - src/inbox/runtime.rs
  - src/settings/handlers.rs
  - src/telegram_user/receive.rs
  - src/inbox/summary.rs
  - src/inbox/whitelist.rs
  - src/main.rs
  - src/inbox/mention.rs
  - src/lib.rs
  - src/telegram_user/auth.rs
  - AGENTS.md
  - src/settings/mod.rs
-->

---
### Requirement: MTProto updates map into inbox records

The receive path SHALL map each eligible Telegram user-client message into the existing inbox record shape (including `message_id`, `chat_id`, `thread_id`, `direction`, `from`, `date`, optional titles, text or media metadata, and optional `reply_to`) and SHALL append through the existing capture gates (session active, DM/group whitelist, group mention-or-reply). Operator-authored outbound messages in whitelisted chats SHALL be recorded as outbound. Mapping failure for a single update SHALL skip that update without stopping the loop.

#### Scenario: Whitelisted DM update is appended

- **WHEN** a private message arrives in a DM-whitelisted chat
- **THEN** an inbound inbox JSONL row is appended for that chat

#### Scenario: Group mention update is appended

- **WHEN** a group-whitelisted message mentions the logged-in user
- **THEN** an inbound inbox JSONL row is appended for that group

#### Scenario: Operator outbound is recorded

- **WHEN** the logged-in user sends a message in a whitelisted chat
- **THEN** an outbound inbox JSONL row is appended for that chat and thread

#### Scenario: Bad update is skipped

- **WHEN** an update cannot be mapped into an inbox record
- **THEN** the receive loop continues
- **THEN** no partial corrupt append is required for that update


<!-- @trace
source: grammers-inbox-receive
updated: 2026-09-05
code:
  - src/inbox/gate.rs
  - src/telegram_user/session_store.rs
  - src/inbox/capture.rs
  - src/db/schema.sql
  - src/settings/page.html
  - src/db/settings.rs
  - src/inbox/digest.rs
  - src/inbox/mod.rs
  - src/settings/tests.rs
  - src/telegram_user/grammers_login.rs
  - src/telegram_user/mod.rs
  - src/inbox/schedule.rs
  - Cargo.toml
  - src/brain.rs
  - src/inbox/candidates.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/db/store.rs
  - src/inbox/confirm.rs
  - src/telegram_user/supervision.rs
  - src/config.rs
  - src/settings/state.rs
  - src/inbox/record.rs
  - src/inbox/names.rs
  - src/inbox/runtime.rs
  - src/settings/handlers.rs
  - src/telegram_user/receive.rs
  - src/inbox/summary.rs
  - src/inbox/whitelist.rs
  - src/main.rs
  - src/inbox/mention.rs
  - src/lib.rs
  - src/telegram_user/auth.rs
  - AGENTS.md
  - src/settings/mod.rs
-->

---
### Requirement: Connected settings can list recent dialogs from the user client

While the user client is connected, the settings recent-dialog API SHALL return dialog entries sourced from the user client (each with `chat_id`, a display `title` when available, and `is_group`). While disconnected, the API SHALL report `connected` false and an empty dialogs list.

#### Scenario: Connected lists dialogs

- **WHEN** the user client is connected
- **AND** the operator requests recent dialogs
- **THEN** the response has `connected` true
- **THEN** dialogs include chat ids suitable for whitelist picking

#### Scenario: Disconnected returns empty dialogs

- **WHEN** the user client is not connected
- **AND** the operator requests recent dialogs
- **THEN** the response has `connected` false
- **THEN** `dialogs` is empty

<!-- @trace
source: grammers-inbox-receive
updated: 2026-09-05
code:
  - src/inbox/gate.rs
  - src/telegram_user/session_store.rs
  - src/inbox/capture.rs
  - src/db/schema.sql
  - src/settings/page.html
  - src/db/settings.rs
  - src/inbox/digest.rs
  - src/inbox/mod.rs
  - src/settings/tests.rs
  - src/telegram_user/grammers_login.rs
  - src/telegram_user/mod.rs
  - src/inbox/schedule.rs
  - Cargo.toml
  - src/brain.rs
  - src/inbox/candidates.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/db/store.rs
  - src/inbox/confirm.rs
  - src/telegram_user/supervision.rs
  - src/config.rs
  - src/settings/state.rs
  - src/inbox/record.rs
  - src/inbox/names.rs
  - src/inbox/runtime.rs
  - src/settings/handlers.rs
  - src/telegram_user/receive.rs
  - src/inbox/summary.rs
  - src/inbox/whitelist.rs
  - src/main.rs
  - src/inbox/mention.rs
  - src/lib.rs
  - src/telegram_user/auth.rs
  - AGENTS.md
  - src/settings/mod.rs
-->