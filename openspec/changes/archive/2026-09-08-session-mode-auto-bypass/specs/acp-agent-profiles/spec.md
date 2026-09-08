## MODIFIED Requirements

### Requirement: ACP backend applies a named agent profile

The ACP backend SHALL accept a named agent profile when constructed, and SHALL apply that profile's protocol quirks during session open and resume. Profiles that are not Cursor-specific SHALL preserve Claude Code ACP behavior for mode ids owned by the Claude profile, lack of authenticate, and permission option selection, except that session modes SHALL be `Auto` and `Bypass` as mapped by that profile.

#### Scenario: Default or Claude profile maps Auto and Bypass mode ids

- **WHEN** a session is opened with the Claude Code profile
- **THEN** the backend sets session mode using the Claude profile's `mode_id` for the requested `SessionMode` (`Auto` or `Bypass`)

##### Example: Claude Auto mode mapping

- **GIVEN** profile is Claude Code
- **WHEN** `open_session` is called with mode `Auto`
- **THEN** `set_session_mode` is invoked with the Claude profile's Auto mode id

#### Scenario: Unknown profile fails fast at construction or config load

- **WHEN** configuration references an agent profile name that telebrain does not define
- **THEN** startup or backend construction fails with an error that names the unknown profile and the known profiles

### Requirement: Profile owns auth, resume, and mode mapping

Each profile SHALL declare: whether `authenticate` runs after `initialize` (and which method id), how `Auto` and `Bypass` map to ACP mode ids, and which resume RPC to call (`resume_session` vs Cursor/Kiro `session/load` equivalent exposed by the SDK). When a profile has no distinct Auto ACP mode id, its Auto mapping SHALL use the same mode id as Bypass. The backend SHALL NOT hard-code Claude-only values outside the Claude profile.

#### Scenario: Cursor profile authenticates before new session

- **WHEN** a session is opened with the Cursor profile and the agent advertises `cursor_login`
- **THEN** the backend calls authenticate with method id `cursor_login` before `session/new` (or equivalent)

#### Scenario: Claude profile does not call authenticate

- **WHEN** a session is opened with the Claude Code profile
- **THEN** the backend does not call authenticate after initialize

#### Scenario: Kiro profile does not call authenticate

- **WHEN** a session is opened with the Kiro profile
- **THEN** the backend does not call authenticate after initialize, because Kiro authenticates out-of-band via `kiro-cli login` and its `initialize` response advertises no auth methods when already logged in

#### Scenario: Kiro profile maps Auto and Bypass to Kiro mode ids

- **WHEN** a session is opened with the Kiro profile
- **THEN** the backend sets session mode using the Kiro profile's mode ids for `Auto` and `Bypass` (when Kiro has no distinct Auto id, Auto SHALL use the same mode id as Bypass)

#### Scenario: Kiro profile resumes via load_session

- **WHEN** a session is resumed with the Kiro profile
- **THEN** the backend calls the connection's `load_session` method, matching Kiro's advertised `agentCapabilities.loadSession` support

### Requirement: Profile owns agent CLI skip-permission spawn args

Each agent profile SHALL build spawn argv from the configured base args and the requested `SessionMode`. For `Bypass`, Claude Code SHALL ensure `--permission-mode bypassPermissions`, Cursor SHALL ensure `--force`, Codex SHALL ensure `--yolo`, and Kiro SHALL ensure `--trust-all-tools`. For `Auto`, each profile SHALL apply its own Auto spawn policy; when the profile has no distinct Auto CLI behavior, it SHALL use the same skip-permission argv rules as `Bypass`. If the configured base args already contain the same flag tokens, the profile SHALL NOT duplicate them. Antigravity is out of scope until a profile exists.

#### Scenario: Bypass adds Kiro trust-all-tools

- **WHEN** a Kiro profile session is spawned with `SessionMode::Bypass`
- **THEN** the argv includes `--trust-all-tools` after the base args

#### Scenario: Bypass adds Codex yolo

- **WHEN** a Codex profile session is spawned with `SessionMode::Bypass`
- **THEN** the argv includes `--yolo`

#### Scenario: Duplicate flags are not appended twice

- **WHEN** the configured base args already include a profile's skip-permission flag token and mode is `Bypass`
- **THEN** spawn argv still contains that token only once

##### Example: Kiro base already trusts tools

- **GIVEN** Kiro base args are `["acp", "--trust-all-tools"]`
- **WHEN** spawn argv is built for `Bypass`
- **THEN** `--trust-all-tools` appears exactly once in the argv

#### Scenario: Profile without distinct Auto matches Bypass spawn

- **WHEN** a profile has no distinct Auto CLI policy and a session is spawned with `SessionMode::Auto`
- **THEN** the skip-permission portion of argv matches that profile's `Bypass` spawn rules
