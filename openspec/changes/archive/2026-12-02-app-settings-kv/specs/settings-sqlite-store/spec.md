## ADDED Requirements

### Requirement: Application settings are stored as key-value rows

The system SHALL store application settings, secrets and state flags in table `app_settings(key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at TEXT NOT NULL)`, where `key` is lower-case and non-empty and `value` is valid JSON. Keys SHALL use the settings API path names (for example `chat.token`, `brain.agent`, `inbox.raw_retention_days`), and state flags SHALL use the prefix `state.`. A registry in the settings domain SHALL define every key's type, default, validation, and whether it is a secret or a state flag. Writing an unknown key SHALL be rejected; reading an unknown key SHALL be ignored with a warning; a missing row SHALL read as the key's default. Values SHALL reach SQL only as bound parameters.

#### Scenario: Missing key reads its default

- **GIVEN** settings are saved and the row `scheduler.poll_interval_seconds` is absent
- **WHEN** the settings are loaded
- **THEN** the poll interval is 30

#### Scenario: Corrupt stored value

- **GIVEN** the row `mcp.port` holds the JSON string `"abc"`
- **WHEN** the settings are loaded
- **THEN** the load state is Invalid and the reason names `mcp.port` without its value

#### Scenario: Unknown stored key

- **GIVEN** a row `future.option` exists
- **WHEN** the settings are loaded
- **THEN** it is ignored, a warning is logged, and the settings load normally

### Requirement: Settings saves write only changed keys and never state flags

Saving settings from the settings API SHALL, in one transaction, write only keys whose value changed, delete the rows of keys set to empty, and update `updated_at` only for changed rows; the first save on empty settings SHALL write every non-state key. A settings save SHALL NOT write any `state.*` key; a request that carries `inbox.user_client_configured` SHALL leave `state.inbox_user_client_configured` unchanged. User-client login and disable SHALL set that state flag through a dedicated write. Settings SHALL be Empty exactly when no non-state row exists.

#### Scenario: Saving one changed value

- **GIVEN** saved settings
- **WHEN** the operator changes only the heartbeat interval and saves
- **THEN** only the row `heartbeat.interval_minutes` is written

#### Scenario: Settings save keeps state flags

- **GIVEN** `state.onboarding_checklist_dismissed` and `state.inbox_user_client_configured` are true
- **WHEN** the settings page saves with `inbox.user_client_configured` false
- **THEN** both state flags are still true

#### Scenario: State rows alone do not count as saved settings

- **GIVEN** a database whose only row is `state.inbox_user_client_configured`
- **WHEN** the settings are loaded
- **THEN** the load state is Empty

### Requirement: Migration converts the wide app_settings row to key-value rows

A migration SHALL convert an existing wide `app_settings` table into key-value rows in one transaction: rename the old table, create the key-value table, copy each column to its key, verify the copied row count, and drop the old table. NULL values, blank strings and empty secrets SHALL NOT produce rows; other values SHALL be copied even when they equal the default; state flags SHALL produce a `true` row only when set. The migration SHALL do nothing when `app_settings` is already key-value, and earlier migrations that add `app_settings` columns SHALL skip a key-value table.

#### Scenario: Upgrade keeps every value

- **GIVEN** a temporary database with a wide `app_settings` row including a bot token, a custom MCP port, digest times and `onboarding_checklist_dismissed = 1`
- **WHEN** the migration runs
- **THEN** each value is readable under its key, the token is still masked by the settings API, and `state.onboarding_checklist_dismissed` is true

#### Scenario: Fresh database

- **WHEN** a new database is created and every migration runs
- **THEN** `app_settings` has exactly the columns `key`, `value` and `updated_at`

## MODIFIED Requirements

### Requirement: Runtime settings live in SQLite tables

The system SHALL persist runtime configuration in the application SQLite database using tables `app_settings` (one row per setting key, as described by the requirement on key-value rows), `chat_allowed` (one row per allowed chat id), and `agents` (one row per agent name). The database file path itself SHALL NOT be stored in these tables. Opening the store SHALL apply schema for these tables.

#### Scenario: Schema present after connect

- **WHEN** the application opens a new empty database file
- **THEN** tables `app_settings`, `chat_allowed`, and `agents` exist

#### Scenario: Database path is not a settings column

- **WHEN** an operator inspects the keys of `app_settings`
- **THEN** there is no key that stores the SQLite file path

##### Example: app_settings key rows

- **GIVEN** a freshly migrated database with saved settings
- **WHEN** `SELECT key FROM app_settings ORDER BY key` runs
- **THEN** every key is a lower-case path name of the settings API and the table has no `id` column

### Requirement: Store assembles and validates an in-memory Config

Loading settings SHALL read the rows of `app_settings`, all `chat_allowed` rows, and all `agents` rows, assemble an in-memory `Config`, and run the same validation rules previously applied to YAML-backed configuration (non-empty allowlist, `group_id` in allowlist, `admin_id` in some `user_ids`, `home_thread_id` not literal `1`, `thread_ids` encoding rules, brain agent present and enabled). A successful load SHALL return that `Config`. A validation failure SHALL fail the load with a validation error and SHALL NOT start the full runtime as healthy. `Config` SHALL NOT have a `permissions` field, and `app_settings` SHALL NOT have a `permissions_bypass_default` column.

#### Scenario: Valid rows load successfully

- **GIVEN** `app_settings`, `chat_allowed`, and `agents` rows that satisfy validation
- **WHEN** settings are loaded from the store
- **THEN** an in-memory `Config` is returned and validation passes

#### Scenario: admin_id missing from allowlist users fails load

- **GIVEN** the `app_settings` row `chat.admin_id` is `99` and no `chat_allowed.user_ids_json` contains `99`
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

### Requirement: app_settings stores optional brain briefing template

The settings registry SHALL include the nullable key `brain.briefing` of `app_settings`, and a key without a row SHALL read as NULL. Load and save of runtime settings SHALL round-trip `brain.briefing` in the in-memory config: a missing or empty string on save SHALL leave the key without a row; a key without a row SHALL surface as an absent or empty briefing value to callers.

#### Scenario: Key is declared

- **WHEN** the application opens a database
- **THEN** `brain.briefing` is a key of the settings registry and has no row until a briefing is saved

#### Scenario: Empty string saves as no row

- **WHEN** settings are saved with `brain.briefing` set to an empty string
- **THEN** `app_settings` has no row for `brain.briefing`

### Requirement: app_settings stores operator_salutation

The settings registry SHALL include the nullable key `brain.operator_salutation` of `app_settings`. Loading settings into memory Config SHALL map a non-blank value to `brain.operator_salutation` and map a key without a row or a blank-after-trim value to `None`. Persisting Config SHALL leave the key without a row when the option is absent or blank after trim. A wide `app_settings` table of an older database SHALL carry its salutation over to this key when it is migrated.

#### Scenario: New database has no salutation row

- **WHEN** a new settings database is created
- **THEN** `app_settings` has no row for `brain.operator_salutation` and the salutation reads as absent

#### Scenario: Legacy database keeps its salutation

- **WHEN** an older database whose wide `app_settings` row holds a salutation is migrated
- **THEN** the value is stored under `brain.operator_salutation` and other settings are unchanged

#### Scenario: Blank salutation has no row

- **WHEN** Config is saved with `brain.operator_salutation` as whitespace-only
- **THEN** `app_settings` has no row for `brain.operator_salutation`

### Requirement: app_settings stores heartbeat settings

The settings registry SHALL include the keys `heartbeat.enabled` (boolean, default false), `heartbeat.interval_minutes` (integer, default 30), and `heartbeat.active_hours` (nullable text in `HH:MM-HH:MM` form) of `app_settings`. A key without a row SHALL read as its default. Load and save SHALL round-trip them through the in-memory `Config.heartbeat`. A blank or missing `active_hours` SHALL leave its key without a row and be loaded as absent. Loading SHALL fail validation when `interval_minutes` is less than 1 or `active_hours` is malformed or has equal start and end.

#### Scenario: Database without heartbeat rows reads the defaults

- **GIVEN** a database whose `app_settings` has no heartbeat rows
- **WHEN** the settings are loaded
- **THEN** `enabled` is false and interval is 30, with all other settings unchanged

#### Scenario: Heartbeat settings round-trip

- **WHEN** settings are saved with heartbeat enabled, interval 15, and active hours `08:00-23:00`, then loaded
- **THEN** the loaded `Config.heartbeat` has those same values

#### Scenario: Blank active hours have no row

- **WHEN** settings are saved with `active_hours` as an empty string
- **THEN** `app_settings` has no row for `heartbeat.active_hours` and load returns no active-hours restriction

#### Scenario: Invalid interval is rejected

- **WHEN** settings are saved with `interval_minutes` equal to 0
- **THEN** validation fails and nothing is written
