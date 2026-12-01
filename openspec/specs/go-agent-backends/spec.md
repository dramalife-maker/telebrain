# go-agent-backends Specification

## Purpose

Defines how the Go implementation selects and runs agent CLIs that speak ACP: a registry that maps a configured profile name to a backend, the per-agent behavior of the claude-code, cursor and agy profiles, the default launch commands, and how agent processes are terminated. It exists so a new agent is added by adding one file and one registry entry, without branching on the agent name anywhere else.

## Requirements

### Requirement: Agent backends are resolved through a registry

The Go implementation SHALL resolve the backend of a configured agent by looking up its profile name in a registry that lists every supported profile explicitly, and SHALL NOT register profiles through package initialization side effects. The resolver SHALL use only the registry entry to build the backend, SHALL fall back to the profile's default command and arguments when the agent config leaves them empty, and SHALL fail with a message naming the profile when it has no registry entry.

#### Scenario: Supported profiles resolve to a backend

- **GIVEN** enabled agents with profiles `claude-code`, `cursor` and `agy`
- **WHEN** the resolver is asked for each agent by name
- **THEN** each call returns a backend and the model and effort of that agent's config

#### Scenario: Unregistered profile is reported

- **GIVEN** an enabled agent whose profile has no registry entry
- **WHEN** the resolver is asked for that agent
- **THEN** it returns an error that names the profile and says it is not supported yet

#### Scenario: Empty command and arguments use the profile defaults

- **GIVEN** an enabled `cursor` agent with an empty command and no arguments
- **WHEN** the resolver builds its backend
- **THEN** the backend runs `agent` with the argument `acp`


<!-- @trace
source: remove-kiro
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/1796129152_remove_kiro.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - database/models/settings.go
  - docs/design/architecture.md
  - domain/modelcatalog/modelcatalog.go
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/kiro.go
  - services/agent/acp/profile.go
  - services/agent/registry.go
  - services/mcp/server.go
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/readfirst.js
tests:
  - application/modelcatalog/modelcatalog_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/mytodo_prefix_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - database/repository/model_catalog_test.go
  - database/repository/settings_providers_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/acp/kiro_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/brain/advice_test.go
  - services/events/publish_test.go
  - services/mcp/permission_titles_test.go
-->

---
### Requirement: Profile defaults have a single source

The default command and default arguments of each profile SHALL be defined once, in the settings domain, and used both when settings are saved and when the resolver builds a backend. The defaults SHALL be: `claude-code` runs `claude-agent-acp` with `--allowedTools mcp__*`; `cursor` runs `agent` with `acp`; `agy` runs `agy` with `acp`; `codex` runs `codex` with no arguments.

#### Scenario: Saved defaults match the resolver

- **GIVEN** an `agy` agent saved with an empty command and no arguments
- **WHEN** the settings are read back and the resolver builds the backend
- **THEN** the stored command is `agy`, the stored arguments are `["acp"]`, and the backend runs the same command line


<!-- @trace
source: remove-kiro
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/1796129152_remove_kiro.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - database/models/settings.go
  - docs/design/architecture.md
  - domain/modelcatalog/modelcatalog.go
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/kiro.go
  - services/agent/acp/profile.go
  - services/agent/registry.go
  - services/mcp/server.go
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/readfirst.js
tests:
  - application/modelcatalog/modelcatalog_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/mytodo_prefix_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - database/repository/model_catalog_test.go
  - database/repository/settings_providers_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/acp/kiro_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/brain/advice_test.go
  - services/events/publish_test.go
  - services/mcp/permission_titles_test.go
-->

---
### Requirement: ACP profiles supply the agent specific session behavior

The ACP backend SHALL call its profile for every step that differs between agents and SHALL NOT branch on the profile name. A profile SHALL provide the spawn arguments for a session mode, an optional authenticate step after initialization, how a session mode is applied, how a stored session is resumed, and how model and effort are applied. Each profile SHALL be testable against a fake RPC without starting a process.

#### Scenario: Claude Code profile keeps its current behavior

- **WHEN** a session is opened and resumed through the claude-code profile
- **THEN** no authenticate request is sent, the mode is set with `session/set_mode` using `acceptEdits` for auto and `bypassPermissions` for bypass, resume uses `session/resume`, and model and effort are set as config options when given

#### Scenario: Cursor profile authenticates and loads sessions

- **WHEN** a session is opened and later resumed through the cursor profile
- **THEN** an `authenticate` request with method id `cursor_login` is sent after initialization, the mode id is `agent` for both auto and bypass, and resume uses `session/load`

#### Scenario: Cursor bypass adds the force flag

- **GIVEN** base arguments `["acp"]`
- **WHEN** the cursor profile builds spawn arguments for bypass mode and for auto mode
- **THEN** bypass yields `["--force", "acp"]`, auto yields `["acp"]`, and a base that already contains `--force` is not given a second one

#### Scenario: Agy profile uses its own flags and mode

- **GIVEN** base arguments `["acp"]`
- **WHEN** the agy profile builds spawn arguments
- **THEN** bypass yields `["acp", "--dangerously-skip-permissions"]` and auto yields `["acp"]`; the mode id is `agent`, resume uses `session/load`, and model and effort are set as config options when given

#### Scenario: Handshake does not know the profile

- **WHEN** the ACP backend handshake runs with a fake profile that records its calls
- **THEN** the recorded calls are authenticate, then open or resume, then apply mode, then apply model and effort, in that order, with no reference to a profile name

---
### Requirement: Agent processes are started and terminated as a tree

On Windows the backend SHALL start an agent process in a new process group without opening a console window, and SHALL end it by terminating the whole process tree, so that child processes of the agent do not outlive it. On other platforms the backend SHALL start the agent in its own process group and terminate the group. The forced end after the close grace period, and the kill used when a handshake fails, SHALL both use this termination.

#### Scenario: Killing a session ends its child processes

- **GIVEN** a fake agent that starts a long-running child process and reports the child's process id
- **WHEN** the session is killed
- **THEN** the agent process and the child process are no longer running

#### Scenario: Close escalates to terminating the tree

- **GIVEN** a fake agent that ignores the closed input stream and starts a child process
- **WHEN** the session is closed and the grace period passes
- **THEN** the agent and its child are terminated and `Close` returns

---
### Requirement: Unregistered profiles are a configuration error, not a crash

Selecting an agent whose profile has no registry entry SHALL produce an error value returned to the caller, and SHALL NOT panic or start a process.

#### Scenario: Resolving an unsupported agent starts nothing

- **GIVEN** an enabled agent with profile `codex` and no codex entry registered
- **WHEN** the resolver is asked for that agent
- **THEN** it returns an error that names the profile, and no process has been started

---
### Requirement: Batch launchers refuse unsafe arguments

When the resolved agent executable is a `.cmd` or `.bat` file, the launcher SHALL refuse to start the process if any argument contains a character outside the safe set (letters, digits, and `. _ : / \ - = [ ] , *`), and SHALL return an error instead. The refusal SHALL apply to every agent launch path, including normal turns, isolated turns and handshakes.

#### Scenario: Model name with a shell metacharacter

- **GIVEN** the resolved codex executable is `codex.cmd`
- **WHEN** a turn is started with model `x&echo>injected`
- **THEN** no process is started, no command runs, and the turn fails with an error

#### Scenario: Ordinary arguments still launch

- **GIVEN** the resolved executable is a `.cmd` file
- **WHEN** a turn is started with model `gpt-5.5` and effort `high`
- **THEN** the process starts with those arguments


<!-- @trace
source: agent-argv-hardening
updated: 2026-12-01
code:
  - application/followup/command/followup.go
  - application/schedule/command/schedule.go
  - domain/agent/modelvalue.go
  - domain/schedule/schedule.go
  - domain/settings/validate.go
  - services/agent/acp/backend.go
  - services/agent/acp/handshake.go
  - services/agent/codex/backend.go
  - services/agent/codex/handshake.go
  - services/agent/codex/mcp.go
  - services/agent/proc/command.go
  - services/agent/proc/command_other.go
  - services/agent/proc/command_windows.go
  - services/agent/proc/proc_other.go
  - services/agent/proc/proc_windows.go
tests:
  - application/followup/unit_test/command/command_test.go
  - application/schedule/unit_test/command/command_test.go
  - contract-tests/inbox_advice_codex_test.go
  - contract-tests/schedule_agent_model_test.go
  - domain/agent/modelvalue_test.go
  - domain/settings/config_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/codex/backend_test.go
  - services/agent/codex/batch_windows_test.go
  - services/agent/codex/isolated_test.go
  - services/agent/codex/mcp_test.go
  - services/agent/proc/command_windows_test.go
-->

---
### Requirement: Agent model and effort values are validated on input

An agent model or effort value SHALL contain only letters, digits and `. _ : / - [ ]`, with at most 128 characters. Saving an agent through the settings API, and the MCP tools `schedule_add`, `schedule_edit` and `followup_add`, SHALL reject any other value with an error and store nothing.

#### Scenario: Brain schedules with an injected model

- **WHEN** the brain calls `schedule_add` with `agent_model` `x&calc`
- **THEN** the tool returns an error and no schedule is stored


<!-- @trace
source: agent-argv-hardening
updated: 2026-12-01
code:
  - application/followup/command/followup.go
  - application/schedule/command/schedule.go
  - domain/agent/modelvalue.go
  - domain/schedule/schedule.go
  - domain/settings/validate.go
  - services/agent/acp/backend.go
  - services/agent/acp/handshake.go
  - services/agent/codex/backend.go
  - services/agent/codex/handshake.go
  - services/agent/codex/mcp.go
  - services/agent/proc/command.go
  - services/agent/proc/command_other.go
  - services/agent/proc/command_windows.go
  - services/agent/proc/proc_other.go
  - services/agent/proc/proc_windows.go
tests:
  - application/followup/unit_test/command/command_test.go
  - application/schedule/unit_test/command/command_test.go
  - contract-tests/inbox_advice_codex_test.go
  - contract-tests/schedule_agent_model_test.go
  - domain/agent/modelvalue_test.go
  - domain/settings/config_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/codex/backend_test.go
  - services/agent/codex/batch_windows_test.go
  - services/agent/codex/isolated_test.go
  - services/agent/codex/mcp_test.go
  - services/agent/proc/command_windows_test.go
-->

---
### Requirement: Codex runs in the project directory without a path argument

The codex backend SHALL set the project directory as the process working directory and SHALL NOT pass the project path as a command-line argument.

#### Scenario: Project with a special character in its folder name

- **GIVEN** a project whose folder name contains `&`
- **WHEN** a codex turn runs for that project
- **THEN** the project path does not appear in the process arguments and the turn runs in that folder

<!-- @trace
source: agent-argv-hardening
updated: 2026-12-01
code:
  - application/followup/command/followup.go
  - application/schedule/command/schedule.go
  - domain/agent/modelvalue.go
  - domain/schedule/schedule.go
  - domain/settings/validate.go
  - services/agent/acp/backend.go
  - services/agent/acp/handshake.go
  - services/agent/codex/backend.go
  - services/agent/codex/handshake.go
  - services/agent/codex/mcp.go
  - services/agent/proc/command.go
  - services/agent/proc/command_other.go
  - services/agent/proc/command_windows.go
  - services/agent/proc/proc_other.go
  - services/agent/proc/proc_windows.go
tests:
  - application/followup/unit_test/command/command_test.go
  - application/schedule/unit_test/command/command_test.go
  - contract-tests/inbox_advice_codex_test.go
  - contract-tests/schedule_agent_model_test.go
  - domain/agent/modelvalue_test.go
  - domain/settings/config_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/codex/backend_test.go
  - services/agent/codex/batch_windows_test.go
  - services/agent/codex/isolated_test.go
  - services/agent/codex/mcp_test.go
  - services/agent/proc/command_windows_test.go
-->

---
### Requirement: Kiro is not a supported profile

The supported agent profiles SHALL be `claude-code`, `cursor`, `agy` and `codex`. A provider, agent or setting that names profile `kiro` SHALL be rejected with the existing unknown-variant error, and the setup wizard, AI Provider section and model catalog SHALL NOT list Kiro.

#### Scenario: Saving a Kiro provider

- **WHEN** the settings API receives a provider with kind `kiro`
- **THEN** it returns the unknown-variant error listing `claude-code`, `cursor`, `agy`, `codex`, and stores nothing

#### Scenario: Wizard and AI Provider section

- **WHEN** the operator opens the setup wizard or the AI Provider section
- **THEN** no Kiro option or tab is shown

<!-- @trace
source: remove-kiro
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/1796129152_remove_kiro.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - database/models/settings.go
  - docs/design/architecture.md
  - domain/modelcatalog/modelcatalog.go
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/kiro.go
  - services/agent/acp/profile.go
  - services/agent/registry.go
  - services/mcp/server.go
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/readfirst.js
tests:
  - application/modelcatalog/modelcatalog_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/mytodo_prefix_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - database/repository/model_catalog_test.go
  - database/repository/settings_providers_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/acp/kiro_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/brain/advice_test.go
  - services/events/publish_test.go
  - services/mcp/permission_titles_test.go
-->