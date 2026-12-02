## ADDED Requirements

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


## MODIFIED Requirements

### Requirement: Top navigation bar

The control panel SHALL show a top bar on every tool containing, in order, the `telebrain` brand, the tool navigation, and a right-aligned group holding the status region and the brain indicator. The tool navigation SHALL list Overview, Calendar, Inbox, Automation, Context and Settings in that order, labelled `總覽`, `行事曆`, `收件匣`, `自動化`, `情境` and `設定`; the Inbox item SHALL show the pending count from `GET /api/inbox` as a badge when it is above zero and SHALL show no badge when it is zero or the inbox is not enabled; and SHALL mark the active tool with `aria-current="page"`. The top bar SHALL NOT scroll with tool content. The brain indicator SHALL read `大腦 <agent> · <model>`. The top bar SHALL wrap its items rather than clip or overflow horizontally at narrow widths.

#### Scenario: Active tool is marked

- **WHEN** the operator selects the Automation tool
- **THEN** the Automation navigation item has `aria-current="page"`
- **AND** no other navigation item has `aria-current`

### Requirement: Tool load failure with retry

When a tool fails to load its data, the panel SHALL show a `role="alert"` block reading `無法載入<tool name>：<reason>` with a `重試` button, keeping any content already shown. `重試` SHALL run the tool's load again and SHALL remove the block when it succeeds. The tool names SHALL be `總覽`, `行事曆`, `收件匣`, `自動化`, `情境` and `設定`.

#### Scenario: Retry after failure

- **GIVEN** `GET /api/schedules` fails once and then succeeds
- **WHEN** the operator opens the Automation tool and selects `重試`
- **THEN** the block disappears and the schedule list is shown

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
