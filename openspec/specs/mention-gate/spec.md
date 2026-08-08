# mention-gate Specification

## Purpose

TBD - created by archiving change 'mention-gate-thread-consistency'. Update Purpose after archive.

## Rust 對應

行為契約已在 Rust 版 1:1 複製：`src/chat/telegram.rs`（`is_mentioned`／
`strip_leading_mention`）、`src/main.rs`（`route` 裡 mention gate 對一般對話與已知
thread 一致套用，不因 session 是否存在而有差別）。

## Requirements

### Requirement: require_mention applies uniformly regardless of whether the thread already has a known session

For a non-command inbound message in a group chat whose `require_mention_for(chat_id)` is `true`, the system SHALL require the message to mention the bot before forwarding it to the brain, regardless of whether the message's `(chat_id, thread_id)` already has a known session (in-memory or persisted) and regardless of whether that thread was opened by `/task` or created manually. When the message does not mention the bot, the system SHALL discard it silently (no reply) and SHALL emit a debug log, without invoking `Brain.handle()` or any thread-routing dispatch.

#### Scenario: A thread with an existing session still requires mention

- **WHEN** `require_mention_for(chat_id)` is `true`, and a non-admin-command message arrives in a `(chat_id, thread_id)` that already has a known session, and the message does not mention the bot
- **THEN** the message is discarded silently
- **AND** `Brain.handle()` is not invoked for that message

#### Scenario: A /task-opened topic still requires mention

- **WHEN** `require_mention_for(chat_id)` is `true`, and a message arrives inside a topic that was opened by `/task`, and the message does not mention the bot
- **THEN** the message is discarded silently, the same as any other thread in that chat

#### Scenario: Mentioning the bot still reaches an existing session

- **WHEN** `require_mention_for(chat_id)` is `true`, and a message that mentions the bot arrives in a `(chat_id, thread_id)` that already has a known session
- **THEN** the message is forwarded to that session as before this requirement

#### Scenario: require_mention disabled is unaffected

- **WHEN** `require_mention_for(chat_id)` is `false` (or unset) for a chat
- **THEN** messages in any thread of that chat, mentioned or not, are forwarded exactly as before this requirement

#### Scenario: Commands are never subject to the mention gate

- **WHEN** a message looks like a slash command (regardless of mention)
- **THEN** the mention gate does not apply to it; command handling proceeds under its own existing rules

<!-- @trace
source: mention-gate-thread-consistency
updated: 2026-08-07
code:
  - uv.lock
  - src/telebrain/chat/telegram.py
  - src/telebrain/scheduler.py
  - src/telebrain/__main__.py
tests:
  - tests/test_scheduler.py
  - tests/test_main.py
  - tests/test_mention.py
-->