# go-project-system-prompt Specification

## Purpose

Requires the Go reimplementation's projects, `/project`, `/system` and two-layer system prompts to behave like the Rust implementation, as verified by the fourth contract test batch.

## Requirements

### Requirement: Project API parity

The Go implementation SHALL store projects with the same fields as the Rust implementation except the removed `system_prompt`, SHALL serve `/api/projects` with the same paths, JSON shape without `system_prompt`, and status codes, and SHALL publish the corresponding event topic after a project write commits.

#### Scenario: Projects are listed

- **WHEN** a contract test configures enabled projects and calls `GET /api/projects` on the Go executable
- **THEN** the response lists the projects without a `system_prompt` field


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
### Requirement: Project switch and system prompt command parity

The Go implementation SHALL handle `/system` for the configured admin with the same parsing, replies and session effects as the Rust implementation: setting a thread system prompt SHALL send it to the live session immediately, and a freshly created or rebuilt session SHALL receive the thread system prompt layer. `/project switch` and the project default system prompt commands SHALL NOT exist; a message using them SHALL get the unknown-command reply.

#### Scenario: System prompt contract tests

- **WHEN** `Test_System_SetOverwriteClearAndSend` runs against the Go executable
- **THEN** it passes

#### Scenario: Removed project commands

- **WHEN** the admin sends `/project switch crm`
- **THEN** the reply is the unknown-command reply and no session changes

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