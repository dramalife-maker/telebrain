## Purpose

Let the operator name the assistant shown in the console and in the messages telebrain sends, with `助理` as the default.

## ADDED Requirements

### Requirement: Assistant display name setting

The setting `brain.display_name` SHALL hold the name of the assistant shown to the operator. It SHALL be stored in `app_settings`, returned and accepted by `GET`/`PUT /settings/api/config`, trimmed of surrounding whitespace, and limited to 20 characters; a longer value SHALL be refused with a field error. When it is missing or blank the name SHALL be `助理`. A `PUT` that omits it SHALL keep the stored value. The settings page SHALL edit it in the section titled `助理` with the label `顯示名稱`.

#### Scenario: Default name

- **GIVEN** a database without `brain.display_name`
- **WHEN** the console loads the settings
- **THEN** the display name is `助理`

#### Scenario: Too long

- **WHEN** the operator saves a display name of 21 characters
- **THEN** the save is refused with a field error on the display name

### Requirement: Operator-facing text uses the display name

Every text that the console shows or that telebrain itself sends to Telegram and that refers to the assistant SHALL use the display name where it used `大腦`, including the header label, the startup greeting, status and error messages. Text that does not contain `大腦`, such as the thinking placeholder, SHALL stay unchanged. Where another requirement specifies operator-facing text containing `大腦`, the system SHALL show the display name in its place. The title of the settings navigation section SHALL stay `助理` regardless of the display name. Text sent to an agent, such as prompts, briefings and MCP tool descriptions, SHALL NOT change and SHALL NOT include the display name. The console SHALL show a new display name after it is saved without reloading the page.

#### Scenario: Custom name in the header

- **GIVEN** the display name is `小美`
- **WHEN** the operator opens the console
- **THEN** the header shows `小美` with the agent and model where it showed `大腦`

#### Scenario: Startup greeting

- **GIVEN** the display name is `小美`
- **WHEN** telebrain starts and greets in Telegram
- **THEN** the greeting says `小美` where it said `大腦`

#### Scenario: Settings section keeps its title

- **GIVEN** the display name is `小美`
- **WHEN** the operator opens the settings page
- **THEN** the navigation section is titled `助理`

#### Scenario: Agents do not learn the name

- **GIVEN** the display name is `小美`
- **WHEN** a new brain session is opened
- **THEN** no prompt sent to the agent contains `小美`
