## MODIFIED Requirements

### Requirement: Kiro CLI can be configured as an enabled worker

Operators SHALL be able to add a Kiro agent entry under `agents` with `profile: kiro` and `enabled: true`, and have telebrain build an ACP backend for it using the Kiro profile. When `command` or `args` are omitted, spawn SHALL use the Kiro profile defaults (`kiro-cli` and `["acp"]`). Explicit `command` and `args` SHALL still be accepted as overrides.

#### Scenario: Enabled kiro agent appears in dispatchable agents

- **WHEN** config contains an enabled agent named `kiro` with `profile: kiro`
- **THEN** telebrain startup includes `kiro` among enabled backends and the brain prompt listing of dispatchable agents includes `kiro` with its `good_at` text

##### Example: example config shape

- **GIVEN** agents include `claude-code` (brain) and `kiro` (worker with `profile: kiro`)
- **WHEN** `brain.agent` is `claude-code` and `kiro.enabled` is true
- **THEN** dispatch is able to select `kiro` while the resident brain session still uses `claude-code`

#### Scenario: Disabled kiro is omitted

- **WHEN** the kiro agent entry exists but `enabled` is false
- **THEN** telebrain does not create a backend for it and dispatch rejects that agent name as unavailable

### Requirement: Documentation states Kiro worker prerequisites and limits

`config.example.yaml` and README SHALL document how to enable the Kiro worker, that the operator must install `kiro-cli` and run `kiro-cli login` beforehand, and that choosing the `kiro` profile supplies the default command and `acp` args. Documentation that mentions brain composition SHALL allow Kiro as `brain.agent` and SHALL NOT claim that brain must remain on a non-Kiro agent.

#### Scenario: Example config shows kiro agent

- **WHEN** an operator reads `config.example.yaml`
- **THEN** they find a `kiro` agent example (commented or live) with `profile: kiro`
- **AND** if that example includes `command` or `args`, they match the Kiro profile defaults
