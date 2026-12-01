## ADDED Requirements

### Requirement: Brain profile detection API

The system SHALL expose `GET /settings/api/setup/agents` under the same same-origin check as the settings API, in both setup mode and running mode. The response SHALL list the profiles `claude-code`, `cursor`, `agy`, `kiro` and `codex`, each with its default command, whether that command is found on PATH, and whether the profile supports untrusted inbox content (false for `kiro` and `codex`). Detection SHALL NOT start the command.

#### Scenario: Installed and missing profiles

- **GIVEN** `claude-agent-acp` is on PATH and `kiro-cli` is not
- **WHEN** the console requests `GET /settings/api/setup/agents`
- **THEN** `claude-code` is reported installed with inbox support true
- **AND** `kiro` is reported not installed with inbox support false

### Requirement: Brain handshake API

The system SHALL expose `POST /settings/api/setup/agents/check` accepting a `profile`, in both setup mode and running mode. It SHALL start the profile's default command, complete the protocol initialization (ACP `initialize` for ACP profiles; a version query for `codex`), stop the process, and return success or a failure reason. It SHALL NOT open a session, send a prompt or consume model quota. It SHALL time out after 20 seconds and stop the process. An unknown profile SHALL be rejected with HTTP 400.

#### Scenario: Handshake succeeds

- **GIVEN** the `claude-code` command is installed
- **WHEN** the console checks `claude-code`
- **THEN** the response reports success and no prompt was sent

#### Scenario: Command missing

- **WHEN** the console checks a profile whose command is not on PATH
- **THEN** the response reports failure with a reason naming the missing command

#### Scenario: Handshake times out

- **GIVEN** the command does not answer initialization
- **WHEN** 20 seconds pass
- **THEN** the response reports a timeout and the process is stopped

### Requirement: Brain selection step

The first-run setup SHALL begin with a brain selection step that lists the five profiles with their installed state. A profile that is not installed SHALL expand into installation instructions of three to five steps with copyable commands and a link to the official documentation, and SHALL offer a re-check control. Selecting an installed profile SHALL run the handshake automatically and show its result; a failed handshake SHALL show the reason and SHALL NOT block the next step. Profiles without inbox support SHALL show that the inbox's proactive advice, classification and discussion are unavailable with them. The step SHALL NOT ask for a model or effort; saving SHALL store the selected profile as the brain agent with no model and no effort. The step SHALL NOT install anything.

#### Scenario: Missing brain shows instructions

- **GIVEN** `cursor` is not installed
- **WHEN** the operator selects `cursor`
- **THEN** installation steps with copyable commands and an official link are shown, with a re-check control

#### Scenario: Failed handshake does not block

- **GIVEN** the selected profile is installed but its handshake fails
- **WHEN** the result is shown
- **THEN** the failure reason is visible and the operator can continue to the bot token step

#### Scenario: Limited profile is labelled

- **WHEN** the step lists `codex`
- **THEN** it states that inbox proactive advice, classification and discussion are unavailable with it
