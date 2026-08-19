# profile-model-catalog Specification

## Purpose

TBD - created by archiving change 'profile-model-list-cache'. Update Purpose after archive.

## Requirements

### Requirement: SQLite caches profile model lists

The system SHALL persist model catalog rows in sqlite table `agent_models` keyed by `(profile, model_id)`, with `label`, `source` of `seed` or `cli`, and `fetched_at`. Opening the store SHALL run a seeder that replaces all `source = seed` rows for `claude-code` with the built-in common model ids and SHALL NOT delete `source = cli` rows. A successful CLI refresh for a profile SHALL replace that profile's `source = cli` rows with the new list. A failed CLI refresh SHALL leave existing rows unchanged.

#### Scenario: Connect seeds Claude models

- **WHEN** the store opens on a database with no `agent_models` rows
- **THEN** `claude-code` has seed rows that include `haiku`, `sonnet`, `opus`, and `fable`

##### Example: required Claude seed ids

| model_id |
| --- |
| haiku |
| sonnet |
| opus |
| fable |
| claude-haiku-4-5 |
| claude-sonnet-4-5 |
| claude-sonnet-4-6 |
| claude-sonnet-5 |
| claude-opus-4-6 |
| claude-opus-4-7 |
| claude-opus-4-8 |
| claude-opus-5 |
| claude-fable-5 |

#### Scenario: Seeder rerun updates seed rows only

- **GIVEN** `claude-code` has a seed row `haiku` and a cli row `custom-x`
- **WHEN** the seeder runs again with an updated built-in list that omits a previous seed id
- **THEN** `custom-x` remains
- **AND** seed rows match the new built-in list

#### Scenario: Failed CLI refresh keeps cache

- **GIVEN** `kiro` has cli rows from a previous success
- **WHEN** a refresh spawn or parse fails
- **THEN** those kiro rows are still present


<!-- @trace
source: profile-model-list-cache
updated: 2026-08-19
code:
  - src/agents/profiles/kiro.rs
  - src/settings/handlers.rs
  - src/brain.rs
  - src/chat/mod.rs
  - src/chat/telegram.rs
  - src/mcp/relay.rs
  - src/mcp/server.rs
  - src/agents/profiles/claude_code.rs
  - src/db/userdata.rs
  - src/mcp/tools.rs
  - src/db/schema.sql
  - src/agents/profiles/cursor.rs
  - src/commands.rs
  - src/settings/tests.rs
  - src/db/store.rs
  - src/agents/profiles/codex.rs
  - src/scheduler.rs
  - src/settings/page.html
  - src/agents/profile.rs
  - src/projects.rs
-->

---
### Requirement: Model list API is loopback REST

The system SHALL expose `GET /api/models?profile=<name>` on the same loopback listener as the settings API, guarded by the same same-origin check. The response SHALL include `ok`, `profile`, `models` as `{ id, label, source }` objects, and `notice` (null when there is no operator-facing warning). An unknown profile name SHALL fail as a client error. Missing store SHALL return 503. When the cache for a CLI-backed profile is empty, the handler SHALL attempt one refresh before responding. `refresh=1` SHALL force a CLI refresh for CLI-backed profiles and SHALL NOT require a Claude Code CLI list.

#### Scenario: Get Claude models from cache

- **GIVEN** the store has been opened so the seeder has run
- **WHEN** a client requests `GET /api/models?profile=claude-code`
- **THEN** `models` includes `haiku` and `opus`
- **AND** those rows have `source` `seed`

#### Scenario: Unavailable without store

- **WHEN** `GET /api/models?profile=claude-code` runs with no store on the settings state
- **THEN** the response status is 503

<!-- @trace
source: profile-model-list-cache
updated: 2026-08-19
code:
  - src/agents/profiles/kiro.rs
  - src/settings/handlers.rs
  - src/brain.rs
  - src/chat/mod.rs
  - src/chat/telegram.rs
  - src/mcp/relay.rs
  - src/mcp/server.rs
  - src/agents/profiles/claude_code.rs
  - src/db/userdata.rs
  - src/mcp/tools.rs
  - src/db/schema.sql
  - src/agents/profiles/cursor.rs
  - src/commands.rs
  - src/settings/tests.rs
  - src/db/store.rs
  - src/agents/profiles/codex.rs
  - src/scheduler.rs
  - src/settings/page.html
  - src/agents/profile.rs
  - src/projects.rs
-->