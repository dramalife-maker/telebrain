# control-console-shell Specification

## Purpose

Defines the shared shell of the telebrain control panel: the daily overview landing view, the Data tool, the persistent status region, the top bar with the brain indicator, and URL compatibility. It lets the panel serve as a daily personal console rather than only a settings page.

## Requirements

### Requirement: Overview is the default landing tool

The control panel SHALL open the Overview tool when the root path is requested without a `view` query. The Overview tool SHALL show the runtime mode, version and human-readable uptime from `GET /api/status`, and SHALL show the reason when the mode is `setup` and the reason is non-empty. When no saved settings exist and the resolved tool is Overview, the panel SHALL open the Settings tool in simple setup mode instead.

#### Scenario: Root path opens Overview

- **GIVEN** saved settings exist
- **WHEN** the operator opens `/`
- **THEN** the Overview tool is the active view

#### Scenario: First run opens simple setup

- **GIVEN** no saved settings exist
- **WHEN** the operator opens `/`
- **THEN** the Settings tool is active in simple setup mode

#### Scenario: Settings path keeps opening Settings

- **WHEN** the operator opens `/settings` without a `view` query
- **THEN** the Settings tool is the active view


<!-- @trace
source: control-console-shell
updated: 2026-11-06
code:
  - src/settings/tests.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - scripts/test-control-panel.cjs
-->

---
### Requirement: Data tool groups stored records

The Data tool SHALL present exactly three inner sections in this order: Memory, Project, and Session. Opening the Data tool without a section SHALL show the Memory section. Each section SHALL keep the behavior of the corresponding former top-level tool.

#### Scenario: Default section

- **WHEN** the operator opens `/?view=data`
- **THEN** the Memory section is visible
- **AND** the Project and Session sections are not visible

#### Scenario: Switching sections

- **GIVEN** the Data tool is active
- **WHEN** the operator selects the Project section
- **THEN** the project list is loaded and visible
- **AND** the top-level tool remains Data


<!-- @trace
source: control-console-shell
updated: 2026-11-06
code:
  - src/settings/tests.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - scripts/test-control-panel.cjs
-->

---
### Requirement: Persistent status region

The control panel SHALL show a status region on every tool while the page is loaded. The region SHALL show the runtime mode from `GET /api/status`, refreshed every 3000 milliseconds regardless of the active tool, and SHALL show whether settings have unsaved edits or saved changes pending application. When the status request fails, the region SHALL show that the service is unreachable and SHALL recover on the next successful request.

#### Scenario: Status visible on another tool

- **GIVEN** the Schedule tool is active
- **WHEN** `GET /api/status` returns mode `running`
- **THEN** the status region shows that the service is running

#### Scenario: Pending apply is visible outside Settings

- **GIVEN** settings were saved and not yet applied
- **WHEN** the operator switches to the Overview tool
- **THEN** the status region shows that changes are pending application

#### Scenario: Service unreachable

- **WHEN** a status request fails
- **THEN** the status region shows that the service is unreachable
- **AND** the active tool content remains visible


<!-- @trace
source: control-console-shell
updated: 2026-11-06
code:
  - src/settings/tests.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - scripts/test-control-panel.cjs
-->

---
### Requirement: Brain indicator shows the actual home session agent

The system SHALL expose `GET /api/brain` on the same loopback listener, guarded by the same same-origin check as `GET /api/status`. When a session record exists for the home destination, the response SHALL use that record's agent with `source` of `session`; otherwise it SHALL use the configured brain agent with `source` of `config`. The `model` field SHALL be the model of the enabled agent row for that name. When no enabled row exists and the name equals the configured brain agent, `model` SHALL be the configured brain model. Otherwise `model` SHALL be null. When the runtime store is unavailable, the response SHALL be HTTP 200 with `ok` true and null `agent`, `model` and `source`. When reading settings or the store fails, the response SHALL be HTTP 500 with `ok` false and an `error` message.

The top bar SHALL show the agent and model on every tool, refreshed every 3000 milliseconds, and selecting it SHALL open the Brain section of the Settings tool. A null `agent` or a failed request SHALL show that the brain is not ready. A null `model` SHALL show that the default model is in use.

#### Scenario: Home session switched at runtime

- **GIVEN** the configured brain agent is `claude-code`
- **AND** the home session record has agent `cursor`
- **WHEN** the panel requests `GET /api/brain`
- **THEN** `agent` is `cursor` and `source` is `session`

#### Scenario: No home session yet

- **GIVEN** no session record exists for the home destination
- **WHEN** the panel requests `GET /api/brain`
- **THEN** `agent` is the configured brain agent and `source` is `config`

#### Scenario: Setup mode

- **GIVEN** the runtime store is unavailable
- **WHEN** the panel requests `GET /api/brain`
- **THEN** the HTTP status is 200
- **AND** `ok` is true and `agent`, `model` and `source` are null
- **AND** the top bar shows that the brain is not ready

#### Scenario: Open brain settings

- **WHEN** the operator selects the brain indicator
- **THEN** the Settings tool is active
- **AND** the Brain section is visible

#### Scenario: Brain settings distinguish the current session from the default

- **GIVEN** the configured brain agent is `claude-code` and the home session uses `cursor`
- **WHEN** the Brain section is visible
- **THEN** a read-only current agent and model match the top bar
- **AND** the editable agent field is labelled `預設 Agent` and retains `claude-code`
- **AND** subsequent polling, including failures and recovery, updates only the current status without modifying default fields or their unsaved edits
- **AND** a failed request or null agent shows `大腦未就緒`, while a null model shows `預設模型`
- **AND** saving submits the edited defaults without copying the current session agent into them


<!-- @trace
source: control-console-shell
updated: 2026-11-06
code:
  - src/settings/tests.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - scripts/test-control-panel.cjs
-->

---
### Requirement: Navigation state lives in the URL

The panel SHALL record the active tool in the `view` query and the active inner section in the `section` query when switching tools or sections, without adding browser history entries. Opening a URL SHALL restore that tool and section. An unknown `view` SHALL resolve as if `view` were absent, and an unknown `section` SHALL show that tool's default section. Legacy `view` values SHALL resolve to their new location.

#### Scenario: Reload keeps the section

- **GIVEN** the Brain section of Settings is active
- **WHEN** the operator reloads the page
- **THEN** the Brain section of Settings is active

#### Scenario: Unknown section

- **WHEN** the operator opens `/?view=data&section=nope`
- **THEN** the Memory section of the Data tool is visible

##### Example: legacy view values

| Input | Active tool | Active section |
| ----- | ----------- | -------------- |
| `/?view=status` | Overview | none |
| `/?view=logs` | Settings | Logs |
| `/?view=memory` | Data | Memory |
| `/?view=project` | Data | Project |
| `/?view=session` | Data | Session |
| `/?view=template` | Schedule | none |

<!-- @trace
source: control-console-shell
updated: 2026-11-06
code:
  - src/settings/tests.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - scripts/test-control-panel.cjs
-->