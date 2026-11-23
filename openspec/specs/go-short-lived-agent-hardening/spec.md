# go-short-lived-agent-hardening Specification

## Purpose

Restricts what short-lived scheduled and followup agents in the Go reimplementation can do through MCP tools, so that they cannot target arbitrary chats, complete other followups or persistently rewrite heartbeat and followup state.

## Requirements

### Requirement: Followups respect the chat allow-list

`followup_add` SHALL apply the same chat allow-list check as schedule creation and SHALL reject a target chat or thread that is not allowed without storing the followup.

#### Scenario: Followup to a disallowed chat

- **WHEN** an agent calls `followup_add` with a chat that is not in the allow-list
- **THEN** the call fails with the allow-list error and no followup is stored

---
### Requirement: Followup completion is bound to the running followup

Each short-lived followup run SHALL receive a run token, and `followup_complete` SHALL succeed only when called with the token of the followup currently running in that session. The completion summary forwarded to the resident brain SHALL be marked as untrusted content and pass through the shared untrusted-field sanitizer.

#### Scenario: Completing another followup

- **GIVEN** followup A is running and followup B is waiting
- **WHEN** A's session calls `followup_complete` for B
- **THEN** the call is rejected and B stays active

---
### Requirement: Short-lived agents get a minimal tool set

Short-lived scheduled and followup agent sessions SHALL only be offered `send_message`, `followup_complete` (followup runs only) and read-only tools; heartbeat checklist tools, `followup_add`, `followup_cancel` and schedule-writing tools SHALL NOT be offered to them. The resident brain's tools SHALL be unchanged.

#### Scenario: Scheduled agent tries to edit the heartbeat checklist

- **WHEN** a scheduled agent session lists or calls `heartbeat_add`
- **THEN** the tool is not offered and a direct call is rejected
