# agent-session-home Specification

## Purpose

Conversation sessions run in the home of their agent, see the projects that agent may access, and are gated by that home and those projects.

## Requirements

### Requirement: Conversation sessions run in the agent home

Every session of the brain conversation, of a topic and of an advice discussion SHALL use the home of its agent as its working directory, as resolved by `agent-home`. The database-side `.brain` folder SHALL remain telebrain's data folder and SHALL NOT be the working directory of any session. Isolated one-shot turns SHALL keep their temporary working directories.

#### Scenario: Default home

- **GIVEN** agent `test` with id `7` and no custom home, and the database beside `E:\data\telebrain.db`
- **WHEN** a new brain session opens with agent `test`
- **THEN** its working directory is `E:\data\agents\7`

#### Scenario: Custom home

- **GIVEN** agent `crm-devops` whose home is `E:\workspace\zhaizhai\crm-tools`
- **WHEN** a topic session opens with agent `crm-devops`
- **THEN** its working directory is `E:\workspace\zhaizhai\crm-tools`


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
### Requirement: New sessions are told their projects and memory file

When a new underlying session is created, the system SHALL send one silent prompt that lists every enabled project the agent may access with its name, absolute path, `可寫` or `唯讀` and description, or states that no project is accessible, and that names the memory file `<home>\.brain\MEMORY.md` and states that the agent may read and update it. A resumed session SHALL NOT receive it again. The briefing, memories and summary rules SHALL stay unchanged.

#### Scenario: Two projects listed

- **GIVEN** agent `test` may access writable project `crm` and read-only project `docs`
- **WHEN** a new session opens with agent `test`
- **THEN** one silent prompt lists `crm` as `可寫` and `docs` as `唯讀` with their paths, and names the memory file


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
### Requirement: Permissions follow the home and the accessible projects

The permission gate of a conversation session SHALL allow file-editing tool requests only when every target path lies inside the agent home or inside an accessible enabled writable project, and SHALL refuse other file-editing requests with an audit entry. Paths SHALL be compared after normalization and link resolution. Every other request, including reads, shell execution, MCP tools, `Skill` and `ToolSearch`, SHALL be allowed, because conversation turns come from the owner; `AskUserQuestion`, `EnterPlanMode` and `ExitPlanMode` SHALL be refused, because a turn has no interactive prompt to answer them. Shell commands carry no path information, so a read-only project only blocks file-editing tools. For Claude ACP the session SHALL be opened with `_meta` `permissions.ask` `["*"]` so that the gate sees every tool; agents that cannot ask before every tool (codex, cursor, agy) SHALL be opened as before, and for them a read-only project is a label only.

#### Scenario: Write to a read-only project is refused

- **GIVEN** agent `test` may access read-only project `docs`
- **WHEN** its session asks to edit a file in `docs`
- **THEN** the request is refused and an audit entry is written

#### Scenario: Memory file is writable

- **WHEN** a session of agent `test` asks to edit `<home>\.brain\MEMORY.md`
- **THEN** the request is allowed

#### Scenario: Link escape is refused

- **GIVEN** a link inside the home that points outside the home and every accessible project
- **WHEN** the session asks to write through that link
- **THEN** the request is refused with an audit entry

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