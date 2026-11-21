# go-schedule-chat-guard Specification

## Purpose

Requires the Go reimplementation to apply the chat allow-list when a schedule's target chat is changed, as it does when a schedule is created.

## Requirements

### Requirement: Chat replies deliver files

When an agent reply in an ordinary conversation includes files, the Go implementation SHALL send each file to the chat and thread through the Telegram file sending path, with the same order, captions and failure handling as the Rust implementation, instead of replacing the files with a text notice.

#### Scenario: Reply with a file

- **GIVEN** an agent reply in a conversation that includes one file
- **WHEN** the reply is delivered
- **THEN** the fake Bot API receives a document upload for that file in the same chat and thread

---
### Requirement: Schedule target changes respect the allow-list

When a schedule's `chat_id` or `message_thread_id` is changed through `PUT /api/schedules/{id}` or the `schedule_edit` MCP tool, the Go implementation SHALL apply the same allow-list check as schedule creation, SHALL reject a target that is not allowed with the same error as creation, and SHALL NOT write any change for that request.

#### Scenario: Edit to a disallowed chat is rejected

- **GIVEN** a schedule targeting an allowed chat
- **WHEN** `schedule_edit` changes its `chat_id` to a chat that is not in the allow-list
- **THEN** the call fails with the creation allow-list error and the schedule is unchanged

#### Scenario: Edit to an allowed chat succeeds

- **WHEN** `PUT /api/schedules/{id}` changes the `chat_id` to another allowed chat
- **THEN** the schedule is updated
