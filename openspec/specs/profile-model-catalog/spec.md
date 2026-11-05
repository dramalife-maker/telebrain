# profile-model-catalog Specification

## Purpose

TBD - created by archiving change 'profile-model-list-cache'. Update Purpose after archive.

## Requirements

### Requirement: SQLite caches profile model lists

The system SHALL persist model catalog rows in sqlite table `agent_models` keyed by `(profile, model_id)`, with `label`, `source` of `seed` or `cli`, `fetched_at`, and `enabled` (boolean, default true). Opening the store SHALL run a seeder for `claude-code` that upserts the built-in common model ids into `source = seed` rows: an existing `model_id` SHALL keep its stored `enabled` value and SHALL have `label` and `fetched_at` updated to the new built-in values; a `model_id` newly introduced by the built-in list SHALL be inserted with `enabled = true`; a `source = seed` row whose `model_id` is no longer in the built-in list SHALL be deleted. The seeder SHALL NOT delete or modify `source = cli` rows. A successful CLI refresh for a profile SHALL apply the same upsert-and-prune behavior to that profile's `source = cli` rows: existing `model_id`s keep their `enabled` value, new `model_id`s default to `enabled = true`, and `model_id`s absent from the new CLI list are deleted. A failed CLI refresh SHALL leave existing rows (including their `enabled` values) unchanged.

#### Scenario: Connect seeds Claude models

- **WHEN** the store opens on a database with no `agent_models` rows
- **THEN** `claude-code` has seed rows that include `haiku`, `sonnet`, `opus`, and `fable`
- **AND** every seeded row has `enabled` true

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

#### Scenario: Seeder rerun preserves disabled state

- **GIVEN** `claude-code` has a seed row `haiku` with `enabled = false`
- **WHEN** the seeder runs again and the built-in list still includes `haiku`
- **THEN** the `haiku` row still has `enabled = false`

#### Scenario: Failed CLI refresh keeps cache

- **GIVEN** `kiro` has cli rows from a previous success
- **WHEN** a refresh spawn or parse fails
- **THEN** those kiro rows are still present
- **AND** their `enabled` values are unchanged

#### Scenario: CLI refresh preserves enabled and prunes dropped models

- **GIVEN** `kiro` has cli rows `model-a` (`enabled = false`) and `model-b` (`enabled = true`)
- **WHEN** a CLI refresh succeeds and the new list contains `model-a` and `model-c` but not `model-b`
- **THEN** `model-a` remains with `enabled = false`
- **AND** `model-c` is inserted with `enabled = true`
- **AND** `model-b` is deleted


<!-- @trace
source: model-catalog-enable-toggle
updated: 2026-08-23
code:
  - src/settings/page.html
  - src/agents/profiles/cursor.rs
  - src/mcp/session_store.rs
  - src/brain.rs
  - src/agents/acp.rs
  - src/settings/handlers.rs
  - src/mcp/server.rs
  - src/db/store.rs
  - src/agents/profiles/kiro.rs
  - src/mcp/mod.rs
  - src/mcp/tools.rs
  - src/chat/telegram.rs
  - src/agents/profiles/codex.rs
  - src/settings/tests.rs
  - src/db/schema.sql
  - src/agents/profile.rs
-->

---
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


<!-- @trace
source: add-agy-acp-worker
updated: 2026-11-05
code:
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/agy.rs
  - src/db/settings.rs
  - src/settings/tests.rs
  - backups/telebrain-before-schedule-repair-20261103-210141.sqlite3
  - src/config.rs
  - README.md
  - src/agents/resolve.rs
  - src/agents/profiles/mod.rs
-->

---
### Requirement: Per-model enable/disable toggle

The system SHALL expose `PUT /api/models/toggle` on the same loopback listener and same-origin guard as the rest of the settings API. The request body SHALL be `{ profile, model_id, enabled }`. A matching `(profile, model_id)` row SHALL have its `enabled` value updated and the response SHALL be `{ ok: true }`. A request for a `(profile, model_id)` pair with no matching row SHALL fail with 404. Missing store SHALL return 503.

#### Scenario: Toggle an existing model off

- **GIVEN** `agent_models` has a row for profile `kiro` and model_id `claude-haiku-4.5` with `enabled = true`
- **WHEN** a client sends `PUT /api/models/toggle` with `{ "profile": "kiro", "model_id": "claude-haiku-4.5", "enabled": false }`
- **THEN** the response is `{ "ok": true }`
- **AND** a subsequent `GET /api/models?profile=kiro` shows that row with `enabled` false

#### Scenario: Toggle an unknown model

- **WHEN** a client sends `PUT /api/models/toggle` with a `(profile, model_id)` pair that has no row in `agent_models`
- **THEN** the response status is 404

#### Scenario: Unavailable without store

- **WHEN** `PUT /api/models/toggle` runs with no store on the settings state
- **THEN** the response status is 503

<!-- @trace
source: model-catalog-enable-toggle
updated: 2026-08-23
code:
  - src/settings/page.html
  - src/agents/profiles/cursor.rs
  - src/mcp/session_store.rs
  - src/brain.rs
  - src/agents/acp.rs
  - src/settings/handlers.rs
  - src/mcp/server.rs
  - src/db/store.rs
  - src/agents/profiles/kiro.rs
  - src/mcp/mod.rs
  - src/mcp/tools.rs
  - src/chat/telegram.rs
  - src/agents/profiles/codex.rs
  - src/settings/tests.rs
  - src/db/schema.sql
  - src/agents/profile.rs
-->