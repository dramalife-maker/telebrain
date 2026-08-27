## MODIFIED Requirements

### Requirement: Store assembles and validates an in-memory Config

Loading settings SHALL read `app_settings`, all `chat_allowed` rows, and all `agents` rows, assemble an in-memory `Config`, and run the same validation rules previously applied to YAML-backed configuration (non-empty allowlist, `group_id` in allowlist, `admin_id` in some `user_ids`, `home_thread_id` not literal `1`, `thread_ids` encoding rules, brain agent present and enabled). A successful load SHALL return that `Config`. A validation failure SHALL fail the load with a validation error and SHALL NOT start the full runtime as healthy. `Config` SHALL NOT have a `permissions` field, and `app_settings` SHALL NOT have a `permissions_bypass_default` column.

#### Scenario: Valid rows load successfully

- **GIVEN** `app_settings`, `chat_allowed`, and `agents` rows that satisfy validation
- **WHEN** settings are loaded from the store
- **THEN** an in-memory `Config` is returned and validation passes

#### Scenario: admin_id missing from allowlist users fails load

- **GIVEN** `app_settings.chat_admin_id` is `99` and no `chat_allowed.user_ids_json` contains `99`
- **WHEN** settings are loaded from the store
- **THEN** loading fails with a validation error

#### Scenario: Existing database with a stale permissions_bypass_default column loads successfully

- **GIVEN** a database file created before this change, whose `app_settings` table still has a `permissions_bypass_default` column
- **WHEN** the store opens and settings are loaded
- **THEN** the column is dropped during schema migration and loading succeeds without referencing it

##### Example: thread_ids General encoding

- **GIVEN** a `chat_allowed` row with `thread_ids_json` equal to `[null, 42]`
- **WHEN** settings are loaded
- **THEN** that chat allows General (`None`) and topic `42`

## ADDED Requirements

### Requirement: Stale permissions_bypass_default column is dropped from existing databases

Opening the store SHALL check whether `app_settings` still has a `permissions_bypass_default` column (from a database created before this change) and, if present, SHALL drop it via `ALTER TABLE app_settings DROP COLUMN permissions_bypass_default`. This check SHALL be idempotent: running it against a database that already lacks the column SHALL succeed without error.

#### Scenario: Column dropped on first open after upgrade

- **GIVEN** a database file whose `app_settings` table has a `permissions_bypass_default` column
- **WHEN** the store opens
- **THEN** `PRAGMA table_info(app_settings)` no longer lists `permissions_bypass_default`

#### Scenario: Repeated open on an already-migrated database is a no-op

- **GIVEN** a database file whose `app_settings` table has already had `permissions_bypass_default` dropped
- **WHEN** the store opens again
- **THEN** opening succeeds without error and the schema is unchanged
