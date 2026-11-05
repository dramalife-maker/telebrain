## MODIFIED Requirements

### Requirement: Model list API is loopback REST

The system SHALL expose `GET /api/models?profile=<name>` on the same loopback listener as the settings API, guarded by the same same-origin check. Known profiles SHALL include `claude-code`, `cursor`, `kiro`, `codex`, and `agy`. The response SHALL include `ok`, `profile`, `models` as `{ id, label, source, enabled }` objects, and `notice` (null when there is no operator-facing warning). An unknown profile name SHALL fail as a client error. Missing store SHALL return 503. When the cache for a CLI-backed profile (`cursor`, `kiro`, `codex`, `agy`) is empty, the handler SHALL attempt one refresh before responding. `refresh=1` SHALL force a CLI refresh for CLI-backed profiles and SHALL NOT require a Claude Code CLI list.

#### Scenario: Get Claude models from cache

- **GIVEN** the store has been opened so the seeder has run
- **WHEN** a client requests `GET /api/models?profile=claude-code`
- **THEN** `models` includes `haiku` and `opus`
- **AND** those rows have `source` `seed`
- **AND** those rows have `enabled` true

#### Scenario: Refresh agy models via CLI

- **WHEN** a client requests `GET /api/models?profile=agy&refresh=1`
- **THEN** the handler invokes the agy profile model listing and updates cached models for profile `agy`

#### Scenario: Unavailable without store

- **WHEN** `GET /api/models?profile=claude-code` runs with no store on the settings state
- **THEN** the response status is 503
