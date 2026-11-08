## ADDED Requirements

### Requirement: Allowed chat list

The Chat section SHALL list allowed chats below its single-value fields. Each collapsed chat SHALL show its label, chat id, number of user ids and topic summary, and SHALL open its fields only after the operator selects edit. A new chat SHALL open expanded. When the allowlist is empty the section SHALL show one blank expanded row. Deleting a chat SHALL require confirmation in a dialog that names the chat. A chat with a validation error SHALL open expanded.

#### Scenario: Collapsed summary

- **GIVEN** an allowed chat labelled `工作群` with chat id `-456`, two user ids and topics `null, 42`
- **WHEN** the Chat section renders
- **THEN** the collapsed row shows `工作群`, `-456`, `2 位使用者` and the topics

#### Scenario: Cancel deletion

- **WHEN** the operator deletes `工作群` and cancels the dialog
- **THEN** the chat remains and there are no unsaved edits

### Requirement: Inbox whitelist group

The Inbox Whitelist section SHALL show direct-message and group tabs with their entry counts, the entries of the selected tab, and recent dialogs of the same kind that are not yet whitelisted. Adding a recent dialog SHALL add it to the selected tab, mark it as newly added and remove it from the recent list. Removing an entry SHALL mark the whitelist as unsaved. When the user client is not connected, the recent list SHALL show the existing hint. The Inbox Rules section SHALL link to the Inbox Whitelist section. Opening `section=whitelist` SHALL show the Inbox Whitelist section.

#### Scenario: Add from recent dialogs

- **GIVEN** a recent group dialog `讀書會` that is not whitelisted
- **WHEN** the operator selects the group tab and adds `讀書會`
- **THEN** `讀書會` appears in the group list marked as newly added
- **AND** it no longer appears in the recent list

### Requirement: Agent list

The Agent section SHALL show a searchable list in a fixed-height scrolling frame. Each agent SHALL show its name, profile and model, `good_at` text and enabled state, and SHALL expand to offer edit, enable or disable, and delete. Search SHALL match name and `good_at` text case-insensitively. Adding an agent SHALL open an empty editor at the top of the list. Deleting SHALL require confirmation in a dialog that names the agent and offers disabling instead. The section SHALL state that changes take effect on the next session after saving.

#### Scenario: Search by skill

- **GIVEN** agents `審查` with `good_at` `code review` and `翻譯` with `good_at` `中英翻譯`
- **WHEN** the operator searches `review`
- **THEN** only `審查` is listed

#### Scenario: Disable instead of delete

- **WHEN** the operator deletes `審查` and chooses to disable instead
- **THEN** `審查` remains and is disabled as an unsaved edit

### Requirement: Personal account row

The Inbox Rules section SHALL show the user-client connection state as a read-first row with the values connected, needs re-login, or not configured. Selecting login or re-login SHALL reveal the existing login steps, and completing or cancelling login SHALL collapse them.

#### Scenario: Connected account

- **GIVEN** the user client is connected
- **WHEN** the Inbox Rules section renders
- **THEN** the personal account row shows that it is connected and the login steps are hidden

### Requirement: Shared confirmation dialog

Delete actions in the Settings tool and the apply action SHALL confirm through one accessible dialog with `role="alertdialog"`. The dialog SHALL move focus inside when opened, SHALL close on Escape and SHALL return focus to the control that opened it.

#### Scenario: Escape returns focus

- **WHEN** the operator opens the delete dialog for an agent and presses Escape
- **THEN** the dialog closes and focus returns to that agent's delete control

## MODIFIED Requirements

### Requirement: Settings page left navigation

When the Settings tool is active, the UI SHALL present exactly eight inner navigation sections in the list column of the list-detail layout in this order: Chat, Inbox Rules, Inbox Whitelist, Brain, Agent, Models, System, and Logs. The Chat section SHALL contain Telegram bot token, admin id, home group id, optional home thread id, and the allowlist editor. The Inbox Rules section SHALL contain the existing inbox settings except the whitelist, which SHALL be in the Inbox Whitelist section. The Brain section SHALL contain brain agent, model, effort, and session reset hours. The Agent section SHALL contain the agent catalog editor and SHALL NOT contain the model catalog. The Models section SHALL contain the model catalog. The System section SHALL contain MCP host, MCP port, MCP token, database path, scheduler fields, and permissions. The Logs section SHALL show the daily log tail, refreshed every 3000 milliseconds only while that section is visible. Opening the Settings tool without a section SHALL show the Chat section. Save SHALL remain global to the configuration and SHALL appear in the save bar of the detail column while there are unsaved edits. Apply SHALL appear in the pending notice of the list column while saved changes are pending application. The Settings tool SHALL NOT show the page action row.

#### Scenario: First load shows Chat section

- **WHEN** the Settings tool becomes active without a section
- **THEN** the Chat section is visible and the other seven sections are not the active view

#### Scenario: Switching sections does not save

- **GIVEN** the operator has edited a field in Chat without saving
- **WHEN** the operator selects the Brain section
- **THEN** the Brain section becomes visible and the unsaved Chat edit remains in the page until Save or a full reload

#### Scenario: Models section is a distinct inner nav item

- **WHEN** the Settings tool is active
- **THEN** the inner navigation includes a Models item distinct from Agent
- **AND** selecting Models shows the model catalog
- **AND** selecting Agent does not show the model catalog

#### Scenario: Logs polling follows the section

- **GIVEN** the Logs section is visible
- **WHEN** the operator selects the Chat section
- **THEN** the page stops requesting `GET /api/logs`

#### Scenario: Save bar follows unsaved edits

- **GIVEN** there are no unsaved edits
- **WHEN** the operator changes a field
- **THEN** the save bar appears in the detail column with Save

### Requirement: Settings group list

The Settings tool SHALL list its groups under the headings Telegram (Chat, Inbox Rules, Inbox Whitelist), Brain and Agent (Brain, Agent, Models) and System (System, Logs). Each group SHALL show a one-line summary of its current values, `未儲存` when it has unsaved edits, and otherwise `待套用` when its saved changes are pending application in this tab. A search field SHALL filter the groups by group name, field name and collection item name (allowed chat label, agent name, model id), case-insensitively, and SHALL highlight the matching fields of the selected group. The detail column SHALL state how its changes take effect.

#### Scenario: Search a field

- **WHEN** the operator searches `摘要時間`
- **THEN** only the Inbox Rules group is listed
- **AND** selecting it highlights the digest time field

#### Scenario: Unsaved badge

- **WHEN** the operator changes the admin id
- **THEN** the Chat group shows `未儲存`

### Requirement: Model catalog view in Models section

The Models section SHALL show one tab per known profile (`claude-code`, `cursor`, `kiro`, `codex`, `agy`), each labelled with its enabled count once loaded. The `claude-code` tab SHALL load its cached list automatically (`GET /api/models?profile=claude-code`, no `refresh`) whenever the Models section becomes active. Every other profile SHALL NOT fetch until the operator activates its refresh control, which requests `GET /api/models?profile=<name>&refresh=1`. While a refresh request is in flight, the refresh control SHALL be disabled and SHALL show a loading state. Each tab SHALL offer a search field, a show-all toggle and a summary of enabled and total models. By default the list SHALL show enabled models only; with show-all on or a non-empty search it SHALL show every matching model, marking disabled ones as disabled. Toggling a model's checkbox SHALL call `PUT /api/models/toggle` for that `(profile, model_id)`; on success the row SHALL briefly show `已生效`, and on failure the checkbox SHALL revert to its prior state and an error SHALL be shown. When a refresh request fails, the tab SHALL keep showing its previous list and SHALL display the error text.

#### Scenario: Opening Models section loads Claude Code list automatically

- **WHEN** the operator opens the Models section
- **THEN** the `claude-code` tab's model list is populated without the operator clicking anything

#### Scenario: CLI-backed profile starts empty

- **WHEN** the operator opens the `kiro` tab before refreshing it
- **THEN** the tab shows a not-yet-loaded state
- **AND** no `refresh=1` request has been made for `kiro`

#### Scenario: Opening Agent section does not show the catalog

- **WHEN** the operator opens the Agent section
- **THEN** the model catalog is not visible in that section

#### Scenario: Refresh button shows loading state

- **WHEN** the operator activates the `kiro` refresh control
- **THEN** that control is disabled and shows a loading indication until the request completes

#### Scenario: Failed refresh keeps the previous list

- **GIVEN** the `kiro` tab already shows a list from a prior successful refresh
- **WHEN** the operator refreshes again and the request fails
- **THEN** the tab still shows the previously loaded list
- **AND** an error message from the response is shown

#### Scenario: Enabled models by default

- **GIVEN** the `kiro` list has one enabled and one disabled model
- **WHEN** the tab renders with show-all off and an empty search
- **THEN** only the enabled model is listed
- **WHEN** the operator turns show-all on
- **THEN** both are listed and the disabled one is marked disabled

#### Scenario: Toggling a checkbox updates enabled state

- **WHEN** the operator unchecks a model row's enabled checkbox
- **THEN** the page sends `PUT /api/models/toggle` with that row's profile, model id, and `enabled: false`
- **AND** on success the row shows `已生效`

#### Scenario: Failed toggle reverts the checkbox

- **WHEN** the operator toggles a checkbox and the toggle request fails
- **THEN** the checkbox reverts to its state before the click
- **AND** an error is shown
