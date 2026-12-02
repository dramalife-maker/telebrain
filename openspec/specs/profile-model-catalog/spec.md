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

- **GIVEN** `cursor` has cli rows from a previous success
- **WHEN** a refresh spawn or parse fails
- **THEN** those cursor rows are still present
- **AND** their `enabled` values are unchanged

#### Scenario: CLI refresh preserves enabled and prunes dropped models

- **GIVEN** `cursor` has cli rows `model-a` (`enabled = false`) and `model-b` (`enabled = true`)
- **WHEN** a CLI refresh succeeds and the new list contains `model-a` and `model-c` but not `model-b`
- **THEN** `model-a` remains with `enabled = false`
- **AND** `model-c` is inserted with `enabled = true`
- **AND** `model-b` is deleted


<!-- @trace
source: remove-kiro
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/1796129152_remove_kiro.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - database/models/settings.go
  - docs/design/architecture.md
  - domain/modelcatalog/modelcatalog.go
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/kiro.go
  - services/agent/acp/profile.go
  - services/agent/registry.go
  - services/mcp/server.go
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/readfirst.js
tests:
  - application/modelcatalog/modelcatalog_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/mytodo_prefix_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - database/repository/model_catalog_test.go
  - database/repository/settings_providers_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/acp/kiro_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/brain/advice_test.go
  - services/events/publish_test.go
  - services/mcp/permission_titles_test.go
-->

---
### Requirement: Model list API is loopback REST

The system SHALL expose `GET /api/models?profile=<name>` on the same loopback listener as the settings API, guarded by the same same-origin check. Known profiles SHALL include `claude-code`, `cursor`, `codex`, and `agy`. The response SHALL include `ok`, `profile`, `models` as `{ id, label, source, enabled }` objects, and `notice` (null when there is no operator-facing warning). An unknown profile name SHALL fail as a client error. Missing store SHALL return 503. When the cache for a CLI-backed profile (`cursor`, `codex`, `agy`) is empty, the handler SHALL attempt one refresh before responding. `refresh=1` SHALL force a CLI refresh for CLI-backed profiles and SHALL NOT require a Claude Code CLI list.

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
source: remove-kiro
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/1796129152_remove_kiro.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - database/models/settings.go
  - docs/design/architecture.md
  - domain/modelcatalog/modelcatalog.go
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/kiro.go
  - services/agent/acp/profile.go
  - services/agent/registry.go
  - services/mcp/server.go
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/readfirst.js
tests:
  - application/modelcatalog/modelcatalog_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/mytodo_prefix_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - database/repository/model_catalog_test.go
  - database/repository/settings_providers_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/acp/kiro_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/brain/advice_test.go
  - services/events/publish_test.go
  - services/mcp/permission_titles_test.go
-->

---
### Requirement: Per-model enable/disable toggle

The system SHALL expose `PUT /api/models/toggle` on the same loopback listener and same-origin guard as the rest of the settings API. The request body SHALL be `{ profile, model_id, enabled }`. A matching `(profile, model_id)` row SHALL have its `enabled` value updated and the response SHALL be `{ ok: true }`. A request for a `(profile, model_id)` pair with no matching row SHALL fail with 404. Missing store SHALL return 503.

#### Scenario: Toggle an existing model off

- **GIVEN** `agent_models` has a row for profile `cursor` and model_id `claude-haiku-4.5` with `enabled = true`
- **WHEN** a client sends `PUT /api/models/toggle` with `{ "profile": "cursor", "model_id": "claude-haiku-4.5", "enabled": false }`
- **THEN** the response is `{ "ok": true }`
- **AND** a subsequent `GET /api/models?profile=cursor` shows that row with `enabled` false

#### Scenario: Toggle an unknown model

- **WHEN** a client sends `PUT /api/models/toggle` with a `(profile, model_id)` pair that has no row in `agent_models`
- **THEN** the response status is 404

#### Scenario: Unavailable without store

- **WHEN** `PUT /api/models/toggle` runs with no store on the settings state
- **THEN** the response status is 503

<!-- @trace
source: remove-kiro
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/1796129152_remove_kiro.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - database/models/settings.go
  - docs/design/architecture.md
  - domain/modelcatalog/modelcatalog.go
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/testdata/first_run_config.json
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/kiro.go
  - services/agent/acp/profile.go
  - services/agent/registry.go
  - services/mcp/server.go
  - views/index.html
  - views/js/settings/brain-guides.js
  - views/js/settings/readfirst.js
tests:
  - application/modelcatalog/modelcatalog_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - contract-tests/console_api_batch11_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/mytodo_prefix_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/provider_save_test.go
  - controllers/setup/controller_test.go
  - database/repository/model_catalog_test.go
  - database/repository/settings_providers_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - services/agent/acp/ask_every_tool_test.go
  - services/agent/acp/backend_test.go
  - services/agent/acp/batch_windows_test.go
  - services/agent/acp/kiro_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/brain/advice_test.go
  - services/events/publish_test.go
  - services/mcp/permission_titles_test.go
-->

---
### Requirement: CLI-backed profiles refresh their model lists from the CLI

For the `cursor`, `codex` and `agy` profiles, the console SHALL read the model list by running the profile's CLI listing command with the command and environment variables of the profile's default provider, through the agent launch path and its argument safety check, with a timeout: `codex debug models` for codex, the Cursor agent model listing for cursor, and `agy models` for agy. A successful read SHALL replace the profile's `source = cli` rows by the upsert-and-prune rule. A failed read (process error, timeout or unparsable output) SHALL keep the stored rows unchanged and SHALL return a `notice` that names the failure without secrets. Concurrent refreshes of one profile SHALL run the CLI only once.

#### Scenario: Codex refresh succeeds

- **GIVEN** a fake codex CLI whose `debug models` output lists models `gpt-a` and `gpt-b`
- **WHEN** a client requests `GET /api/models?profile=codex&refresh=1`
- **THEN** the response lists `gpt-a` and `gpt-b` with `source` `cli` and `notice` null

#### Scenario: Refresh failure keeps the cache

- **GIVEN** `codex` has cli rows from a previous refresh and the CLI now exits with an error
- **WHEN** a client requests a refresh
- **THEN** the stored rows and their `enabled` values are unchanged and `notice` explains that the refresh failed

#### Scenario: Empty cache triggers one refresh

- **GIVEN** `agy` has no stored models
- **WHEN** a client requests `GET /api/models?profile=agy`
- **THEN** the console runs `agy models` once and returns the parsed models

<!-- @trace
source: model-cli-refresh
updated: 2026-12-02
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/modelcatalog/modelcatalog.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/README.md
  - contract-tests/cmd/fakecodex/main.go
  - database/repository/model_catalog.go
  - domain/modelcatalog/modelcatalog.go
  - services/agent/modellist.go
  - services/agent/modellist_parse.go
tests:
  - application/modelcatalog/flights_test.go
  - application/modelcatalog/modelcatalog_test.go
  - contract-tests/model_cli_refresh_test.go
  - controllers/models/controller_test.go
  - database/repository/model_catalog_test.go
  - services/agent/environment_test.go
  - services/agent/modellist_parse_test.go
  - services/agent/modellist_test.go
-->