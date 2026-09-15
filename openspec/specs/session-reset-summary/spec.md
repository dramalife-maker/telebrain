# session-reset-summary Specification

## Purpose

TBD - created by archiving change 'session-reset-summary'. Update Purpose after archive.

## Requirements

### Requirement: Main-chat session is summarized before TTL or reset close

When telebrain is about to close a live in-memory session for a main-chat key (operator home classification: with `home_thread_id` unset, `thread_id` absent / NULL; with `home_thread_id` set, only `(group_id, home)`) because `session_reset_after_hours` has elapsed since the slot was opened, or because `/reset` was issued for that key, the system SHALL first attempt to obtain a plain-text continuation summary from that live ACP session, persist it as that row's `sessions.summary` (overwriting any previous value when a non-empty summary is obtained), and only then close the session. The summary turn SHALL instruct the agent to produce only the summary text and SHALL NOT be forwarded to the user as a normal chat reply. The system SHALL NOT create or append per-message conversation logs as part of this behavior.

#### Scenario: TTL expiry on main chat summarizes before close

- **WHEN** a live main-chat session slot has been open longer than `session_reset_after_hours`
- **AND** the next message triggers session replacement for that key
- **THEN** telebrain prompts that live session for a continuation summary before closing it
- **AND** a non-empty summary result is stored in `sessions.summary` for that `(chat_id, thread_id)`
- **AND** the user does not receive a separate Telegram message announcing that summarization is in progress

#### Scenario: /reset on main chat summarizes before close

- **WHEN** the allowed user sends `/reset` in a main-chat key while a live session exists for that key
- **THEN** telebrain attempts the summary turn on that live session before closing it
- **AND** then opens a new session for the same key per existing reload behavior

#### Scenario: Non-main-chat keys are not summarized

- **WHEN** a live session for a non-main-chat key expires by TTL or is closed by `/reset`
- **THEN** telebrain does not perform a summary turn for that session as part of this capability
- **AND** `sessions.summary` for that key is left unchanged by the close path

#### Scenario: Configured home summarizes; General on group_id does not

- **GIVEN** `group_id = G` and `home_thread_id = 42`
- **WHEN** `/reset` closes a live session for `(G, "42")`
- **THEN** a summary turn runs for that key
- **WHEN** `/reset` closes a live session for `(G, None)`
- **THEN** no summary turn runs for that key as part of this capability

##### Example: only main-chat keys summarize

| home_thread_id | key | trigger | summary turn |
| --- | --- | --- | --- |
| omitted | `(chat, NULL)` | TTL | yes |
| omitted | `(chat, topic-1)` | `/reset` | no |
| `42` | `(group_id, "42")` | `/reset` | yes |
| `42` | `(group_id, NULL)` | `/reset` | no |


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

---
### Requirement: Summary failures do not block close or clear prior summary

If the summary prompt fails, times out, or returns only blank text, the system SHALL leave any existing `sessions.summary` value unchanged, SHALL still close the session, SHALL still reload when the trigger was `/reset`, SHALL still complete the agent switch when the trigger was `/agent`, and SHALL NOT send the user an error dedicated to summarization failure. If the summary turn nonetheless enqueues a `send_message` or `send_file` relay entry for that conversation key, the system SHALL discard that relay entry so it is not shown as the user's next reply and no document from that turn is delivered.

#### Scenario: Failed summary keeps previous value and still closes

- **WHEN** a main-chat summary turn errors or times out during TTL replacement or `/reset`
- **AND** that sessions row already had a non-NULL `summary`
- **THEN** the stored `summary` remains the previous value
- **AND** the session is still closed (and reloaded when the trigger was `/reset`)

#### Scenario: Failed summary on agent switch still switches

- **WHEN** a summary turn errors, times out, or returns only blank text during a successful `/agent` rebuild
- **AND** that sessions row already had a non-NULL `summary`
- **THEN** the stored `summary` remains the previous value
- **AND** the agent switch still completes
- **AND** the user-visible success reply does not depend on summary success

#### Scenario: Accidental send_message during summary is dropped

- **WHEN** the summary turn causes a `send_message` relay entry for that conversation key
- **THEN** that relay entry is discarded before control returns to the user-visible reload, agent-switch, or next prompt path
- **AND** the user does not receive that summary text as a normal bot reply from the summary turn

#### Scenario: Accidental send_file during summary is dropped

- **WHEN** the summary turn causes a `send_file` relay entry for that conversation key
- **THEN** that relay entry is discarded before control returns to the user-visible reload, agent-switch, or next prompt path
- **AND** the user does not receive that file as a document from the summary turn


<!-- @trace
source: agent-switch-summary
updated: 2026-09-15
code:
  - src/brain.rs
  - src/chat/telegram.rs
  - src/telegram_user/receive.rs
  - src/telegram_user/mod.rs
  - CLAUDE.md
  - README.md
-->

---
### Requirement: Fresh main-chat sessions receive the stored summary after briefing

When telebrain opens a **new** underlying ACP session (`is_new`) for a main-chat key and the corresponding `sessions` row has a non-empty `summary`, the system SHALL send that summary to the new session as its own silent `prompt` turn after project/thread system prompts (if any) and after the main-chat briefing. When resume of the prior ACP session succeeds (`is_new` is false), the system SHALL NOT inject `sessions.summary` into that resumed session.

#### Scenario: New main-chat session is injected with summary

- **WHEN** a new underlying ACP session is opened for a main-chat key
- **AND** `sessions.summary` for that key is non-empty
- **THEN** after system prompts and briefing, telebrain prompts the new session with that summary text
- **AND** that injection turn is not relayed to the user as a chat message

#### Scenario: Successful resume skips summary injection

- **WHEN** telebrain successfully resumes an existing ACP session for a main-chat key
- **THEN** it does not send `sessions.summary` as an injection turn on that resumed session

#### Scenario: Empty summary skips injection

- **WHEN** a new underlying ACP session is opened for a main-chat key
- **AND** `sessions.summary` is NULL or empty
- **THEN** telebrain does not send an extra summary injection turn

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

---
### Requirement: Agent switch summarizes any live session key before close

When a successful `/agent <name>` is about to close a live in-memory session for the current `(chat_id, thread_id)`, including non-main-chat topic keys, the system SHALL first attempt to obtain a plain-text continuation summary from that live ACP session using the same summary turn as TTL and `/reset`, persist it as that row's `sessions.summary` (overwriting any previous value when a non-empty summary is obtained), and only then close the session. The summary turn SHALL instruct the agent to produce only the summary text and SHALL NOT be forwarded to the user as a normal chat reply. When no live in-memory session exists for that key, the system SHALL NOT perform a summary turn as part of this requirement.

#### Scenario: Topic agent switch summarizes before close

- **WHEN** a live topic session exists for `(chat, topic-1)`
- **AND** the user sends a successful `/agent` command in that topic
- **THEN** telebrain prompts that live session for a continuation summary before closing it
- **AND** a non-empty summary result is stored in `sessions.summary` for that key
- **AND** the user does not receive a separate Telegram message announcing that summarization is in progress

#### Scenario: Main-chat agent switch summarizes before close

- **WHEN** a live main-chat session exists
- **AND** the user sends a successful `/agent` command in that key
- **THEN** telebrain prompts that live session for a continuation summary before closing it
- **AND** a non-empty summary result is stored in `sessions.summary` for that key

#### Scenario: No live slot skips the summary turn on agent switch

- **WHEN** a successful `/agent` command runs for a key with no live in-memory session
- **THEN** telebrain does not perform a summary turn for that key
- **AND** `sessions.summary` is left unchanged by the close path

##### Example: which close paths summarize

| key | trigger | summary turn |
| --- | --- | --- |
| `(chat, NULL)` | TTL | yes |
| `(chat, NULL)` | `/reset` | yes |
| `(chat, NULL)` | `/agent` | yes |
| `(chat, topic-1)` | TTL | no |
| `(chat, topic-1)` | `/reset` | no |
| `(chat, topic-1)` | `/agent` | yes |


<!-- @trace
source: agent-switch-summary
updated: 2026-09-15
code:
  - src/brain.rs
  - src/chat/telegram.rs
  - src/telegram_user/receive.rs
  - src/telegram_user/mod.rs
  - CLAUDE.md
  - README.md
-->

---
### Requirement: Agent-switch rebuilt sessions receive the stored summary

When `/agent` rebuilds the ACP session for a `(chat_id, thread_id)` and the corresponding `sessions` row has a non-empty `summary`, the system SHALL send that summary to the new session as its own silent `prompt` turn after project/thread system prompts if any. For a main-chat key the injection SHALL occur after briefing and long-term memory injection. The injection turn SHALL NOT be relayed to the user as a chat message. An empty or NULL `summary` SHALL skip the extra injection turn. Topic sessions opened by TTL replacement or `/reset` SHALL NOT gain summary injection from this requirement.

#### Scenario: Topic switch injects summary after system prompts

- **WHEN** `/agent` opens a new underlying ACP session for a topic key
- **AND** `sessions.summary` for that key is non-empty
- **THEN** after system prompts, telebrain prompts the new session with that summary text
- **AND** that injection turn is not relayed to the user as a chat message
- **AND** briefing and long-term memory injection are not sent for that topic key

#### Scenario: Main-chat switch injects summary after briefing and memories

- **WHEN** `/agent` opens a new underlying ACP session for a main-chat key
- **AND** `sessions.summary` for that key is non-empty
- **THEN** after system prompts, briefing, and long-term memory injection, telebrain prompts the new session with that summary text

#### Scenario: Empty summary skips injection on agent switch

- **WHEN** `/agent` opens a new underlying ACP session
- **AND** `sessions.summary` is NULL or empty
- **THEN** telebrain does not send an extra summary injection turn

<!-- @trace
source: agent-switch-summary
updated: 2026-09-15
code:
  - src/brain.rs
  - src/chat/telegram.rs
  - src/telegram_user/receive.rs
  - src/telegram_user/mod.rs
  - CLAUDE.md
  - README.md
-->