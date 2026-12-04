# desktop-project-catalog Specification

## Purpose

TBD - created by archiving change 'desktop-project-crud'. Update Purpose after archive.

## Requirements

### Requirement: Desktop project catalog CRUD

The Project tool SHALL let the operator list every row in the `projects` table (including disabled rows), add a row, edit a row in place, and delete a row by id. The tool SHALL call same-origin loopback REST under `/api/projects`. Add and update SHALL reject a path that is not an existing directory. Add SHALL default `writable` to false and `enabled` to true when those fields are omitted. Delete SHALL use the same database effects as `/project remove`. When the desktop settings state has no database store (for example setup mode), the tool SHALL show an unavailable notice and project mutating requests SHALL fail without writing.

#### Scenario: List shows enabled and disabled rows

- **GIVEN** an enabled project `crm` and a disabled project `old`
- **WHEN** the Project tool loads the list
- **THEN** both rows appear with id, name, path, writable, enabled, description and aliases

#### Scenario: Add registers a read-only enabled project

- **GIVEN** directory `D:\work\demo` exists and no project is named `demo`
- **WHEN** the operator adds name `demo` and path `D:\work\demo` without setting writable
- **THEN** a projects row named `demo` exists with that resolved path
- **AND** `writable` is false
- **AND** `enabled` is true

#### Scenario: Add rejects a missing directory

- **WHEN** the operator adds a project whose path is not an existing directory
- **THEN** no projects row is written
- **AND** the API returns a client error

#### Scenario: Edit changes catalog fields including writable and enabled

- **GIVEN** a project with id `3`, name `crm`, `writable` false, and `enabled` true
- **WHEN** the operator saves name `crm-tool`, `writable` true, and `enabled` false for id `3`
- **THEN** that row's name is `crm-tool`
- **AND** `writable` is true
- **AND** `enabled` is false

#### Scenario: Delete removes the catalog row

- **GIVEN** a project named `demo`
- **WHEN** the operator deletes that row by id
- **THEN** `/project list` no longer includes `demo`

#### Scenario: Unavailable without store

- **GIVEN** the application is in setup mode without a store on the settings state
- **WHEN** the operator opens the Project tool
- **THEN** an unavailable notice is shown
- **AND** no projects row is written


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
### Requirement: Project catalog API is loopback REST

The system SHALL expose `GET`, `POST /api/projects` and `PUT`, `DELETE /api/projects/{id}` on the same loopback listener as the settings API, guarded by the same same-origin check. JSON `aliases` SHALL be an array of strings. An empty or omitted `system_prompt` SHALL store NULL. A duplicate name SHALL fail without writing. A missing id on PUT or DELETE SHALL return 404. Missing store SHALL return 503.

#### Scenario: Create then list round-trip

- **GIVEN** a running settings listener with a store and an existing directory `D:\work\demo`
- **WHEN** the client `POST /api/projects` with name `demo` and path `D:\work\demo`
- **THEN** `GET /api/projects` includes a row whose name is `demo` and whose aliases is an array

#### Scenario: Unknown id is 404

- **WHEN** the client `DELETE /api/projects/99999` and no such id exists
- **THEN** the response status is 404
- **AND** no projects row is deleted

<!-- @trace
source: desktop-project-crud
updated: 2026-08-18
code:
  - README.md
  - src/scheduler.rs
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - src/main.rs
  - src/brain.rs
  - config.example.yaml
  - src/settings/page.html
  - src/projects.rs
  - src/mcp/tools.rs
  - src/commands.rs
  - src/config.rs
-->