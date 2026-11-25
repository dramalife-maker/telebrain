# go-heartbeat-followups Specification

## Purpose

Requires the Go reimplementation's heartbeat, heartbeat checklist tools and asynchronous followups to behave like the Rust implementation, as verified by the tenth contract test batch.

## Requirements

### Requirement: Heartbeat parity

The Go implementation SHALL run the heartbeat with the same behavior as every `heartbeat` Requirement of the Rust implementation, SHALL provide `heartbeat_list`, `heartbeat_add` and `heartbeat_remove` with the default briefing guidance from `heartbeat-checklist-tools`, and SHALL expose the heartbeat test tick route under `TELEBRAIN_TEST_TICK_TRIGGERS` calling the same tick function as the background timer.

#### Scenario: Heartbeat contract tests

- **WHEN** all batch-ten `Test_Heartbeat_*` and `Test_HeartbeatTools_*` tests run against the Go executable
- **THEN** they pass, including `Test_Heartbeat_Disabled_DoesNothing`, `_MissingFile_Skips`, `_OutsideActiveHours_Skips`, `_BusySession_Skipped`, `_EqualActiveHours_Rejected` and `Test_HeartbeatTools_DefaultBriefing_MentionsTools`, whose skip outcomes come from a real triggered tick


<!-- @trace
source: go-heartbeat-followups
updated: 2026-11-23
code:
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - contract-tests/harness/instance.go
tests:
  - contract-tests/batch11_helpers_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/schedule_draft_suggest_test.go
-->

---
### Requirement: Followup parity

The Go implementation SHALL provide asynchronous followups with the same behavior as every `async-mcp-followup` Requirement of the Rust implementation, using the `followups` table, the `followup_*` MCP tools and `/api/followups`. A due followup SHALL be claimed with a conditional update before its agent starts, so that it never runs twice concurrently.

#### Scenario: Followup contract tests

- **WHEN** all batch-ten `Test_Followup_*` tests run against the Go executable
- **THEN** they pass

#### Scenario: Concurrent due claim

- **GIVEN** one due followup and two ticks running concurrently
- **WHEN** both find it due
- **THEN** only one claims it and its agent starts exactly once

<!-- @trace
source: go-heartbeat-followups
updated: 2026-11-23
code:
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - contract-tests/harness/instance.go
tests:
  - contract-tests/batch11_helpers_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/schedule_draft_suggest_test.go
-->

---
### Requirement: Heartbeat is attached before startup is announced

The heartbeat of a conversation run SHALL be attached before the startup greeting is sent. A heartbeat tick requested after the greeting SHALL be handled by the heartbeat and SHALL NOT report `heartbeat_unavailable` because attachment has not finished.

#### Scenario: Tick right after the greeting

- **GIVEN** heartbeat attachment is delayed by an injected wait during startup and the checklist file is missing
- **WHEN** a heartbeat tick is requested immediately after the greeting is sent
- **THEN** the tick reports the missing-checklist skip reason, not `heartbeat_unavailable`

<!-- @trace
source: go-heartbeat-attach-before-ready
updated: 2026-11-25
code:
  - services/supervisor/supervisor.go
tests:
  - services/supervisor/announce_test.go
  - services/supervisor/supervisor_test.go
-->