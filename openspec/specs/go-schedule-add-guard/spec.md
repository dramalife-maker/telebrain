# go-schedule-add-guard Specification

## Purpose

Requires the Go reimplementation to apply the chat allow-list when the brain creates a schedule through MCP, as the console does.

## Requirements

### Requirement: Brain-created schedules respect the allow-list

When the brain calls `schedule_add`, the Go implementation SHALL apply the same allow-list check as console schedule creation, SHALL reject a target chat or thread that is not allowed with the same error, and SHALL NOT store the schedule.

#### Scenario: Brain creates a schedule for a disallowed chat

- **WHEN** the brain calls `schedule_add` with a `chat_id` that is not in the allow-list
- **THEN** the call fails with the allow-list error and no schedule is stored

#### Scenario: Brain creates a schedule for the home chat

- **WHEN** the brain calls `schedule_add` for the configured home chat
- **THEN** the schedule is stored
