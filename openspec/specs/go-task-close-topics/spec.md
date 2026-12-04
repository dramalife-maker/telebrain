# go-task-close-topics Specification

## Purpose

Requires the Go reimplementation's `/task`, `/close` and forum topic operations to behave like the Rust implementation, as verified by the fourth contract test batch.

## Requirements

### Requirement: Project writable gate parity

The Go implementation SHALL decide permission requests of conversation sessions as defined in `agent-session-home` "Permissions follow the home and the accessible projects": a file-editing request whose target lies in a read-only accessible project or outside the home and every writable accessible project SHALL be denied and recorded in the audit log; file-editing inside a writable accessible project SHALL be allowed; reads, shell execution, MCP tools, `Skill` and `ToolSearch` SHALL be allowed. The gate SHALL apply to every conversation session, including resumed sessions.

#### Scenario: Write on a read-only project is denied

- **GIVEN** the session's agent may access a project with `writable` false
- **WHEN** the agent requests a file edit inside that project
- **THEN** the request is denied and an audit log entry is recorded

#### Scenario: Execute on a writable project is allowed

- **GIVEN** the session's agent may access a project with `writable` true
- **WHEN** the agent requests a shell command or a file edit inside that project
- **THEN** the request is allowed


<!-- @trace
source: 02-agent-session-home
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - PRODUCT.md
  - README.md
  - cmd/rdbms/migrate/files/1796312000_drop_project_binding.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/wire_gen.go
  - database/repository/project.go
  - database/repository/session.go
  - domain/agent/agent.go
  - domain/chat/preflight.go
  - domain/command/command.go
  - domain/command/usage.txt
  - domain/session/session.go
  - domain/settings/default_briefing.txt
  - scripts/test-views.cjs
  - services/agent/acp/ask.go
  - services/agent/acp/backend.go
  - services/brain/access.go
  - services/brain/advice.go
  - services/brain/brain.go
  - services/brain/gate.go
  - services/brain/home.go
  - services/brain/topic.go
  - services/conversation/commands.go
  - services/conversation/service.go
  - views/index.html
  - views/js/data/nav.js
  - views/js/data/projects.js
  - views/js/data/sessions.js
tests:
  - cmd/rdbms/migrate/drop_project_binding_test.go
  - cmd/rdbms/migrate/providers_test.go
  - contract-tests/batch6_helpers_test.go
  - contract-tests/permission_gate_test.go
  - services/agent/acp/ask_internal_test.go
  - services/brain/access_note_test.go
  - services/brain/advice_test.go
  - services/brain/attachment_test.go
  - services/brain/brain_test.go
  - services/brain/home_gate_test.go
  - services/brain/home_test.go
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