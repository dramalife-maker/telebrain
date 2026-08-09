# private-chat-task-topics Specification

## Purpose

TBD - created by archiving change 'private-chat-task-topics'. Update Purpose after archive.

## Requirements

### Requirement: Private chat with bot topics mode can open /task topics

When the bot has private-chat forum topic mode enabled (`getMe.has_topics_enabled` is true) and an allowed user issues `/task` inside a private chat with the bot, the system SHALL create a new topic in that same private chat via the same `open_thread` / `createForumTopic` path used for forum groups, register a session for the new `(chat_id, thread_id)`, and proceed with the existing `/task` execution flow. The system SHALL NOT require the private chat to report as a Telegram forum (`is_forum`) for this to succeed.

#### Scenario: /task in DM creates a topic when has_topics_enabled

- **GIVEN** the bot reports `has_topics_enabled = true`
- **WHEN** an allowed user sends `/task do the thing` in a private chat with the bot
- **THEN** telebrain creates a forum topic in that private chat
- **AND** opens a session for that topic key
- **AND** replies with a confirmation that includes the new thread id

##### Example: spike-backed capability

| probe | result |
| --- | --- |
| getMe.has_topics_enabled | true |
| createForumTopic(private chat_id) | success |
| sendMessage(message_thread_id) | success |


<!-- @trace
source: private-chat-task-topics
updated: 2026-08-09
code:
  - README.md
  - src/main.rs
  - src/chat/telegram.rs
  - src/brain.rs
  - scripts/spike_private_chat_topics.ps1
  - config.example.yaml
  - src/commands.rs
-->

---
### Requirement: Operator-facing /task copy is chat-neutral

User-visible `/task` usage text and success confirmations SHALL describe the current chat neutrally (not exclusively as a group). Documentation SHALL state that private-chat `/task` requires BotFather private forum topic mode, and SHALL point operators at `scripts/spike_private_chat_topics.ps1` for manual verification.

#### Scenario: Usage text does not say group-only

- **WHEN** a user triggers `/task` usage help
- **THEN** the text does not claim the command can only be used in a group

<!-- @trace
source: private-chat-task-topics
updated: 2026-08-09
code:
  - README.md
  - src/main.rs
  - src/chat/telegram.rs
  - src/brain.rs
  - scripts/spike_private_chat_topics.ps1
  - config.example.yaml
  - src/commands.rs
-->