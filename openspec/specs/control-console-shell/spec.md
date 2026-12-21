# control-console-shell Specification

## Purpose

Defines the shared shell of the telebrain control panel: the daily overview landing view, the Data tool, the persistent status region, the top bar with the brain indicator, and URL compatibility. It lets the panel serve as a daily personal console rather than only a settings page.

## Requirements

### Requirement: Overview is the default landing tool

The control panel SHALL open the Overview tool when the root path is requested without a `view` query. The Overview tool SHALL show the reason when the mode from `GET /api/status` is `setup` and the reason is non-empty. When no saved settings exist and the resolved tool is Overview, the panel SHALL open the Settings tool in simple setup mode instead.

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
source: console-overview-calendar
updated: 2026-11-07
code:
  - src/db/schema.sql
  - src/db/userdata.rs
  - src/static/index.html
  - src/static/js/shell/status.js
  - src/static/js/planning/overview.js
  - src/db/store.rs
  - src/static/css/pages.css
  - src/static/js/shell/nav.js
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/static/css/tokens.css
  - src/settings/tests.rs
  - docs/design/implementation-gap.md
  - scripts/test-control-panel.cjs
  - src/static/js/planning/calendar.js
  - src/static/js/planning/date.js
  - docs/design/frontend.md
  - src/static/js/planning/todos.js
-->

---
### Requirement: Persistent status region

The control panel SHALL show a status region in the top bar on every tool while the page is loaded. The region SHALL show the runtime mode from `GET /api/status`, refreshed every 3000 milliseconds regardless of the active tool, as `運行中` with a green dot or `設定模式` with a yellow dot. Before the first response the region SHALL show `連線中…`. When a status request fails, the region SHALL show `無法連線` with a red dot and SHALL recover on the next successful request.

The region SHALL show `有未儲存變更` when settings have unsaved edits, and otherwise `已儲存待套用` when `settings_pending_apply` from `GET /api/status` is true. Neither text SHALL be shown otherwise. Selecting either text SHALL open the Settings tool at its active section. The last known `settings_pending_apply` value SHALL be kept while status requests fail.

#### Scenario: Status visible on another tool

- **GIVEN** the Schedule tool is active
- **WHEN** `GET /api/status` returns mode `running`
- **THEN** the status region shows `運行中`

#### Scenario: Pending apply is visible outside Settings

- **GIVEN** settings were saved and not yet applied
- **WHEN** the operator switches to the Overview tool
- **THEN** the status region shows `已儲存待套用`

#### Scenario: Pending apply survives reload

- **GIVEN** settings were saved and not yet applied
- **WHEN** the operator reloads the page
- **THEN** the status region shows `已儲存待套用`

#### Scenario: Pending apply is visible in another tab

- **GIVEN** the panel is open in two tabs
- **WHEN** the operator saves settings in the first tab
- **THEN** the second tab shows `已儲存待套用` within one polling interval

#### Scenario: Unsaved edits take precedence

- **GIVEN** settings were saved and not yet applied
- **WHEN** the operator edits a field
- **THEN** the status region shows `有未儲存變更`

#### Scenario: No pending changes

- **GIVEN** there are no unsaved edits and `settings_pending_apply` is false
- **WHEN** the status region renders
- **THEN** neither `有未儲存變更` nor `已儲存待套用` is shown

#### Scenario: Open settings from the status region

- **GIVEN** the Overview tool is active and the status region shows `已儲存待套用`
- **WHEN** the operator selects that text
- **THEN** the Settings tool is the active view

#### Scenario: Service unreachable

- **WHEN** a status request fails
- **THEN** the status region shows `無法連線`
- **AND** the active tool content remains visible


<!-- @trace
source: console-shell
updated: 2026-11-07
code:
  - docs/design/mockups/ComboSettings.dc.html
  - docs/design/mockups/MobileSetup.dc.html
  - src/settings/handlers.rs
  - docs/design/mockups/ComboSetup.dc.html
  - src/settings/tests.rs
  - docs/design/mockups/ComboData.dc.html
  - scripts/test-control-panel.cjs
  - docs/design/mockups/MobileOverview.dc.html
  - docs/design/mockups/ComboInbox.dc.html
  - docs/design/implementation-gap.md
  - src/main.rs
  - src/settings/page.html
  - docs/design/mockups/MobileInbox.dc.html
  - PRODUCT.md
  - docs/design/mockups/README.md
  - docs/design/console.md
  - docs/design/mockups/ComboOverview.dc.html
  - docs/design/mockups/MobileSettings.dc.html
  - docs/design/mockups/ComboSchedules.dc.html
  - src/settings/state.rs
  - docs/design/mockups/ComboCalendar.dc.html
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
- **THEN** the all-memories context of the Context tool is visible

##### Example: legacy view values

| Input | Active tool | Active section |
| ----- | ----------- | -------------- |
| `/?view=status` | Overview | none |
| `/?view=logs` | Settings | Logs |
| `/?view=memory` | Context | all memories |
| `/?view=project` | Context | first project, or all memories when there is none |
| `/?view=session` | Context | all sessions |
| `/?view=data&section=memory` | Context | all memories |
| `/?view=data&section=session` | Context | all sessions |
| `/?view=data&section=project-999` | Context | all memories when project 999 does not exist |
| `/?view=template` | Schedule | none |

---
### Requirement: Top navigation bar

The control panel SHALL show a top bar on every tool containing, in order, the `telebrain` brand, the tool navigation, and a right-aligned group holding the status region and the brain indicator. The tool navigation SHALL list Overview, Calendar, Inbox, Automation, Context, Usage, Studios and Settings in that order, labelled `總覽`, `行事曆`, `收件匣`, `自動化`, `情境`, `用量`, `工作室` and `設定`; the Inbox item SHALL show the pending count from `GET /api/inbox` as a badge when it is above zero and SHALL show no badge when it is zero or the inbox is not enabled; and SHALL mark the active tool with `aria-current="page"`. The top bar SHALL NOT scroll with tool content. The brain indicator SHALL read `大腦 <agent> · <model>`. The top bar SHALL wrap its items rather than clip or overflow horizontally at narrow widths.

#### Scenario: Active tool is marked

- **WHEN** the operator selects the Automation tool
- **THEN** the Automation navigation item has `aria-current="page"`
- **AND** no other navigation item has `aria-current`

#### Scenario: Usage sits between Context and Settings

- **WHEN** the control panel opens
- **THEN** the tool navigation lists `用量` right after `情境` and before `設定`

#### Scenario: Usage tool is restored from the URL

- **WHEN** the operator opens `/?view=usage&section=30d`
- **THEN** the Usage tool is active with the `近 30 天` range selected

#### Scenario: Studios sits between Usage and Settings

- **WHEN** the control panel opens
- **THEN** the tool navigation reads `總覽`, `行事曆`, `收件匣`, `自動化`, `情境`, `用量`, `工作室`, `設定` in that order

#### Scenario: Studios tool is restored from the URL

- **WHEN** the operator opens `/?view=studios&section=W-1`
- **THEN** the Studios tool is active with studio `W-1` selected


<!-- @trace
source: studio-skeleton
updated: 2026-12-21
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - cmd/rdbms/migrate/files/1797900000_create_studios.go
  - cmd/rdbms/migrate/files/1798000000_add_ai_runs_studio.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/onboarding.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/studio/controller.go
  - database/repository/ai_run.go
  - database/repository/studio.go
  - docs/design/frontend.md
  - docs/subsystems/console.md
  - docs/subsystems/studios.md
  - domain/agenthome/agenthome.go
  - domain/entityref/entityref.go
  - domain/event/event.go
  - domain/studio/event.go
  - domain/studio/repository.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - domain/usage/usage.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/agenthome/files.go
  - services/brain/brain.go
  - services/brain/studio.go
  - services/conversation/service.go
  - services/conversation/studio.go
  - services/mcp/runs.go
  - services/mcp/server.go
  - services/mcp/studio.go
  - services/studio/manager.go
  - services/studio/models.go
  - services/studio/notices.go
  - services/studio/prune.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/stop.go
  - services/studio/window.go
  - services/studio/worker.go
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/core/events.js
  - views/js/shared/entity-ref.js
  - views/js/shell/drilldown.js
  - views/js/shell/nav.js
  - views/js/shell/page-state.js
  - views/js/shell/url.js
  - views/js/studios/studios.js
tests:
  - cmd/rdbms/migrate/studio_tables_test.go
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/ai_run_test.go
  - database/repository/studio_test.go
  - domain/entityref/entityref_test.go
  - domain/studio/state_test.go
  - domain/studio/studio_test.go
  - routers/studio_routes_test.go
  - services/agenthome/studio_folder_test.go
  - services/brain/studio_test.go
  - services/mcp/studio_test.go
  - services/studio/assign_test.go
  - services/studio/control_test.go
  - services/studio/events_test.go
  - services/studio/harness_test.go
  - services/studio/publishing_test.go
  - services/studio/tools_test.go
-->

---
### Requirement: Console design tokens

The control panel SHALL define its colors, radii and type scale as CSS custom properties with the values below and SHALL use them for shared controls. Body text SHALL use the font stack `Inter, "Noto Sans TC", "Microsoft JhengHei", sans-serif` and IDs, paths, model names and logs SHALL use `"JetBrains Mono", Consolas, monospace`. The page SHALL NOT request fonts or other resources from any external origin. Text size SHALL NOT be below 12px. Every focusable control SHALL show a `2px solid #2449D8` focus outline with a 2px offset on `:focus-visible`. Animations and transitions SHALL apply only under `@media (prefers-reduced-motion: no-preference)`.

#### Scenario: Tokens are defined

- **WHEN** the page is loaded
- **THEN** the root element resolves `--bg` to `#F7F7F5`, `--accent` to `#2449D8` and `--primary` to `#18181B`

#### Scenario: No external requests

- **WHEN** the page loads on any tool
- **THEN** every request the page issues targets its own origin

#### Scenario: Reduced motion

- **GIVEN** the operator's system requests reduced motion
- **WHEN** the operator hovers a button
- **THEN** no transition runs

##### Example: color tokens

| Token | Value | Use |
| ----- | ----- | --- |
| `--bg` | `#F7F7F5` | page background |
| `--surface` | `#FFFFFF` | cards, list columns, top bar |
| `--nav` | `#EFEFEC` | secondary sidebar |
| `--text` | `#18181B` | primary text |
| `--muted` | `#3F3F46` | secondary text |
| `--subtle` | `#52525B` | captions |
| `--border` | `#E4E4E7` | borders |
| `--divider` | `#F4F4F5` | dividers |
| `--input-border` | `#D4D4D8` | input borders |
| `--accent` | `#2449D8` | accent, links, selection |
| `--accent-hover` | `#1A36A6` | accent hover |
| `--selected` | `#EEF2FF` | selected background |
| `--primary` | `#18181B` | primary button background |
| `--success` | `#15803D` | success, immediate effect |
| `--danger` | `#B42318` | danger, error, overdue |

##### Example: radius tokens

| Token | Value | Use |
| ----- | ----- | --- |
| `--radius-button` | `6px` | buttons |
| `--radius-input` | `8px` | inputs, cards |
| `--radius-panel` | `10px` | panels |
| `--radius-dialog` | `12px` | dialogs |
| `--radius-pill` | `999px` | pills |

##### Example: type scale

| Use | Size |
| --- | ---- |
| page title | 22px |
| column title | 18px |
| body | 14px |
| secondary | 13px |
| smallest | 12px |


<!-- @trace
source: console-shell
updated: 2026-11-07
code:
  - docs/design/mockups/ComboSettings.dc.html
  - docs/design/mockups/MobileSetup.dc.html
  - src/settings/handlers.rs
  - docs/design/mockups/ComboSetup.dc.html
  - src/settings/tests.rs
  - docs/design/mockups/ComboData.dc.html
  - scripts/test-control-panel.cjs
  - docs/design/mockups/MobileOverview.dc.html
  - docs/design/mockups/ComboInbox.dc.html
  - docs/design/implementation-gap.md
  - src/main.rs
  - src/settings/page.html
  - docs/design/mockups/MobileInbox.dc.html
  - PRODUCT.md
  - docs/design/mockups/README.md
  - docs/design/console.md
  - docs/design/mockups/ComboOverview.dc.html
  - docs/design/mockups/MobileSettings.dc.html
  - docs/design/mockups/ComboSchedules.dc.html
  - src/settings/state.rs
  - docs/design/mockups/ComboCalendar.dc.html
-->

---
### Requirement: Runtime info label

The control panel SHALL show a fixed label at the bottom-right corner on every tool reading `v<version> · 已運行 <uptime>`, using `version` and `uptime_seconds` from `GET /api/status`. The uptime text SHALL follow the example table: under one minute it SHALL read `不到 1 分鐘`, and otherwise it SHALL show the largest non-zero unit among days, hours and minutes, followed by the next smaller unit when that largest unit is days or hours. The label SHALL stay hidden until the first successful status response and SHALL keep its last values while status requests fail. The label SHALL NOT be a live region.

#### Scenario: Label on another tool

- **GIVEN** the Schedule tool is active
- **WHEN** `GET /api/status` returns version `0.9.3` and `uptime_seconds` of `273600`
- **THEN** the label reads `v0.9.3 · 已運行 3 天 4 小時`

#### Scenario: Service becomes unreachable

- **GIVEN** the label shows version `0.9.3`
- **WHEN** a status request fails
- **THEN** the label still shows version `0.9.3`

##### Example: uptime text

| `uptime_seconds` | Text |
| ---------------- | ---- |
| `0` | `不到 1 分鐘` |
| `59` | `不到 1 分鐘` |
| `60` | `1 分` |
| `720` | `12 分` |
| `3600` | `1 小時 0 分` |
| `15120` | `4 小時 12 分` |
| `86400` | `1 天 0 小時` |
| `273600` | `3 天 4 小時` |


<!-- @trace
source: console-shell
updated: 2026-11-07
code:
  - docs/design/mockups/ComboSettings.dc.html
  - docs/design/mockups/MobileSetup.dc.html
  - src/settings/handlers.rs
  - docs/design/mockups/ComboSetup.dc.html
  - src/settings/tests.rs
  - docs/design/mockups/ComboData.dc.html
  - scripts/test-control-panel.cjs
  - docs/design/mockups/MobileOverview.dc.html
  - docs/design/mockups/ComboInbox.dc.html
  - docs/design/implementation-gap.md
  - src/main.rs
  - src/settings/page.html
  - docs/design/mockups/MobileInbox.dc.html
  - PRODUCT.md
  - docs/design/mockups/README.md
  - docs/design/console.md
  - docs/design/mockups/ComboOverview.dc.html
  - docs/design/mockups/MobileSettings.dc.html
  - docs/design/mockups/ComboSchedules.dc.html
  - src/settings/state.rs
  - docs/design/mockups/ComboCalendar.dc.html
-->

---
### Requirement: List-detail layout

The control panel SHALL provide a list-detail layout with a list column and a detail column. The Context, Settings, Automation and Inbox tools SHALL present their list in the list column and their selected item or section in the detail column; the Automation tool's side menu SHALL be a column of its own before the list column. At viewport widths of 800 CSS pixels or more the columns SHALL sit side by side and SHALL scroll independently. From 641 to 799 CSS pixels the list column SHALL stack above the detail column and both SHALL scroll together. At 640 CSS pixels or less the tool SHALL show only one column at a time: opening the tool without a selection in the URL SHALL show the list; selecting an item SHALL show only the detail with a back control at its top labelled `← <list name>`, and SHALL add a browser history entry; the back control and the browser Back SHALL return to the list at its previous scroll position with focus on the item that was opened. In the Automation tool the list is the side menu with the schedule list, and selecting `追蹤事項` or `外部同步` SHALL show that section as the detail with the back control `← 自動化`. Opening a URL with a selection at 640 CSS pixels or less SHALL show that detail with the back control. The hidden column SHALL be removed from the accessibility tree and from keyboard focus. Resizing across 640 CSS pixels SHALL keep the current selection.

#### Scenario: Wide window scrolls columns independently

- **GIVEN** the viewport width is 1440 CSS pixels
- **AND** the Settings tool shows a section taller than the viewport
- **WHEN** the operator scrolls the detail column
- **THEN** the list column stays at the same position

#### Scenario: Medium window stacks

- **WHEN** the Context tool is shown at a viewport width of 700 CSS pixels
- **THEN** the list column is above the detail column
- **AND** the document has no horizontal overflow

#### Scenario: Phone drills into an item

- **GIVEN** the Automation tool at a viewport width of 390 CSS pixels showing the list
- **WHEN** the operator selects a schedule
- **THEN** only its detail is shown with `← 排程` at the top

#### Scenario: Back returns to the list

- **GIVEN** the operator scrolled the schedule list and opened a schedule at 390 CSS pixels
- **WHEN** the operator selects `← 排程` or uses the browser Back
- **THEN** the list is shown at its previous scroll position
- **AND** focus is on the schedule that was opened

#### Scenario: Phone opens a section of the Automation tool

- **GIVEN** the Automation tool at a viewport width of 390 CSS pixels showing the side menu
- **WHEN** the operator selects `追蹤事項`
- **THEN** only the followup section is shown with `← 自動化` at the top
- **AND** selecting `← 自動化` shows the side menu again

##### Example: back labels

| Tool | Back label |
| ---- | ---------- |
| Settings | `← 設定` |
| Automation schedule detail | `← 排程` |
| Automation followups and external sync | `← 自動化` |
| Context | `← 情境` |
| Inbox | `← 收件匣` |


<!-- @trace
source: automation-tab
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/followup/query/followup.go
  - application/followup/unit_test/fake/fake.go
  - application/todosync/dto/status.go
  - application/todosync/query/connector.go
  - application/todosync/unit_test/fake/fake.go
  - controllers/followup/controller.go
  - controllers/todosync/controller.go
  - database/repository/followup.go
  - database/repository/todo_sync.go
  - docs/design/frontend.md
  - domain/followup/followup.go
  - domain/todosync/sync.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/todosync/engine.go
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/schedule/automation.js
  - views/js/schedule/list.js
  - views/js/settings/actions.js
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
  - views/js/shell/nav.js
  - views/js/shell/page-state.js
  - views/js/shell/url.js
tests:
  - application/todosync/unit_test/query/connector_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/todo_sync_test.go
  - controllers/followup/controller_test.go
  - controllers/todosync/controller_test.go
  - database/repository/followup_test.go
  - database/repository/todo_sync_test.go
  - services/todosync/engine_test.go
-->

---
### Requirement: Console status text contrast

Status text in the control panel SHALL have a contrast ratio of at least 4.5:1 against its background. The token `--warn` SHALL be used only for non-text marks such as dots and calendar markers. The status region pills SHALL take their colors from `--pending-bg`, `--pending-text`, `--dirty-bg` and `--dirty-text`.

#### Scenario: Unsaved edits text on the page action row

- **GIVEN** settings have unsaved edits
- **WHEN** the Settings tool is visible
- **THEN** the settings state text resolves to `#7C2D12` on `#FFFFFF`

#### Scenario: Status pills follow their tokens

- **GIVEN** the root element overrides `--pending-bg` with another color
- **WHEN** the status region shows `已儲存待套用`
- **THEN** the pill background resolves to the overriding color


<!-- @trace
source: console-shell-fixes
updated: 2026-11-07
code:
  - src/settings/page.html
  - PRODUCT.md
  - src/main.rs
  - scripts/test-control-panel.cjs
-->

---
### Requirement: Model selects use the monospace font

Every model select in the control panel SHALL use the monospace font stack, including the Brain section, the Agent rows and the schedule detail.

#### Scenario: Model selects are monospace

- **WHEN** the Brain section, an Agent row and the model field of an agent schedule detail are visible
- **THEN** each model select resolves its font family to `"JetBrains Mono", Consolas, monospace`

---
### Requirement: Scrolling respects reduced motion

Scrolling triggered by the control panel SHALL be animated only when the operator's system reports `prefers-reduced-motion: no-preference`.

#### Scenario: Add todo with reduced motion

- **GIVEN** the operator's system requests reduced motion
- **WHEN** the operator opens the add todo form from the page action row
- **THEN** the page scrolls the input into view with behavior `auto`

<!-- @trace
source: console-shell-fixes
updated: 2026-11-07
code:
  - src/settings/page.html
  - PRODUCT.md
  - src/main.rs
  - scripts/test-control-panel.cjs
-->

---
### Requirement: Context list

The Context tool SHALL list, in order, an overview group with all memories and all sessions, the global context, the projects with an add control, and the chats. Each project SHALL show `可寫` when writable and `停用` when disabled. The chats SHALL be the union of allowed chats and chats that have memories or sessions, named by their allowed-chat label or otherwise their chat id, each with a summary of its memory and session counts. A search field SHALL filter projects and chats by name case-insensitively. The `section` query SHALL be `memories`, `sessions`, `global`, `project-<id>` or `chat-<chat_id>`, defaulting to `memories`.

#### Scenario: Chat with memories but not allowed

- **GIVEN** chat `-789` is not in the allowlist and has one memory
- **WHEN** the Context tool loads
- **THEN** `-789` appears in the chats group

#### Scenario: Search a chat

- **WHEN** the operator searches `工作`
- **THEN** only projects and chats whose names contain `工作` are listed

---
### Requirement: Project context

Selecting a project SHALL show its settings and its sessions, and SHALL NOT show a memory section. Toggling enabled and editing the path, aliases, description and system prompt SHALL call `PUT /api/projects/{id}` immediately and SHALL show that the change took effect; on failure the input SHALL remain and an error SHALL be shown. The path, aliases, description and system prompt SHALL use read-first rows. Deleting a project SHALL require confirmation in a dialog that names it.

#### Scenario: Edit description

- **WHEN** the operator edits a project's description and saves the row
- **THEN** `PUT /api/projects/{id}` is sent with the new description
- **AND** the row shows that the change took effect

#### Scenario: No project memory

- **WHEN** the operator selects a project
- **THEN** no memory section is shown

---
### Requirement: Writable confirmation

The writable control of a project SHALL explain that the agent can create, modify and delete files and run commands in that folder. Turning writable on SHALL require confirmation in a dialog that names the project and shows its path, and SHALL send `writable: true` only after confirmation. Turning writable off SHALL be sent without confirmation.

#### Scenario: Cancel enabling writable

- **WHEN** the operator turns writable on for `blog` and cancels the dialog
- **THEN** no request is sent and `blog` stays read-only

#### Scenario: Confirm enabling writable

- **WHEN** the operator turns writable on for `blog` and confirms
- **THEN** `PUT /api/projects/{id}` is sent with `writable: true`
- **AND** `blog` shows `可寫` in the list

---
### Requirement: Memory by context

The global context SHALL list memories without a chat id, and a chat context SHALL list the memories of that chat id, marking thread-scoped ones with their thread. Adding a memory from a context SHALL use that context as its scope: no chat id for global, the chat id for a chat. The all-memories overview SHALL show each memory's context and SHALL open that context when selected. Deleting a memory SHALL require confirmation.

#### Scenario: Add memory in a chat

- **GIVEN** the operator is viewing chat `-456`
- **WHEN** the operator adds a memory
- **THEN** the created memory has chat id `-456`

#### Scenario: Add global memory

- **GIVEN** the operator is viewing the global context
- **WHEN** the operator adds a memory
- **THEN** the created memory has no chat id

---
### Requirement: Tool loading state

When a tool loads its data for the first time after being opened, the panel SHALL show, if the load has not finished within 300 milliseconds, an indeterminate native `progress` element labelled `載入中` with the text `載入中…`, and SHALL replace it with the content when the data arrives. A load that finishes within 300 milliseconds SHALL NOT show the indicator. Under `prefers-reduced-motion: reduce` the indicator SHALL NOT spin quickly.

#### Scenario: Slow load shows the indicator

- **GIVEN** `GET /api/schedules` takes 1 second
- **WHEN** the operator opens the Schedule tool
- **THEN** `載入中…` is shown after 300 milliseconds and disappears when the list is shown

#### Scenario: Fast load shows nothing

- **GIVEN** `GET /api/schedules` takes 100 milliseconds
- **WHEN** the operator opens the Schedule tool
- **THEN** `載入中…` is never shown

---
### Requirement: Tool load failure with retry

When a tool fails to load its data, the panel SHALL show a `role="alert"` block reading `無法載入<tool name>：<reason>` with a `重試` button, keeping any content already shown. `重試` SHALL run the tool's load again and SHALL remove the block when it succeeds. The tool names SHALL be `總覽`, `行事曆`, `收件匣`, `自動化`, `情境` and `設定`.

#### Scenario: Retry after failure

- **GIVEN** `GET /api/schedules` fails once and then succeeds
- **WHEN** the operator opens the Automation tool and selects `重試`
- **THEN** the block disappears and the schedule list is shown


<!-- @trace
source: automation-tab
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/followup/query/followup.go
  - application/followup/unit_test/fake/fake.go
  - application/todosync/dto/status.go
  - application/todosync/query/connector.go
  - application/todosync/unit_test/fake/fake.go
  - controllers/followup/controller.go
  - controllers/todosync/controller.go
  - database/repository/followup.go
  - database/repository/todo_sync.go
  - docs/design/frontend.md
  - domain/followup/followup.go
  - domain/todosync/sync.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/todosync/engine.go
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/schedule/automation.js
  - views/js/schedule/list.js
  - views/js/settings/actions.js
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
  - views/js/shell/nav.js
  - views/js/shell/page-state.js
  - views/js/shell/url.js
tests:
  - application/todosync/unit_test/query/connector_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/todo_sync_test.go
  - controllers/followup/controller_test.go
  - controllers/todosync/controller_test.go
  - database/repository/followup_test.go
  - database/repository/todo_sync_test.go
  - services/todosync/engine_test.go
-->

---
### Requirement: Service unreachable banner

When `GET /api/status` fails on two consecutive polls, the panel SHALL show below the top bar a full-width banner reading `無法連線到 telebrain，正在自動重試…` with the time of the last successful status in `scheduler.timezone` or the browser timezone, and a `立即重試` button that polls the status at once. When a status poll succeeds again the banner SHALL disappear, the panel SHALL announce `已重新連線` in a `role="status"` region, and the active tool SHALL reload its data. A single failed poll SHALL NOT show the banner.

#### Scenario: Service stops and recovers

- **GIVEN** the status succeeds and then fails twice
- **WHEN** the next status poll succeeds
- **THEN** the banner was shown after the second failure and disappears now
- **AND** `已重新連線` is announced and the active tool reloads

#### Scenario: One failure only

- **WHEN** a single status poll fails between two successes
- **THEN** no banner is shown

---
### Requirement: Empty date and time fields show Chinese placeholders

Every date, time and date-time input in the console, including inputs created by scripts, SHALL show a fixed Chinese placeholder while it is empty and not focused — `年/月/日` for a date, `年/月/日 --:--` for a date-time, and `--:--` for a time — instead of the browser's locale-dependent hint. When the input is focused or holds a value, the browser's own field format and picker SHALL be shown. The value format and the submitted data SHALL NOT change.

#### Scenario: Empty due date

- **WHEN** the todo editor opens for a todo without a due date
- **THEN** the due date field shows `年/月/日` and no `yyyy` or `dd` text is visible

#### Scenario: Filled field keeps the browser format

- **GIVEN** a date field with the value `2026-12-05`
- **WHEN** it is shown
- **THEN** the browser's date display is visible and the placeholder is hidden

#### Scenario: Script-created field

- **WHEN** the schedule rule editor creates a time field
- **THEN** that field shows `--:--` while empty

<!-- @trace
source: date-input-zh-placeholder
updated: 2026-12-02
code:
  - CHANGELOG.md
  - docs/design/frontend.md
  - scripts/test-views.cjs
  - views/css/shell.css
  - views/index.html
  - views/js/core/date-placeholder.js
-->

---
### Requirement: Automation tool groups schedules, followups and external sync

The top navigation SHALL show `自動化` in place of `排程`. The Automation tool SHALL show a side menu with `排程`, `追蹤事項` and `外部同步`, each with a status summary (number of schedules, number of active followups, number of connectors whose last sync failed) and a one-line description, and SHALL show the chosen section beside it. The schedule section SHALL keep the existing schedule list and detail and add filters for all, enabled and paused schedules. The followup section SHALL list followups by status (`進行中`, `已完成`, `已放棄`) with title, agent, project, next check time, attempt count and result summary, read-only. The external sync section SHALL hold the sync interval, the default connector, a run-now control, an add control that opens the connector dialog, and one card per connector showing whether it is enabled, the todo types it applies to, the last sync result, the options refresh time and the number of todos waiting for missing parameters; Settings SHALL no longer show the external sync section. A URL with `view=schedule` SHALL open the Automation tool on the schedule section.

#### Scenario: Old schedule link

- **WHEN** the operator opens `?view=schedule`
- **THEN** the Automation tool opens with the schedule section selected

#### Scenario: Followups by status

- **GIVEN** one active and one done followup
- **WHEN** the operator opens the followup section and chooses `已完成`
- **THEN** only the done followup is listed with its result summary

#### Scenario: Connector card shows a failure

- **GIVEN** a connector whose last sync failed with `金鑰無效` and two todos missing the `專案` parameter
- **WHEN** the operator opens the external sync section
- **THEN** that connector's card shows the failure and `2 筆待辦缺少參數「專案」`, and the side menu shows one error

#### Scenario: Settings no longer holds external sync

- **WHEN** the operator opens Settings
- **THEN** there is no external sync section

<!-- @trace
source: automation-tab
updated: 2026-12-02
code:
  - CHANGELOG.md
  - application/followup/query/followup.go
  - application/followup/unit_test/fake/fake.go
  - application/todosync/dto/status.go
  - application/todosync/query/connector.go
  - application/todosync/unit_test/fake/fake.go
  - controllers/followup/controller.go
  - controllers/todosync/controller.go
  - database/repository/followup.go
  - database/repository/todo_sync.go
  - docs/design/frontend.md
  - domain/followup/followup.go
  - domain/todosync/sync.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/todosync/engine.go
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/schedule/automation.js
  - views/js/schedule/list.js
  - views/js/settings/actions.js
  - views/js/settings/chat.js
  - views/js/settings/readfirst.js
  - views/js/settings/todo-sync.js
  - views/js/shell/nav.js
  - views/js/shell/page-state.js
  - views/js/shell/url.js
tests:
  - application/todosync/unit_test/query/connector_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/todo_sync_test.go
  - controllers/followup/controller_test.go
  - controllers/todosync/controller_test.go
  - database/repository/followup_test.go
  - database/repository/todo_sync_test.go
  - services/todosync/engine_test.go
-->

---
### Requirement: Memory editing uses a side drawer

On the console memory page, the edit button of a memory (pencil icon, accessible name and tooltip `編輯記憶`) and the add-memory button SHALL open a drawer from the right instead of expanding the memory list. The drawer SHALL hold the title, tag, content with a counter `N / 1200`, expiry with the `+1 週`, `+1 月` and `永久` shortcuts, the habit scope for habit memories, and the new-memory scope on the overview; its close button SHALL be the x icon, save SHALL show the save icon with `儲存`, and, when editing, delete SHALL show the trash icon with `刪除` and ask for confirmation. Saving and deleting SHALL use the existing memory APIs and field rules; content over 1200 characters SHALL disable saving. Closing with unsaved changes (close button, backdrop or Esc) SHALL first ask to discard them. Focus SHALL move into the drawer on open and back to the button that opened it on close.

#### Scenario: Edit a memory in the drawer

- **GIVEN** memory 40 titled `部署時間`
- **WHEN** the owner presses its edit button, changes the title to `v2.3 部署時間` and saves
- **THEN** the drawer closes, the list shows `v2.3 部署時間`, and focus returns to memory 40's edit button

#### Scenario: Add a memory with the same drawer

- **WHEN** the owner presses `新增記憶`, fills the content and saves
- **THEN** the memory is added and the list did not expand an inline editor

#### Scenario: Unsaved changes ask before closing

- **WHEN** the owner edits the content and presses Esc
- **THEN** a confirmation to discard appears, and cancelling keeps the drawer open with the edits

<!-- @trace
source: memory-edit-drawer
updated: 2026-12-08
code:
  - CHANGELOG.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/app.js
  - views/js/data/memory.js
-->