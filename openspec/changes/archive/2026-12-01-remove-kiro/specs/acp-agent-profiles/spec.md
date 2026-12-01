## MODIFIED Requirements

### Requirement: Profile owns auth, resume, and mode mapping

Each profile SHALL declare: whether `authenticate` runs after `initialize` (and which method id), how `Auto` and `Bypass` map to ACP mode ids, and which resume RPC to call (`resume_session` vs the Cursor `session/load` equivalent exposed by the SDK). When a profile has no distinct Auto ACP mode id, its Auto mapping SHALL use the same mode id as Bypass. The backend SHALL NOT hard-code Claude-only values outside the Claude profile.

#### Scenario: Cursor profile authenticates before new session

- **WHEN** a session is opened with the Cursor profile and the agent advertises `cursor_login`
- **THEN** the backend calls authenticate with method id `cursor_login` before `session/new` (or equivalent)

#### Scenario: Claude profile does not call authenticate

- **WHEN** a session is opened with the Claude Code profile
- **THEN** the backend does not call authenticate after initialize

### Requirement: Profile owns agent CLI skip-permission spawn args

Each agent profile SHALL build spawn argv from the configured base args and the requested `SessionMode`. For `Bypass`, Claude Code SHALL ensure `--permission-mode bypassPermissions`, Cursor SHALL ensure `--force`, and Codex SHALL ensure `--yolo`. For `Auto`, each profile SHALL apply its own Auto spawn policy; when the profile has no distinct Auto CLI behavior, it SHALL use the same skip-permission argv rules as `Bypass`. If the configured base args already contain the same flag tokens, the profile SHALL NOT duplicate them. Antigravity is out of scope until a profile exists.

#### Scenario: Bypass adds Codex yolo

- **WHEN** a Codex profile session is spawned with `SessionMode::Bypass`
- **THEN** the argv includes `--yolo`

#### Scenario: Duplicate flags are not appended twice

- **WHEN** the configured base args already include a profile's skip-permission flag token and mode is `Bypass`
- **THEN** spawn argv still contains that token only once

##### Example: Codex base already skips permissions

- **GIVEN** Codex base args are `["--yolo"]`
- **WHEN** spawn argv is built for `Bypass`
- **THEN** `--yolo` appears exactly once in the argv

#### Scenario: Profile without distinct Auto matches Bypass spawn

- **WHEN** a profile has no distinct Auto CLI policy and a session is spawned with `SessionMode::Auto`
- **THEN** the skip-permission portion of argv matches that profile's `Bypass` spawn rules

### Requirement: Profile owns default command and base args

Each known kind SHALL declare a default spawn command and default base args. When a provider's command is empty, spawn SHALL use that kind's default command. When a provider's args are null, spawn SHALL use that kind's default base args. When a provider's args are set, including an empty list, spawn SHALL use them. When a provider's command is non-empty, spawn SHALL use that command. Windows path resolution for `.cmd` / `.exe` SHALL still apply to the resolved command string.

#### Scenario: Empty command and null args use kind defaults

- **WHEN** an agent uses a `cursor` provider with empty command and null args
- **THEN** spawn uses command `agent` and base args `["acp"]`

##### Example: kind defaults

| kind | default command | default args |
| --- | --- | --- |
| claude-code | claude-agent-acp | ["--allowedTools", "mcp__*"] |
| cursor | agent | ["acp"] |
| codex | codex | [] |
| agy | agy | ["acp"] |

#### Scenario: Explicit command overrides the kind default

- **WHEN** an agent uses a `cursor` provider with command `agent.exe` and null args
- **THEN** spawn uses command `agent.exe`
- **AND** args still default to `["acp"]`

#### Scenario: Explicit empty args are not replaced by kind defaults

- **WHEN** an agent uses a `cursor` provider with command `agent` and args `[]`
- **THEN** spawn base args are empty before profile skip-permission flags are applied

### Requirement: Profile owns model list

Each known agent profile SHALL expose a model list. Profiles that have a non-interactive vendor CLI list command SHALL spawn that command using the given command binary and parse model ids from its output. The Claude Code profile SHALL NOT spawn a CLI to list models; its list SHALL come from the seeder catalog. A parse or spawn failure SHALL return an error to the caller and SHALL NOT invent a list.

#### Scenario: Claude Code does not spawn a list CLI

- **WHEN** `list_models` runs for the claude-code profile
- **THEN** the implementation does not require a vendor `model list` subprocess to succeed
- **AND** the returned ids include the seeder ids such as `haiku` and `opus`
