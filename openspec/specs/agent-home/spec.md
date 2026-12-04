# agent-home Specification

## Purpose

Give every agent a stable identity and a home folder that holds its own memory file and skills, and a list of projects it may access.

## Requirements

### Requirement: Agents have a stable id and a home

Every agent SHALL have a numeric id assigned when it is created that never changes and is never reused after the agent is deleted. Every agent SHALL have a home folder: the configured `home_dir` when it is set, otherwise `agents\<id>` beside the database, created when first needed. A configured `home_dir` SHALL be an absolute path to an existing folder after trimming; any other value SHALL be refused with a field error. Renaming an agent SHALL NOT change its id or home.

#### Scenario: Default home uses the id

- **GIVEN** the database is `E:\data\telebrain.db` and a new agent `test` receives id 7
- **WHEN** its home is resolved
- **THEN** the home is `E:\data\agents\7`

#### Scenario: Configured home

- **WHEN** the operator sets the home of `crm-devops` to `E:\workspace\zhaizhai\crm-tools`, an existing folder
- **THEN** its home is that folder

#### Scenario: Missing folder refused

- **WHEN** the operator sets a home that does not exist
- **THEN** the save is refused with a field error on the home

#### Scenario: Deleted id is not reused

- **GIVEN** agents with ids 1 to 7
- **WHEN** agent 7 is deleted and a new agent is created
- **THEN** the new agent receives id 8


<!-- @trace
source: 01-agent-home
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/agenthome/command/manage_skills.go
  - application/agenthome/command/save_memory.go
  - application/agenthome/dto/dto.go
  - application/agenthome/query/get_agents.go
  - application/settings/command/save_config.go
  - cmd/rdbms/migrate/files/1796306460_update_agents_home.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/agenthome/controller.go
  - controllers/agenthome/dto/dto.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/frontend.md
  - domain/agenthome/agenthome.go
  - domain/agenthome/skill.go
  - domain/settings/agent_home.go
  - domain/settings/config.go
  - domain/settings/validate.go
  - go.mod
  - routers/console.go
  - scripts/test-views.cjs
  - services/agenthome/files.go
  - services/agenthome/skills.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/actions.js
  - views/js/settings/agent-drawer.js
  - views/js/settings/agent-home.js
  - views/js/settings/agents.js
  - views/js/settings/form.js
tests:
  - application/settings/unit_test/command/agent_home_test.go
  - cmd/rdbms/migrate/agent_home_test.go
  - cmd/rdbms/migrate/providers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/agenthome/controller_test.go
  - database/repository/settings_agent_home_test.go
  - database/repository/settings_test.go
  - domain/agenthome/agenthome_test.go
  - domain/settings/agent_home_test.go
  - domain/settings/providers_test.go
-->

---
### Requirement: Agent memory file

The memory file of an agent SHALL be `.brain\MEMORY.md` inside its home. `GET /settings/api/agents/{id}/memory` SHALL return its content, or an empty text when it does not exist. `PUT /settings/api/agents/{id}/memory` SHALL write the given text, creating the `.brain` folder when needed, and SHALL refuse text larger than 64 KB. The Agent page SHALL show the memory file of the selected agent and let the operator edit and save it.

#### Scenario: Edit memory from the console

- **WHEN** the operator edits the memory of `test` on the Agent page and saves
- **THEN** `<home of test>\.brain\MEMORY.md` holds the saved text

#### Scenario: Too large

- **WHEN** the operator saves memory text of 70 KB
- **THEN** the save is refused and the file is unchanged


<!-- @trace
source: 01-agent-home
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/agenthome/command/manage_skills.go
  - application/agenthome/command/save_memory.go
  - application/agenthome/dto/dto.go
  - application/agenthome/query/get_agents.go
  - application/settings/command/save_config.go
  - cmd/rdbms/migrate/files/1796306460_update_agents_home.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/agenthome/controller.go
  - controllers/agenthome/dto/dto.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/frontend.md
  - domain/agenthome/agenthome.go
  - domain/agenthome/skill.go
  - domain/settings/agent_home.go
  - domain/settings/config.go
  - domain/settings/validate.go
  - go.mod
  - routers/console.go
  - scripts/test-views.cjs
  - services/agenthome/files.go
  - services/agenthome/skills.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/actions.js
  - views/js/settings/agent-drawer.js
  - views/js/settings/agent-home.js
  - views/js/settings/agents.js
  - views/js/settings/form.js
tests:
  - application/settings/unit_test/command/agent_home_test.go
  - cmd/rdbms/migrate/agent_home_test.go
  - cmd/rdbms/migrate/providers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/agenthome/controller_test.go
  - database/repository/settings_agent_home_test.go
  - database/repository/settings_test.go
  - domain/agenthome/agenthome_test.go
  - domain/settings/agent_home_test.go
  - domain/settings/providers_test.go
-->

---
### Requirement: Agent accessible projects

Every agent SHALL have a list of accessible projects, edited on the Agent page as checkboxes of the enabled projects and saved with the settings. Deleting an agent or a project SHALL remove its entries from the list. When the database is upgraded, every pair of a session's agent and bound project SHALL be added to that agent's list, using the configured brain agent for sessions without an agent.

#### Scenario: Select projects

- **WHEN** the operator checks `crm` and `telebrain` for `crm-devops` and saves
- **THEN** the accessible projects of `crm-devops` are `crm` and `telebrain`

#### Scenario: Upgrade keeps topic projects reachable

- **GIVEN** a topic session of agent `claude-code` bound to project `crm` before the upgrade
- **WHEN** the database is upgraded
- **THEN** `crm` is an accessible project of `claude-code`


<!-- @trace
source: 01-agent-home
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/agenthome/command/manage_skills.go
  - application/agenthome/command/save_memory.go
  - application/agenthome/dto/dto.go
  - application/agenthome/query/get_agents.go
  - application/settings/command/save_config.go
  - cmd/rdbms/migrate/files/1796306460_update_agents_home.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/agenthome/controller.go
  - controllers/agenthome/dto/dto.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/frontend.md
  - domain/agenthome/agenthome.go
  - domain/agenthome/skill.go
  - domain/settings/agent_home.go
  - domain/settings/config.go
  - domain/settings/validate.go
  - go.mod
  - routers/console.go
  - scripts/test-views.cjs
  - services/agenthome/files.go
  - services/agenthome/skills.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/actions.js
  - views/js/settings/agent-drawer.js
  - views/js/settings/agent-home.js
  - views/js/settings/agents.js
  - views/js/settings/form.js
tests:
  - application/settings/unit_test/command/agent_home_test.go
  - cmd/rdbms/migrate/agent_home_test.go
  - cmd/rdbms/migrate/providers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/agenthome/controller_test.go
  - database/repository/settings_agent_home_test.go
  - database/repository/settings_test.go
  - domain/agenthome/agenthome_test.go
  - domain/settings/agent_home_test.go
  - domain/settings/providers_test.go
-->

---
### Requirement: Agent home skills can be managed

`GET /settings/api/agents/{id}/skills` SHALL list the skills in the home of the agent: every `.claude\skills\<folder>\SKILL.md` and `.agents\skills\<folder>\SKILL.md`, with the folder, the name and description from its frontmatter (the folder name when the frontmatter cannot be read) and the file path. Skills outside the home, such as user-level skills, SHALL NOT be listed. The console SHALL be able to read one skill file, create a skill, save a skill and delete a skill through the settings API. A new skill SHALL be created under `.agents\skills\` for agents of a codex provider and under `.claude\skills\` otherwise. Saving SHALL write `SKILL.md` with a frontmatter holding the name and description followed by the body. A skill name SHALL be 1 to 64 characters of lowercase letters, digits and hyphens and SHALL become the folder name; a name already used in that skills folder SHALL be refused. A skill file larger than 64 KB SHALL be refused. Deleting SHALL remove the skill folder only after the console confirmation. Every path SHALL stay inside the skills folders of the home.

#### Scenario: Project skill listed

- **GIVEN** the home of `crm-devops` contains `.claude\skills\crm-update\SKILL.md` named `crm-update`
- **WHEN** the operator opens `crm-devops` on the Agent page
- **THEN** the skill list shows `crm-update`

#### Scenario: Create a skill

- **WHEN** the operator adds the skill `crm-report` with a description and body to `crm-devops`, a claude-code agent
- **THEN** `<home>\.claude\skills\crm-report\SKILL.md` exists with that name, description and body

#### Scenario: Invalid name refused

- **WHEN** the operator saves a skill named `../x` or `CRM Report`
- **THEN** the save is refused and no file is written

#### Scenario: Delete a skill

- **WHEN** the operator deletes `crm-rollback` and confirms
- **THEN** its folder is removed from the home


<!-- @trace
source: 01-agent-home
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/agenthome/command/manage_skills.go
  - application/agenthome/command/save_memory.go
  - application/agenthome/dto/dto.go
  - application/agenthome/query/get_agents.go
  - application/settings/command/save_config.go
  - cmd/rdbms/migrate/files/1796306460_update_agents_home.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/agenthome/controller.go
  - controllers/agenthome/dto/dto.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/frontend.md
  - domain/agenthome/agenthome.go
  - domain/agenthome/skill.go
  - domain/settings/agent_home.go
  - domain/settings/config.go
  - domain/settings/validate.go
  - go.mod
  - routers/console.go
  - scripts/test-views.cjs
  - services/agenthome/files.go
  - services/agenthome/skills.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/actions.js
  - views/js/settings/agent-drawer.js
  - views/js/settings/agent-home.js
  - views/js/settings/agents.js
  - views/js/settings/form.js
tests:
  - application/settings/unit_test/command/agent_home_test.go
  - cmd/rdbms/migrate/agent_home_test.go
  - cmd/rdbms/migrate/providers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/agenthome/controller_test.go
  - database/repository/settings_agent_home_test.go
  - database/repository/settings_test.go
  - domain/agenthome/agenthome_test.go
  - domain/settings/agent_home_test.go
  - domain/settings/providers_test.go
-->

---
### Requirement: Agent page layout

The Agent page SHALL show the agents in a list on the left, each with an enabled indicator, the name and its good-at text, and the agent in use by the assistant marked. The detail of the selected agent SHALL be grouped into the sections 身分 (name, good-at), 模型 (AI Provider, model, effort), 工作環境 (home, gitignore warning, accessible projects), 記憶 (one row for `MEMORY.md` with a short preview and its size) and Skill (one row per skill with name and description, and a `＋ 新增 skill` button). Selecting the memory row or a skill row, or adding a skill, SHALL open a drawer from the right that shows the file path, editable name and description for a skill, the file content editor, the size and an unsaved indicator, and the actions 儲存 and 還原, plus 刪除 skill for a skill. Closing the drawer with unsaved changes SHALL ask for confirmation.

#### Scenario: Open a skill in the drawer

- **WHEN** the operator selects `crm-update` on the Agent page
- **THEN** a drawer opens on the right showing `crm-update`, its description and the content of its `SKILL.md`

#### Scenario: Unsaved changes on close

- **GIVEN** the operator edited the memory in the drawer without saving
- **WHEN** the operator closes the drawer
- **THEN** the console asks to discard the changes before closing


<!-- @trace
source: 01-agent-home
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/agenthome/command/manage_skills.go
  - application/agenthome/command/save_memory.go
  - application/agenthome/dto/dto.go
  - application/agenthome/query/get_agents.go
  - application/settings/command/save_config.go
  - cmd/rdbms/migrate/files/1796306460_update_agents_home.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/agenthome/controller.go
  - controllers/agenthome/dto/dto.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/frontend.md
  - domain/agenthome/agenthome.go
  - domain/agenthome/skill.go
  - domain/settings/agent_home.go
  - domain/settings/config.go
  - domain/settings/validate.go
  - go.mod
  - routers/console.go
  - scripts/test-views.cjs
  - services/agenthome/files.go
  - services/agenthome/skills.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/actions.js
  - views/js/settings/agent-drawer.js
  - views/js/settings/agent-home.js
  - views/js/settings/agents.js
  - views/js/settings/form.js
tests:
  - application/settings/unit_test/command/agent_home_test.go
  - cmd/rdbms/migrate/agent_home_test.go
  - cmd/rdbms/migrate/providers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/agenthome/controller_test.go
  - database/repository/settings_agent_home_test.go
  - database/repository/settings_test.go
  - domain/agenthome/agenthome_test.go
  - domain/settings/agent_home_test.go
  - domain/settings/providers_test.go
-->

---
### Requirement: Agent page warns about an unignored memory folder

When the home of an agent is inside a git working tree and git reports that `.brain/MEMORY.md` is not ignored, the Agent page SHALL show `建議在 .gitignore 加上 .brain/` for that agent. When git is not available or the home is not a working tree, no warning SHALL be shown. Telebrain SHALL NOT modify any `.gitignore` of a home.

#### Scenario: Git home without ignore

- **GIVEN** the home of `crm-devops` is a git working tree that does not ignore `.brain/`
- **WHEN** the operator opens `crm-devops`
- **THEN** the page shows the warning and no file of the home is changed

<!-- @trace
source: 01-agent-home
updated: 2026-12-04
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/agenthome/command/manage_skills.go
  - application/agenthome/command/save_memory.go
  - application/agenthome/dto/dto.go
  - application/agenthome/query/get_agents.go
  - application/settings/command/save_config.go
  - cmd/rdbms/migrate/files/1796306460_update_agents_home.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/agenthome/controller.go
  - controllers/agenthome/dto/dto.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/frontend.md
  - domain/agenthome/agenthome.go
  - domain/agenthome/skill.go
  - domain/settings/agent_home.go
  - domain/settings/config.go
  - domain/settings/validate.go
  - go.mod
  - routers/console.go
  - scripts/test-views.cjs
  - services/agenthome/files.go
  - services/agenthome/skills.go
  - views/css/pages.css
  - views/index.html
  - views/js/settings/actions.js
  - views/js/settings/agent-drawer.js
  - views/js/settings/agent-home.js
  - views/js/settings/agents.js
  - views/js/settings/form.js
tests:
  - application/settings/unit_test/command/agent_home_test.go
  - cmd/rdbms/migrate/agent_home_test.go
  - cmd/rdbms/migrate/providers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/agenthome/controller_test.go
  - database/repository/settings_agent_home_test.go
  - database/repository/settings_test.go
  - domain/agenthome/agenthome_test.go
  - domain/settings/agent_home_test.go
  - domain/settings/providers_test.go
-->