# go-draft-suggest-kiro Specification

## Purpose

Requires the Go reimplementation's schedule drafts, AI-suggested connector settings and Kiro brain support to behave like the Rust implementation, as verified by the eleventh contract test batch.

## Requirements

### Requirement: Schedule draft and connector suggestion parity

The Go implementation SHALL serve `/api/schedules/draft` and `/api/todo-connectors/suggest` with the same request and response shapes, status codes and texts as the Rust implementation: a draft SHALL NOT store a schedule and a concurrent draft request SHALL be rejected as a conflict; a suggestion SHALL read the external server's tool list, run an isolated agent session with no MCP servers that denies every permission, validate the suggested tool names, templates and parameters, and SHALL only run on a backend that declares permission gate enforcement.

#### Scenario: Draft and suggestion contract tests

- **WHEN** `Test_ScheduleDraft_FromSentence`, `Test_ScheduleDraft_ConflictWhileRunning` and `Test_TodoConnector_Suggest` run against the Go executable
- **THEN** they pass

---
