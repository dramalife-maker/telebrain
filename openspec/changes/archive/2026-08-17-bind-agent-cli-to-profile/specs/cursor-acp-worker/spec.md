## MODIFIED Requirements

### Requirement: Cursor CLI can be configured as an enabled worker

Operators SHALL be able to add a Cursor agent entry under `agents` with `profile: cursor` and `enabled: true`, and have telebrain build an ACP backend for it using the Cursor profile. When `command` or `args` are omitted, spawn SHALL use the Cursor profile defaults (`agent` and `["acp"]`). Explicit `command` and `args` SHALL still be accepted as overrides.

#### Scenario: Enabled cursor agent appears in dispatchable agents

- **WHEN** config contains an enabled agent named `cursor` with `profile: cursor`
- **THEN** telebrain startup includes `cursor` among enabled backends and the brain prompt listing of dispatchable agents includes `cursor` with its `good_at` text

##### Example: example config shape

- **GIVEN** agents include `claude-code` (brain) and `cursor` (worker with `profile: cursor`)
- **WHEN** `brain.agent` is `claude-code` and `cursor.enabled` is true
- **THEN** dispatch is able to select `cursor` while the resident brain session still uses `claude-code`

#### Scenario: Disabled cursor is omitted

- **WHEN** the cursor agent entry exists but `enabled` is false
- **THEN** telebrain does not create a backend for it and dispatch rejects that agent name as unavailable

### Requirement: Documentation states Cursor worker prerequisites and limits

`config.example.yaml` and README SHALL document how to enable the Cursor worker, that the operator must install and log in to Cursor CLI beforehand, that choosing the `cursor` profile supplies the default command and `acp` args, and that Cursor blocking extensions are auto-declined. Documentation that mentions brain composition SHALL allow Cursor as `brain.agent` and SHALL NOT claim that brain must remain on a non-Cursor agent.

#### Scenario: Example config shows cursor agent

- **WHEN** an operator reads `config.example.yaml`
- **THEN** they find a `cursor` agent example (commented or live) with `profile: cursor`
- **AND** if that example includes `command` or `args`, they match the Cursor profile defaults
