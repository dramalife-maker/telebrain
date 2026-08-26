## MODIFIED Requirements

### Requirement: Process restart resets bypass to its configured default

On process startup, the bypass flag SHALL be initialized from `permissions.bypass_default` in the settings store (defaulting to `false` when unset), and MUST NOT be restored from any prior runtime-only state. When the configured default is `true`, telebrain SHALL emit a warning in its log output and MUST include a warning in the first chat message it sends to the operator group after startup.

#### Scenario: Default false keeps bypass off after restart

- **WHEN** telebrain starts with no `permissions.bypass_default` configured (or set to `false`)
- **THEN** the bypass flag is `false` regardless of its state before the previous shutdown

#### Scenario: Default true warns on startup

- **WHEN** telebrain starts with `permissions.bypass_default` set to `true` in the settings store
- **THEN** the bypass flag is initialized to `true`, a warning is written to the log, and the startup chat message sent to the operator group includes a warning that bypass is active

### Requirement: Documentation states bypass prerequisites and risk

README and operator documentation SHALL document the `/bypass on|off` command, the `permissions.bypass_default` setting (stored in SQLite `app_settings`), that enabling it (via command or default) removes confirmation prompts including for changes to telebrain's own source code and for the brain's own direct file/shell actions, and that the flag resets to its configured default on every process restart. Documentation SHALL NOT require operators to edit a YAML file to change `bypass_default`.

#### Scenario: Docs describe bypass_default without requiring YAML edits

- **WHEN** an operator reads the README bypass section
- **THEN** they find documentation of `bypass_default` and its effect
- **AND** they are directed to the settings UI or store-backed configuration, not to hand-editing `config.yaml`
