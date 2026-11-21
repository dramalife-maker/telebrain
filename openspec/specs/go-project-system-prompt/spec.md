# go-project-system-prompt Specification

## Purpose

Requires the Go reimplementation's projects, `/project`, `/system` and two-layer system prompts to behave like the Rust implementation, as verified by the fourth contract test batch.

## Requirements

### Requirement: Project API parity

The Go implementation SHALL store projects with the same fields as the Rust implementation, SHALL serve `/api/projects` with the same paths, JSON shape and status codes, and SHALL publish the corresponding event topic after a project write commits.

#### Scenario: Projects are listed

- **WHEN** a contract test configures enabled projects and calls `GET /api/projects` on the Go executable
- **THEN** the response matches the Rust implementation and `Test_ProjectSwitch_RebindsAndClears` no longer fails with 404


<!-- @trace
source: go-project-system-prompt
updated: 2026-11-21
code:
  - contract-tests/README.md
  - contract-tests/harness/schedule.go
tests:
  - contract-tests/batch5_helpers_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/schedule_data_test.go
  - contract-tests/schedule_exec_test.go
-->

---
### Requirement: Project switch and system prompt command parity

The Go implementation SHALL handle `/project switch <name>`, `/project switch none`, the project default system prompt commands and `/system` for the configured admin with the same parsing, replies and session effects as the Rust implementation: switching SHALL keep the agent, an invalid or missing name SHALL leave the session unchanged, the session SHALL use the bound project's path as its working directory, setting a thread system prompt SHALL send it to the live session immediately, and a freshly created or rebuilt session SHALL receive both the project and thread system prompt layers.

#### Scenario: Project and system prompt contract tests

- **WHEN** `Test_ProjectSwitch_RebindsAndClears`, `Test_ProjectSwitch_PreservesAgent`, `Test_ProjectSwitch_InvalidName_DoesNotMutate`, `Test_ProjectSwitch_SendsBothSystemPromptLayers`, `Test_ProjectSystem_SetClearAndReject` and `Test_System_SetOverwriteClearAndSend` run against the Go executable
- **THEN** they pass
- **AND** the fresh-session two-layer injection is covered by brain unit tests, since `Test_SystemPrompt_FreshSessionReceivesLayers` opens its topic through `/task` and is verified by `go-task-close-topics`

<!-- @trace
source: go-project-system-prompt
updated: 2026-11-21
code:
  - contract-tests/README.md
  - contract-tests/harness/schedule.go
tests:
  - contract-tests/batch5_helpers_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/schedule_data_test.go
  - contract-tests/schedule_exec_test.go
-->