## ADDED Requirements

### Requirement: Settings navigation groups and effect labels

The settings side menu SHALL group sections as AI (`AI 總覽`, `AI Provider`, `Agent`, `大腦`), Telegram (`聊天`, `收件匣`), 待辦 (`待辦類型`) and 系統 (`連線與連接埠`, `排程器`, `日誌`), and SHALL mark a section that has unapplied changes. Each section heading SHALL state `立即生效` or `重啟後生效`. While changes that need a restart are unapplied, the page SHALL show a bar with `放棄` and `儲存並套用`. Every checkbox in settings SHALL be aligned to the right of its row.

#### Scenario: Unapplied brain change

- **WHEN** the operator changes the salutation in `大腦`
- **THEN** `大腦` in the menu shows a marker and the page shows the bar with `放棄` and `儲存並套用`

### Requirement: AI overview explains providers, agents and the brain

The settings SHALL offer `AI 總覽` showing three connected cards — AI Provider (count and install state of each), Agent (count) and 大腦 (current agent, model and salutation) — each linking to its section, followed by short answers to how to change the brain and how to use a new AI tool.

#### Scenario: Overview reflects install state

- **GIVEN** Claude Code is installed and Cursor is not
- **WHEN** the operator opens `AI 總覽`
- **THEN** the provider card shows Claude Code as installed and Cursor as not installed, and selecting `管理 AI Provider` opens that section

### Requirement: Brain section shows who answers and how

The brain section SHALL contain a card `誰當大腦` with default agent, model and effort, and a card `對話方式` with the salutation, the session reset after inactivity in plain words, and a control that opens the briefing editor. It SHALL NOT contain heartbeat settings, which belong to the Automation tool.

#### Scenario: Heartbeat moved

- **WHEN** the operator opens the brain section
- **THEN** no heartbeat field is shown, and the Automation tool's `心跳` section holds the heartbeat on/off, interval and active hours

### Requirement: Inbox settings edit watched chats in place

The inbox section SHALL have tabs `監聽的對話`, `摘要與保留` and `帳號連線`. When the user account is connected, `監聽的對話` SHALL list direct chats and groups with a search field, the number selected, a refresh control and the proactive advice switch, and each change SHALL save immediately through the inbox save API. When it is not connected, `帳號連線` SHALL offer `連接帳號`, opening a centered dialog with the steps `取得 API 金鑰`, `驗證碼`, `選對話`. When API credentials are already stored but the session is no longer valid, the section SHALL state that the account is disconnected and inbox collection is paused and SHALL offer `重新登入`, whose dialog skips the credential step, asks for the phone number, code and two-step password as needed, closes on success, and keeps the watched chats and advice setting; a `更換 API 金鑰` control SHALL reveal the credential fields.

#### Scenario: Add a watched group without a wizard

- **GIVEN** the account is connected
- **WHEN** the operator ticks the group `週末登山社`
- **THEN** it is saved immediately and the page stays on `監聽的對話`

#### Scenario: Re-login after the session expired

- **GIVEN** stored API credentials, three watched chats and an expired session
- **WHEN** the operator chooses `重新登入`, enters the phone number and code
- **THEN** no credential fields are asked, the dialog closes after login, and the three watched chats are unchanged

### Requirement: Setup wizard embeds the shared inbox connection

The first-run wizard's inbox step SHALL embed the same inbox connection component used by the settings dialog inside its step card, with the sub-steps `取得 API 金鑰`, `驗證碼`, `選對話`, `跳過` on the left and the primary action on the right, without opening a dialog.

#### Scenario: Wizard inbox step

- **WHEN** the wizard reaches the inbox step
- **THEN** the credential fields appear inside the step card under the sub-step bar and no dialog is opened

## MODIFIED Requirements

### Requirement: Settings page left navigation

When the Settings tool is active, the UI SHALL present the inner navigation sections in the list column of the list-detail layout, grouped under `AI`, `Telegram`, `待辦` and `系統`, in this order: `AI 總覽`, `AI Provider`, `Agent`, `大腦`, `聊天`, `收件匣`, `待辦類型`, `連線與連接埠`, `排程器`, `日誌`. The Chat section SHALL contain Telegram bot token, admin id, home group id, optional home thread id, and the allowlist editor. The Inbox section SHALL contain the tabs defined by the inbox requirement. The Brain section SHALL contain the cards defined by the brain requirement. The Agent section SHALL contain the agent catalog editor and SHALL NOT contain the model catalog. The AI Provider section SHALL contain the model catalog. The `連線與連接埠` section SHALL contain MCP host, MCP port, MCP token, database path and permissions. The `排程器` section SHALL contain the scheduler fields. The `日誌` section SHALL show the daily log tail, refreshed every 3000 milliseconds only while that section is visible. Opening the Settings tool without a section SHALL show the Chat section, and `section=whitelist` SHALL open the Inbox section. Save SHALL remain global to the configuration and SHALL appear in the bottom bar defined by the save bar requirement while there are unapplied changes. The Settings tool SHALL NOT show the page action row.

#### Scenario: First load shows Chat section

- **WHEN** the Settings tool becomes active without a section
- **THEN** the Chat section is visible and the other sections are not the active view

#### Scenario: Switching sections does not save

- **GIVEN** the operator has edited a field in Chat without saving
- **WHEN** the operator selects the Brain section
- **THEN** the Brain section becomes visible and the unsaved Chat edit remains in the page until it is saved and applied, discarded, or the page is reloaded

#### Scenario: AI Provider section is distinct from Agent

- **WHEN** the Settings tool is active
- **THEN** the inner navigation includes an AI Provider item distinct from Agent
- **AND** selecting AI Provider shows the model catalog
- **AND** selecting Agent does not show the model catalog

#### Scenario: Logs polling follows the section

- **GIVEN** the Logs section is visible
- **WHEN** the operator selects the Chat section
- **THEN** the page stops requesting `GET /api/logs`

#### Scenario: Old whitelist link opens the inbox

- **WHEN** the operator opens `/settings?section=whitelist`
- **THEN** the Inbox section is visible

#### Scenario: Save bar follows unapplied changes

- **GIVEN** there are no unapplied changes
- **WHEN** the operator changes a field
- **THEN** the bottom bar appears with `放棄` and `儲存並套用`

### Requirement: Settings group list

The Settings tool SHALL show a one-line summary of the current values for each group that has one, and SHALL mark a group with `未套用` when it has unsaved edits or when its saved changes are pending application in this tab. A search field SHALL filter the groups by group name, field name and collection item name (allowed chat label, agent name, model id), case-insensitively, and SHALL highlight the matching fields of the selected group. The detail column SHALL state how its changes take effect.

#### Scenario: Search a field

- **WHEN** the operator searches `摘要時間`
- **THEN** only the Inbox group is listed
- **AND** selecting it highlights the digest time field

#### Scenario: Unapplied marker

- **WHEN** the operator changes the admin id
- **THEN** the Chat group is marked `未套用`

### Requirement: Read-first settings rows

In the Chat, Inbox digest and retention, Brain and System groups, each single-value field SHALL first show its name and current value with an edit control, and SHALL show its input only after the operator selects edit. Confirming SHALL keep the new value as an unapplied edit; cancelling SHALL restore the value held before editing. A field that fails validation SHALL open in edit mode with its error. The bot token SHALL show `••••` followed by its hint and `已鎖定`, or `未設定` without a hint, and SHALL accept a new value only through a replace control that opens a password input. A secret that was not replaced SHALL be submitted as the mask placeholder. The user-client API hash SHALL NOT be a row; it is entered only in the inbox connection dialog.

#### Scenario: Edit and cancel

- **GIVEN** the admin id is `123`
- **WHEN** the operator edits it to `456` and cancels
- **THEN** the field shows `123` and there are no unapplied edits

#### Scenario: Replace the bot token

- **WHEN** the operator replaces the bot token and saves
- **THEN** the submitted `chat.token` is the new value

#### Scenario: Keep the bot token

- **WHEN** the operator saves without replacing the bot token
- **THEN** the submitted `chat.token` is the mask placeholder

### Requirement: Settings save bar and pending notice

While there are unsaved edits or saved changes that are not applied, the page SHALL show a bottom bar with the number of changed fields, `放棄` and `儲存並套用`. `儲存並套用` SHALL open a confirmation dialog that states the restart, the handling of new Telegram messages and the 60-second wait for running work, and SHALL save every group and then send the apply request only after confirmation. `放棄` SHALL restore every field to the saved value and close open edits. While `settings_pending_apply` is true, the bar SHALL say that saved changes take effect after a restart, naming the saved groups when this tab recorded them.

#### Scenario: Count changes across groups

- **WHEN** the operator changes one field in Chat and one in System
- **THEN** the bar shows 2 changes that are not applied

#### Scenario: Pending bar after reload

- **GIVEN** settings were saved and not applied
- **WHEN** the operator reloads the page
- **THEN** the bar is shown without group names

#### Scenario: Cancel apply

- **WHEN** the operator opens `儲存並套用` and cancels the dialog
- **THEN** neither a save nor an apply request is sent

### Requirement: Settings page manages inbox whitelist, digest times, and retention

The settings page SHALL let the operator view and edit the watched direct chats and groups through the inbox requirement, the digest clock times, and the retention day settings. The digest times and retention days SHALL be edited in the tab `摘要與保留` and saved with `儲存並套用`. The watched chats SHALL be picked from the chats of the connected account and saved immediately through the inbox save API into SQLite-backed storage, prefilling the display label from the dialog title when available.

#### Scenario: Digest times editable in UI

- **WHEN** the operator changes digest times on the settings page and saves and applies
- **THEN** a subsequent settings load shows the new times

#### Scenario: Chat picker requires a connected account

- **WHEN** the user client is not connected
- **THEN** `監聽的對話` offers `前往帳號連線` instead of the chat list
- **WHEN** the user client is connected
- **THEN** the operator can tick chats in the list

#### Scenario: Ticked chat keeps its title as label

- **WHEN** the user client is connected
- **AND** the operator ticks a chat that has a title
- **THEN** the saved whitelist entry includes that title as the display label

### Requirement: Settings page prefills stored user-client API credentials

When SQLite-backed settings already contain user-client `api_id` and `api_hash`, a re-login SHALL use them without asking the operator to retype them and SHALL NOT display the hash; the `api_hash` SHALL stay masked or already-set when the credential fields are shown by `更換 API 金鑰`, which starts the fields empty. The page SHALL NOT display the raw session secret.

#### Scenario: Re-login skips stored credentials

- **WHEN** settings contain a stored user-client api_id and api_hash
- **AND** the operator chooses `重新登入`
- **THEN** the dialog asks only for the phone number and code

#### Scenario: Masked api_hash keeps prior value on login start

- **WHEN** settings contain a stored user-client api_hash
- **AND** the operator starts login without typing a new hash
- **THEN** the login flow uses the previously stored api_hash

### Requirement: Settings page edits heartbeat settings

The Automation tool SHALL provide a `心跳` section with an enable toggle, an interval in minutes, and an optional active-hours field in `HH:MM-HH:MM` form. The section SHALL show the currently stored values on load and SHALL carry its own bar with `放棄` and `儲存並套用` that saves all settings. Invalid values SHALL be reported using the page's existing field-error display and SHALL NOT be saved.

#### Scenario: Stored values are shown

- **GIVEN** stored heartbeat settings are enabled, interval 15, active hours `08:00-23:00`
- **WHEN** the operator opens `心跳` in the Automation tool
- **THEN** the section shows enabled, 15, and `08:00-23:00`

#### Scenario: Enabling the heartbeat persists

- **WHEN** the user turns on the toggle and chooses `儲存並套用`
- **THEN** the stored `heartbeat_enabled` becomes true

#### Scenario: Malformed active hours are reported

- **WHEN** the user enters `25:00-26:00` as active hours and chooses `儲存並套用`
- **THEN** the page reports a field error and nothing is saved

### Requirement: Settings UI can edit the brain briefing template

The Settings page Brain section SHALL include a control that opens a dialog with a multi-line editor for the brain briefing template. The editor SHALL load the current stored value (empty when the database value is NULL). Saving an empty value SHALL clear the stored template (persist NULL). The editor's help text SHALL state that an empty value uses the built-in default and that `{{agents}}` is the agent-list placeholder and `{{operator}}` is the operator-salutation placeholder. The page SHALL NOT claim that saving immediately rebriefs an already-open session.

#### Scenario: Brain section opens the briefing editor

- **WHEN** the operator opens the Brain section and chooses the briefing control
- **THEN** a dialog shows a multi-line field for the briefing template

#### Scenario: Empty briefing save clears stored template

- **WHEN** the operator saves an empty briefing field
- **THEN** the persisted `brain_briefing` value is NULL

### Requirement: Agent list

The Agent section SHALL show a searchable list in a fixed-height scrolling frame. Each agent SHALL show its name, profile and model, `good_at` text and enabled state, and SHALL expand to offer edit, enable or disable, and delete. Search SHALL match name and `good_at` text case-insensitively. Adding an agent SHALL open an empty editor at the top of the list. Deleting SHALL require confirmation in a dialog that names the agent and offers disabling instead. The section SHALL state that changes take effect on the next session after they are applied.

#### Scenario: Search by skill

- **GIVEN** agents `審查` with `good_at` `code review` and `翻譯` with `good_at` `中英翻譯`
- **WHEN** the operator searches `review`
- **THEN** only `審查` is listed

#### Scenario: Disable instead of delete

- **WHEN** the operator deletes `審查` and chooses to disable instead
- **THEN** `審查` remains and is disabled as an unapplied edit

## REMOVED Requirements

### Requirement: Inbox whitelist group

**Reason**: The separate Inbox Whitelist section is replaced by the `監聽的對話` tab of the Inbox section, where chats are ticked in place and saved immediately.

**Migration**: See the requirement "Inbox settings edit watched chats in place"; `section=whitelist` opens the Inbox section.

### Requirement: Personal account row

**Reason**: The connection state moves to the `帳號連線` tab and its connect and re-login dialog.

**Migration**: See the requirement "Inbox settings edit watched chats in place".
