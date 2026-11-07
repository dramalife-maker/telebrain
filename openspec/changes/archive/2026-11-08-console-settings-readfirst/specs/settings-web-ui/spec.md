## ADDED Requirements

### Requirement: Secret hints in the config response

`GET /settings/api/config` SHALL include `secret_hints` with the keys `chat.token`, `inbox.user_client_api_hash` and `inbox.todo_mcp_token`. When `source` is `store`, each value SHALL be the last four characters of the stored secret when the secret has at least eight characters, and null otherwise. When `source` is `template`, every value SHALL be null. The response SHALL NOT contain any secret in full and SHALL NOT include a hint for the MCP token.

#### Scenario: Stored bot token

- **GIVEN** the stored bot token is `123456:ABCDEFa1B2`
- **WHEN** the panel requests `GET /settings/api/config`
- **THEN** `secret_hints["chat.token"]` is `a1B2`
- **AND** the response body does not contain `123456:ABCDEFa1B2`

##### Example: hint values

| Stored value | Hint |
| ------------ | ---- |
| empty | null |
| `abc1234` | null |
| `abcd1234` | `1234` |

### Requirement: Settings group list

The Settings tool SHALL list its groups under the headings Telegram (Chat, Inbox Rules), Brain and Agent (Brain, Agent, Models) and System (System, Logs). Each group SHALL show a one-line summary of its current values, `未儲存` when it has unsaved edits, and otherwise `待套用` when its saved changes are pending application in this tab. A search field SHALL filter the groups by group name and field name, case-insensitively, and SHALL highlight the matching fields of the selected group. The detail column SHALL state how its changes take effect.

#### Scenario: Search a field

- **WHEN** the operator searches `摘要時間`
- **THEN** only the Inbox Rules group is listed
- **AND** selecting it highlights the digest time field

#### Scenario: Unsaved badge

- **WHEN** the operator changes the admin id
- **THEN** the Chat group shows `未儲存`

### Requirement: Read-first settings rows

In the Chat, Inbox Rules, Brain and System groups, each single-value field SHALL first show its name and current value with an edit control, and SHALL show its input only after the operator selects edit. Confirming SHALL keep the new value as an unsaved edit; cancelling SHALL restore the value held before editing. A field that fails validation SHALL open in edit mode with its error. The bot token, the user-client API hash and the todo destination token SHALL show `••••` followed by their hint and `已鎖定`, or `未設定` without a hint, and SHALL accept a new value only through a replace control that opens a password input. A secret that was not replaced SHALL be submitted as the mask placeholder.

#### Scenario: Edit and cancel

- **GIVEN** the admin id is `123`
- **WHEN** the operator edits it to `456` and cancels
- **THEN** the field shows `123` and there are no unsaved edits

#### Scenario: Replace the bot token

- **WHEN** the operator replaces the bot token and saves
- **THEN** the submitted `chat.token` is the new value

#### Scenario: Keep the bot token

- **WHEN** the operator saves without replacing the bot token
- **THEN** the submitted `chat.token` is the mask placeholder

### Requirement: Settings save bar and pending notice

While there are unsaved edits, the detail column SHALL show the number of changed fields with Discard and Save. Save SHALL save every group. Discard SHALL restore every field to the saved value and close open edits. While `settings_pending_apply` is true, the list column SHALL show that saved changes take effect after a restart, naming the saved groups when this tab recorded them, with an Apply control. Apply SHALL open a confirmation dialog that states the restart, the handling of new Telegram messages and the 60-second wait for running work, and SHALL send the apply request only after confirmation.

#### Scenario: Count changes across groups

- **WHEN** the operator changes one field in Chat and one in System
- **THEN** the save bar shows 2 unsaved changes

#### Scenario: Pending notice after reload

- **GIVEN** settings were saved and not applied
- **WHEN** the operator reloads the page
- **THEN** the pending notice is shown without group names

#### Scenario: Cancel apply

- **WHEN** the operator opens Apply and cancels the dialog
- **THEN** no apply request is sent

## MODIFIED Requirements

### Requirement: Settings page left navigation

When the Settings tool is active, the UI SHALL present exactly seven inner navigation sections in the list column of the list-detail layout in this order: Chat, Inbox Rules, Brain, Agent, Models, System, and Logs. The Chat section SHALL contain Telegram bot token, admin id, home group id, optional home thread id, and the allowlist editor. The Inbox Rules section SHALL contain the existing inbox settings. The Brain section SHALL contain brain agent, model, effort, and session reset hours. The Agent section SHALL contain the agent catalog editor and SHALL NOT contain the model catalog. The Models section SHALL contain the model catalog. The System section SHALL contain MCP host, MCP port, MCP token, database path, scheduler fields, and permissions. The Logs section SHALL show the daily log tail, refreshed every 3000 milliseconds only while that section is visible. Opening the Settings tool without a section SHALL show the Chat section. Save SHALL remain global to the configuration and SHALL appear in the save bar of the detail column while there are unsaved edits. Apply SHALL appear in the pending notice of the list column while saved changes are pending application. The Settings tool SHALL NOT show the page action row.

#### Scenario: First load shows Chat section

- **WHEN** the Settings tool becomes active without a section
- **THEN** the Chat section is visible and the other six sections are not the active view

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
