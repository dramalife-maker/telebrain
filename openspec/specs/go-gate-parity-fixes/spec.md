# go-gate-parity-fixes Specification

## Purpose

Requires the Go reimplementation's tool gate audit logging, `/task` prompt text and API error responses to match the Rust implementation.

## Requirements

### Requirement: Denied tool requests are audited

When the tool gate of a session without a project denies a permission request, the Go implementation SHALL record an audit log entry with the same fields as the Rust implementation, as it already does for project-scoped denials.

#### Scenario: Non-project denial is audited

- **GIVEN** a session without a project
- **WHEN** the agent requests a non-whitelisted action that the gate denies
- **THEN** an audit log entry is recorded

---
### Requirement: Task description is sent verbatim

The prompt that `/task` runs in the new topic's session SHALL be the same text the Rust implementation sends, without an added chat or thread prefix.

#### Scenario: Task prompt text

- **WHEN** the admin sends `/task 修登入頁的錯誤` and a topic is opened
- **THEN** the new session receives the same prompt text as the Rust implementation

---
### Requirement: Removed agents fall back on resume

When a session's recorded agent has been removed, the Go implementation SHALL open a new session on the brain's default agent, injecting the stored summary, without an error reply, because a session id from another agent cannot be resumed; when the recorded agent exists but is disabled, it SHALL reply with the same error text as the Rust implementation and SHALL NOT open a session.

#### Scenario: Removed agent

- **GIVEN** a stored session whose agent `a2` is then removed from the settings
- **WHEN** a message arrives for that session
- **THEN** a new session is opened on the default agent with the stored summary injected, and no error is replied

---
### Requirement: API errors do not expose internal error text

HTTP API error responses SHALL NOT include internal error text such as database or driver messages; they SHALL return the same messages as the Rust implementation, and the internal error SHALL be written to the log.

#### Scenario: Database error on a memory request

- **GIVEN** the memory repository returns an internal error
- **WHEN** a client calls a `/api/memories` route
- **THEN** the response body does not contain the internal error text and the error is logged
