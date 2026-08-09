# group-id-preflight Specification

## Purpose

TBD - created by archiving change 'relax-group-preflight'. Update Purpose after archive.

## Requirements

### Requirement: Non-forum group_id passes startup preflight with a warning

When telebrain runs startup preflight against `chat.group_id` and that chat is not a Telegram forum, the system SHALL treat preflight as successful and SHALL NOT abort process startup for that reason. When the chat is a **private** chat and `getMe.has_topics_enabled` is true, the system SHALL NOT emit the Topics-unavailable warning that claims task topics cannot be opened; it MAY log that private-chat topics are available. When the chat is otherwise non-forum (including private chat with `has_topics_enabled` false, or a non-forum group/supergroup), the system SHALL emit a warning that task topics cannot be opened there. The system SHALL NOT require administrator or manage-topics rights for non-forum chats during this preflight.

#### Scenario: Private chat with topics mode skips cannot-open warning

- **GIVEN** `group_id` is a private chat and `has_topics_enabled` is true
- **WHEN** startup preflight runs
- **THEN** preflight returns success
- **AND** the log does not claim that task topics cannot be opened in that chat

#### Scenario: Private chat without topics mode still warns

- **GIVEN** `group_id` is a private chat and `has_topics_enabled` is false or absent
- **WHEN** startup preflight runs
- **THEN** preflight returns success
- **AND** a warning is logged that task topics cannot be opened in that chat

#### Scenario: Non-forum group without Topics allows startup

- **WHEN** startup preflight runs for a non-forum group/supergroup `group_id`
- **THEN** preflight returns success with Topics-unavailable warning semantics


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
### Requirement: Forum group_id still requires admin manage-topics rights

When startup preflight runs against a forum `group_id` (Topics enabled), the system SHALL fail preflight (and abort startup) unless the bot is an administrator (or owner) with permission to manage topics. On success it SHALL log that the group check passed for opening topics.

#### Scenario: Forum without manage topics fails startup

- **WHEN** `group_id` is a forum and the bot lacks manage-topics rights
- **THEN** preflight returns an error
- **AND** telebrain does not reach brain-ready startup success for that run

#### Scenario: Forum with full rights passes

- **WHEN** `group_id` is a forum and the bot is admin/owner with manage-topics
- **THEN** preflight returns success
- **AND** a log indicates the group can open topics

<!-- @trace
source: relax-group-preflight
updated: 2026-08-09
code:
  - config.example.yaml
  - src/chat/telegram.rs
  - README.md
-->