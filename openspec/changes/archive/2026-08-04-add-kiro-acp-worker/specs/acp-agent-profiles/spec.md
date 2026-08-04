## MODIFIED Requirements

### Requirement: Profile owns auth, resume, and mode mapping

Each profile SHALL declare: whether `authenticate` runs after `initialize` (and which method id), how ask/plan map to ACP mode ids, and which resume RPC to call (`resume_session` vs Cursor/Kiro `session/load` equivalent exposed by the SDK). The backend SHALL NOT hard-code Claude-only values outside the Claude profile.

#### Scenario: Cursor profile authenticates before new session

- **WHEN** a session is opened with the Cursor profile and the agent advertises `cursor_login`
- **THEN** the backend calls authenticate with method id `cursor_login` before `session/new` (or equivalent)

#### Scenario: Claude profile does not call authenticate

- **WHEN** a session is opened with the Claude Code profile
- **THEN** the backend does not call authenticate after initialize

#### Scenario: Kiro profile does not call authenticate

- **WHEN** a session is opened with the Kiro profile
- **THEN** the backend does not call authenticate after initialize, because Kiro authenticates out-of-band via `kiro-cli login` and its `initialize` response advertises no auth methods when already logged in

#### Scenario: Kiro profile maps ask/plan to Kiro mode ids

- **WHEN** a session is opened with the Kiro profile
- **THEN** the backend sets session mode using mode id `kiro_default` for ask and `kiro_planner` for plan

#### Scenario: Kiro profile resumes via load_session

- **WHEN** a session is resumed with the Kiro profile
- **THEN** the backend calls the connection's `load_session` method, matching Kiro's advertised `agentCapabilities.loadSession` support
