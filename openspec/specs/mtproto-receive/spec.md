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

---
### Requirement: Update pump must not block on inbox persistence

The long-lived receive path SHALL separate MTProto update pumping from inbox persistence. The pump SHALL advance the grammers update stream (or test double) by mapping eligible new messages into an application queue without waiting for JSONL append or other inbox disk writes to finish. A consumer SHALL read from that queue and invoke the existing capture append path. Slow or deferred dialog listing MUST NOT prevent the pump from starting to dequeue updates after the update stream is live.

#### Scenario: Slow append does not stall the update pump

- **WHEN** the consumer is delayed while persisting an observed message
- **AND** further new messages arrive on the update stream
- **THEN** the pump continues to dequeue updates into the application queue without awaiting those appends

#### Scenario: Dialog listing does not gate the first pumped messages

- **WHEN** the receive loop starts with a live update stream
- **AND** recent-dialog listing is slow or deferred
- **THEN** observed messages are still pumped toward capture without waiting for dialog listing to finish


<!-- @trace
source: inbox-update-pump-backpressure
updated: 2026-09-07
code:
  - src/telegram_user/receive.rs
-->

---
### Requirement: Catch-up must not silently drop updates in the grammers queue

When catch-up is enabled, the system SHALL NOT rely on raising `update_queue_limit` from 100 to another ad-hoc finite number as the sole mitigation for overflows. The system SHALL configure grammers update streaming so that updates are not silently discarded by the library queue-limit path under catch-up (for this change: `update_queue_limit` disabled / `None`), and SHALL apply backpressure in the application queue instead. If the application queue cannot accept messages, the system SHALL surface a warning rather than depending on grammers` silent drop log as the primary control.

#### Scenario: Configuration disables silent library queue drops under catch-up

- **WHEN** the user-client update stream is started with catch-up enabled
- **THEN** the stream configuration does not use the default finite `update_queue_limit` of 100 as the drop mechanism
- **THEN** `update_queue_limit` is `None` (disabled) unless a later change documents a batch-size-based finite limit with explicit rationale

#### Scenario: Application queue pressure is observable

- **WHEN** the application observed-message queue remains full long enough to block the pump
- **THEN** the system emits a warning that indicates queue pressure or blocked send

<!-- @trace
source: inbox-update-pump-backpressure
updated: 2026-09-07
code:
  - src/telegram_user/receive.rs
-->

---
### Requirement: Update stream idle stall triggers reconnect

While the long-lived receive loop is active, the system SHALL treat a period with no successfully received MTProto update from the update stream as a stall. The idle limit SHALL be 300 seconds by default. When that limit is exceeded, the system SHALL log a warning that names the stall, end the current receive loop iteration without counting it as a session-auth failure, and reconnect a new update source. Successful receipt of any update from the stream SHALL reset the idle timer, including updates that are later skipped by mapping or inbox gates.

#### Scenario: Idle timeout reconnects the update source

- **WHEN** the receive loop is active and no update is received from the update stream for 300 seconds
- **THEN** the system logs a stall warning
- **THEN** the current update source is dropped and a new receive connection is started

##### Example: five-minute idle

- **GIVEN** receive is active and the last stream update was at T0
- **WHEN** the clock reaches T0 + 300 seconds with no further stream updates
- **THEN** a stall reconnect is attempted

#### Scenario: Stream update resets the idle timer

- **WHEN** an MTProto update is successfully read from the update stream before the idle limit
- **THEN** the idle timer restarts from that moment
- **THEN** no stall reconnect is triggered solely by wall-clock time since loop start

#### Scenario: Stall reconnect does not disable inbox

- **WHEN** a stall reconnect occurs
- **THEN** the system does not mark the inbox session as requiring re-login
- **THEN** the system does not apply the session-failure exhausted path used for auth/connect failures


<!-- @trace
source: mtproto-receive-stall-reconnect
updated: 2026-09-09
code:
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/settings/tests.rs
  - src/telegram_user/receive.rs
  - src/main.rs
  - src/settings/mod.rs
  - src/settings/state.rs
-->

---
### Requirement: Receive task reconnects until shutdown

After the receive loop iteration ends for a non-shutdown reason (including stall reconnect and clean stream end), the system SHALL start another connection attempt while the application remains running and shutdown has not been signaled. When shutdown or settings restart signals stop, the system SHALL stop reconnecting and end the receive task.

#### Scenario: Non-shutdown loop exit reconnects

- **WHEN** the current receive loop iteration ends without a shutdown signal
- **THEN** the system attempts to connect a new update source and continue receiving

#### Scenario: Shutdown stops reconnecting

- **WHEN** application shutdown or settings restart signals the receive task to stop
- **THEN** the receive task does not open a new update source after the signal


<!-- @trace
source: mtproto-receive-stall-reconnect
updated: 2026-09-09
code:
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/settings/tests.rs
  - src/telegram_user/receive.rs
  - src/main.rs
  - src/settings/mod.rs
  - src/settings/state.rs
-->

---
### Requirement: Receive health is observable

The system SHALL expose receive health including whether the receive loop is marked active, the timestamp of the last successfully read stream update when known, and the count of stall-triggered reconnects in the current process. The user-client status API SHALL include these fields alongside the existing connected flag.

#### Scenario: Status API reports receive health fields

- **WHEN** a client calls the user-client status endpoint while a session file is configured
- **THEN** the JSON includes `receive_active`, `last_update_at` (RFC3339 string or null), and `stall_reconnect_count`

<!-- @trace
source: mtproto-receive-stall-reconnect
updated: 2026-09-09
code:
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/settings/tests.rs
  - src/telegram_user/receive.rs
  - src/main.rs
  - src/settings/mod.rs
  - src/settings/state.rs
-->

---
### Requirement: Live receive Client is published for oversized document fetch

When the long-lived user-client receive loop holds an authorized grammers `Client`, the system SHALL publish a clone of that `Client` for oversized document fetch and SHALL clear it when the receive loop stops, reconnects away from that `Client`, or the process shuts down. The system SHALL NOT open a second session file to serve document fetch. Callers SHALL use the published `Client` concurrently with update consumption, the same way dialog listing already clones the `Client`.

#### Scenario: Connect publishes the Client

- **WHEN** `GrammersUpdateSource` connects with a valid authorized session
- **THEN** a clone of that `Client` is available to oversized document fetch

#### Scenario: Stop clears the Client

- **WHEN** the receive loop ends or the update source is dropped
- **THEN** oversized document fetch no longer sees a live `Client`

#### Scenario: No session publishes nothing

- **WHEN** no valid user-client session exists and the receive loop is not started
- **THEN** oversized document fetch has no live `Client`

<!-- @trace
source: mtproto-document-fallback
updated: 2026-09-15
code:
  - src/brain.rs
  - src/main.rs
  - src/telegram_user/mod.rs
  - src/chat/telegram.rs
  - src/telegram_user/receive.rs
-->