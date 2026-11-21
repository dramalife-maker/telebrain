# go-task-close-topics Specification

## Purpose

Requires the Go reimplementation's `/task`, `/close` and forum topic operations to behave like the Rust implementation, as verified by the fourth contract test batch.

## Requirements

### Requirement: Task command parity

The Go implementation SHALL handle `/task` for the configured admin as the Rust implementation does: ask the agent to extract a matching enabled project and a condensed title, fall back to the existing behavior when extraction fails or matches nothing, create a forum topic with that title, open the new topic's session with the matched project's path as working directory and persist the project, run the original description in that session, and honor `--agent` by selecting that enabled agent or, for an invalid or disabled name, reply with the Rust rejection text without creating a topic.

#### Scenario: Task contract tests

- **WHEN** `Test_Task_ExtractsProject_OpensWithCwd_AndRuns`, `Test_Task_ExtractionFallback`, `Test_Task_AgentFlag_SelectsBackend`, `Test_Task_InvalidAgent_DoesNotOpenTopic` and `Test_SystemPrompt_FreshSessionReceivesLayers` run against the Go executable
- **THEN** they pass


<!-- @trace
source: go-task-close-topics
updated: 2026-11-21
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/audit.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/state.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch6_helpers_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/permission_gate_test.go
  - contract-tests/project_catalog_test.go
  - contract-tests/resume_rederive_test.go
-->

---
### Requirement: Project writable gate parity

For a session bound to a project, the Go implementation SHALL decide permission requests that are not in the MCP allowed-titles whitelist with the same rules as the Rust `permissions` module and `task-project-routing` "Non-whitelisted actions on a project-scoped thread are gated by the project's writable flag": on a read-only project a write action SHALL be denied and recorded in the audit log, read and execute actions SHALL be allowed; on a writable project write and execute SHALL be allowed; whitelisted MCP titles SHALL be allowed regardless of the flag. A session with no project SHALL keep its current permission behavior. The gate SHALL apply to every session opened with a project, including `/task`, `/project switch` and resumed sessions.

#### Scenario: Write on a read-only project is denied

- **GIVEN** a session bound to a project with `writable` false
- **WHEN** the agent requests a write action that is not whitelisted
- **THEN** the request is denied and an audit log entry is recorded

#### Scenario: Execute on a read-only project is allowed

- **GIVEN** a session bound to a project with `writable` false
- **WHEN** the agent requests an execute action that is not whitelisted
- **THEN** the request is allowed


<!-- @trace
source: go-task-close-topics
updated: 2026-11-21
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/audit.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/state.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch6_helpers_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/permission_gate_test.go
  - contract-tests/project_catalog_test.go
  - contract-tests/resume_rederive_test.go
-->

---
### Requirement: Close command parity

The Go implementation SHALL handle `/close` for the configured admin as the Rust implementation does: delete the forum topic in a private chat or close it in a forum chat, refuse General and the home thread with the Rust reply, cancel a busy turn before closing, delete the persisted session so a later message opens a fresh session.

#### Scenario: Close contract tests

- **WHEN** `Test_Close_PrivateChat_DeletesForumTopic`, `Test_Close_ForumChat_ClosesForumTopic`, `Test_Close_LaterMessage_OpensFreshSession`, `Test_Close_RefusesGeneralAndHome` and `Test_Close_BusyTopic_CancelsThenCloses` run against the Go executable
- **THEN** they pass

<!-- @trace
source: go-task-close-topics
updated: 2026-11-21
code:
  - contract-tests/README.md
  - contract-tests/cmd/fakeagent/main.go
  - contract-tests/harness/audit.go
  - contract-tests/harness/fakeagent.go
  - contract-tests/harness/state.go
  - contract-tests/internal/agentscript/script.go
tests:
  - contract-tests/batch6_helpers_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/permission_gate_test.go
  - contract-tests/project_catalog_test.go
  - contract-tests/resume_rederive_test.go
-->