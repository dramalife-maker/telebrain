# settings-sqlite-store Specification

## Purpose

執行期設定（原 `config.yaml`）改存 SQLite，讓設定與 projects／memories／sessions／agent_models 共用同一個本機真相來源，設定 UI 的讀寫、備份、apply-and-restart 都不必再繞一個獨立檔案。

## Rust 對應

三表 schema 在 `src/db/schema.sql`（`app_settings`／`chat_allowed`／`agents`）；讀寫、組裝、驗證與一次性 YAML 匯入在 `src/db/settings.rs`（`load`／`save`／`write_unchecked`／`import_yaml_if_empty`）；`Store::connect`（`src/db/store.rs`）開庫時套用 schema 並嘗試匯入。`Config`（`src/config.rs`）只剩型別與驗證規則，不再自己讀寫檔案。CLI／tray 的位置參數與預設路徑在 `src/cli.rs`／`src/tray/mod.rs`，接線在 `src/main.rs`（`supervise`／`run_setup_mode`／`App::build`）。

## Requirements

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


<!-- @trace
source: app-settings-kv
updated: 2026-12-02
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/userclient/command/login.go
  - application/userclient/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1795181509_update_added_columns.go
  - cmd/rdbms/migrate/files/1796132200_update_onboarding_dismissed.go
  - cmd/rdbms/migrate/files/1796173624_update_app_settings_key_value.go
  - cmd/rdbms/migrate/files/helper.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - contract-tests/harness/instance.go
  - database/models/settings.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/settings_rows.go
  - docs/design/architecture.md
  - docs/design/go-structure.md
  - domain/settings/registry.go
  - domain/settings/repository.go
tests:
  - application/userclient/unit_test/command/login_errors_test.go
  - application/userclient/unit_test/command/login_test.go
  - cmd/rdbms/migrate/app_settings_kv_test.go
  - cmd/rdbms/migrate/inbox_todo_destination_test.go
  - cmd/rdbms/migrate/migrate_test.go
  - cmd/rdbms/migrate/onboarding_dismissed_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/scheduler_timezone_test.go
  - cmd/server/user_client_wiring_test.go
  - contract-tests/app_settings_kv_test.go
  - contract-tests/batch9_helpers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/userclient/controller_test.go
  - database/repository/settings_keyvalue_test.go
  - database/repository/settings_test.go
  - domain/settings/registry_test.go
-->

---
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


<!-- @trace
source: app-settings-kv
updated: 2026-12-02
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/userclient/command/login.go
  - application/userclient/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1795181509_update_added_columns.go
  - cmd/rdbms/migrate/files/1796132200_update_onboarding_dismissed.go
  - cmd/rdbms/migrate/files/1796173624_update_app_settings_key_value.go
  - cmd/rdbms/migrate/files/helper.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - contract-tests/harness/instance.go
  - database/models/settings.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/settings_rows.go
  - docs/design/architecture.md
  - docs/design/go-structure.md
  - domain/settings/registry.go
  - domain/settings/repository.go
tests:
  - application/userclient/unit_test/command/login_errors_test.go
  - application/userclient/unit_test/command/login_test.go
  - cmd/rdbms/migrate/app_settings_kv_test.go
  - cmd/rdbms/migrate/inbox_todo_destination_test.go
  - cmd/rdbms/migrate/migrate_test.go
  - cmd/rdbms/migrate/onboarding_dismissed_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/scheduler_timezone_test.go
  - cmd/server/user_client_wiring_test.go
  - contract-tests/app_settings_kv_test.go
  - contract-tests/batch9_helpers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/userclient/controller_test.go
  - database/repository/settings_keyvalue_test.go
  - database/repository/settings_test.go
  - domain/settings/registry_test.go
-->

---
### Requirement: Agent args null means profile defaults

In table `providers`, a SQL `NULL` `args_json` SHALL mean use the kind's default args. A JSON array value including `[]` SHALL mean the explicit args list. An empty-string `command` SHALL mean use the kind's default command.

#### Scenario: Null args_json uses kind defaults

- **GIVEN** a provider row with `kind` `cursor`, `command` empty string, and `args_json` NULL
- **WHEN** an agent using it resolves its effective spawn argv
- **THEN** command and args match the cursor defaults

#### Scenario: Empty array args_json is explicit

- **GIVEN** a provider row with `args_json` `[]`
- **WHEN** an agent using it resolves its effective args
- **THEN** the effective args list is empty, not the kind defaults


<!-- @trace
source: ai-provider-entity
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/query/list_brain_profiles.go
  - cmd/rdbms/migrate/files/1795181516_update_agents_table.go
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/providers.go
  - controllers/setup/controller.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/secrets.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - pkg/rdbms/open.go
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/handshake.go
  - services/agent/codex/backend.go
  - services/agent/codex/handshake.go
  - services/agent/prober.go
  - services/agent/registry.go
  - services/agent/resolver.go
  - services/events/tables.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/detail.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-setup.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - cmd/rdbms/migrate/sessions_schema_test.go
  - contract-tests/ai_provider_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/resume_rederive_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/settings/providers_test.go
  - controllers/setup/controller_test.go
  - database/repository/session_test.go
  - database/repository/settings_agents_test.go
  - database/repository/settings_providers_test.go
  - database/repository/settings_test.go
  - database/repository/todo_integrity_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - pkg/rdbms/open_log_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/events/tables_test.go
  - services/supervisor/supervisor_test.go
-->

---
### Requirement: One-shot YAML import into empty settings

When the store is opened and `app_settings` has no row, and a legacy `config.yaml` is found beside the database path (same directory, fixed filename `config.yaml`) and parses successfully, the system SHALL import chat, mcp, brain, scheduler, agents, and permissions into the three settings tables inside one transaction and SHALL NOT leave a partial import. After a successful import, runtime load SHALL use SQLite only. If no legacy file exists, the store SHALL remain without settings rows so callers can treat the state as first-run template. If the legacy file exists but fails to parse or validate, the system SHALL NOT write settings rows and SHALL surface a non-empty operator notice through the settings API path without mentioning YAML filenames in user-visible copy.

#### Scenario: Empty DB imports sibling config.yaml

- **GIVEN** database path `D:/data/telebrain.db` with no `app_settings` row
- **AND** a valid `D:/data/config.yaml` exists
- **WHEN** the store opens
- **THEN** settings rows are written from that file
- **AND** a subsequent load returns persisted settings from SQLite

#### Scenario: Empty DB with no sibling YAML stays first-run

- **GIVEN** a new database with no `app_settings` row and no sibling `config.yaml`
- **WHEN** the store opens
- **THEN** no settings rows are inserted automatically

#### Scenario: Invalid sibling YAML does not write rows

- **GIVEN** a new database and a sibling `config.yaml` that fails validation
- **WHEN** the store opens
- **THEN** `app_settings` still has zero rows

<!-- @trace
source: config-to-sqlite
updated: 2026-08-26
code:
  - src/settings/handlers.rs
  - src/db/settings.rs
  - src/db/schema.sql
  - src/tray/mod.rs
  - CHANGELOG.md
  - src/db/mod.rs
  - src/db/store.rs
  - src/main.rs
  - src/cli.rs
  - src/settings/tests.rs
  - src/settings/page.html
  - src/settings/state.rs
  - src/config.rs
  - config.example.yaml
  - README.md
-->

---
### Requirement: chat_allowed rows carry an optional display label

The `chat_allowed` table SHALL allow an optional `label` column (nullable TEXT) that identifies a chat by a human-readable name for display purposes only. The `label` value SHALL NOT participate in inbound allowlist matching (chat id, user id, or thread id lookups). Loading settings SHALL read this column and expose it on `ChatAccess`, and the value SHALL round-trip through save without alteration. An absent or empty label SHALL be treated as no label (`NULL`) and SHALL NOT cause a validation failure.

#### Scenario: Label round-trips through save and load

- **WHEN** a `chat_allowed` entry is saved with label `工程群`
- **THEN** loading settings from the store returns that chat's `ChatAccess.label` equal to `工程群`

#### Scenario: Missing label does not fail validation

- **WHEN** a `chat_allowed` row is saved with no label
- **THEN** settings load succeeds and that chat's `ChatAccess.label` is `None`

##### Example: label is independent of allowlist matching

- **GIVEN** `allowed[-100].label = "工程群"` and `allowed[-100].user_ids = [1]`
- **WHEN** a message arrives from user `1` in chat `-100`
- **THEN** the allowlist match succeeds exactly as it would with no label set

<!-- @trace
source: chat-allowed-label
updated: 2026-08-27
code:
  - src/db/store.rs
  - src/settings/handlers.rs
  - src/settings/tests.rs
  - config.example.yaml
  - src/db/schema.sql
  - src/db/settings.rs
  - src/settings/page.html
  - src/config.rs
-->

---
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

<!-- @trace
source: remove-permission-bypass-toggle
updated: 2026-08-27
code:
  - src/brain.rs
  - src/agents/profiles/claude_code.rs
  - src/agents/profile.rs
  - src/settings/page.html
  - src/db/settings.rs
  - README.md
  - src/agents/profiles/cursor.rs
  - src/placeholder_status.rs
  - src/agents/acp.rs
  - src/scheduler.rs
  - src/settings/tests.rs
  - src/config.rs
  - src/commands.rs
  - examples/acp_smoke.rs
  - config.example.yaml
  - src/agents/base.rs
  - src/agents/profiles/kiro.rs
  - src/agents/profiles/codex.rs
  - src/db/store.rs
  - src/permissions.rs
  - src/main.rs
  - src/db/schema.sql
-->

---
### Requirement: app_settings stores optional brain briefing template

The settings registry SHALL include the nullable key `brain.briefing` of `app_settings`, and a key without a row SHALL read as NULL. Load and save of runtime settings SHALL round-trip `brain.briefing` in the in-memory config: a missing or empty string on save SHALL leave the key without a row; a key without a row SHALL surface as an absent or empty briefing value to callers.

#### Scenario: Key is declared

- **WHEN** the application opens a database
- **THEN** `brain.briefing` is a key of the settings registry and has no row until a briefing is saved

#### Scenario: Empty string saves as no row

- **WHEN** settings are saved with `brain.briefing` set to an empty string
- **THEN** `app_settings` has no row for `brain.briefing`


<!-- @trace
source: app-settings-kv
updated: 2026-12-02
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/userclient/command/login.go
  - application/userclient/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1795181509_update_added_columns.go
  - cmd/rdbms/migrate/files/1796132200_update_onboarding_dismissed.go
  - cmd/rdbms/migrate/files/1796173624_update_app_settings_key_value.go
  - cmd/rdbms/migrate/files/helper.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - contract-tests/harness/instance.go
  - database/models/settings.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/settings_rows.go
  - docs/design/architecture.md
  - docs/design/go-structure.md
  - domain/settings/registry.go
  - domain/settings/repository.go
tests:
  - application/userclient/unit_test/command/login_errors_test.go
  - application/userclient/unit_test/command/login_test.go
  - cmd/rdbms/migrate/app_settings_kv_test.go
  - cmd/rdbms/migrate/inbox_todo_destination_test.go
  - cmd/rdbms/migrate/migrate_test.go
  - cmd/rdbms/migrate/onboarding_dismissed_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/scheduler_timezone_test.go
  - cmd/server/user_client_wiring_test.go
  - contract-tests/app_settings_kv_test.go
  - contract-tests/batch9_helpers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/userclient/controller_test.go
  - database/repository/settings_keyvalue_test.go
  - database/repository/settings_test.go
  - domain/settings/registry_test.go
-->

---
### Requirement: SQLite stores inbox secretary and user-client settings

The application SQLite database SHALL persist inbox secretary settings required at runtime, including digest clock times, raw and summary retention days, processed-retention window when distinct, DM and group whitelist entries (each with chat id and optional display label), and after successful user-client login the Telegram application `api_id` and `api_hash` used for that client. Opening or migrating a store SHALL ensure the schema for these settings exists, including a nullable label column on inbox whitelist storage. Load and save of runtime settings SHALL round-trip these fields. Absence of a user-client session path or presence flag SHALL be representable such that inbox features stay disabled until login succeeds. The `api_hash` column is a settings secret subject to mask-on-read; session auth blobs remain outside ordinary plaintext UI fields.

#### Scenario: Schema present after connect

- **WHEN** the application opens a database
- **THEN** the schema required for inbox digest times, retention settings, DM/group whitelists with optional labels, and user-client api_id/api_hash exists

#### Scenario: Round-trip digest times and whitelists

- **WHEN** settings are saved with digest times `09:00` and `21:00`, DM whitelist entry chat id `111` with label `小美`, and group whitelist entry chat id `-100222` with no label
- **AND** settings are loaded again
- **THEN** the loaded config contains those digest times, whitelist ids, and the DM label `小美`

#### Scenario: Default digest times when unset

- **WHEN** a fresh database has never stored inbox digest times
- **THEN** load surfaces default digest times `12:30` and `20:00`

#### Scenario: Round-trip user-client api credentials

- **WHEN** settings are saved with user-client api_id `12345` and api_hash `secret-hash`
- **AND** settings are loaded again
- **THEN** the loaded config contains api_id `12345` and api_hash `secret-hash`

#### Scenario: Legacy whitelist rows gain nullable label

- **WHEN** an older database has inbox whitelist rows without a label column
- **AND** the store is opened
- **THEN** schema ensure adds a nullable label column without dropping existing chat ids


<!-- @trace
source: inbox-whitelist-labels
updated: 2026-09-05
code:
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/db/store.rs
  - src/settings/page.html
  - src/config.rs
  - src/telegram_user/receive.rs
  - src/settings/tests.rs
  - src/db/settings.rs
-->

---
### Requirement: User-client session material is not stored inside app_settings plaintext columns casually

Session secrets for the user client SHALL be stored on the local machine in a dedicated session file or equivalent secret store referenced by settings, not pasted into ordinary operator-visible config text fields. Settings load/save SHALL persist enough state to know whether a session is configured without returning the raw secret to the settings UI API.

#### Scenario: Save records session configured without UI secret echo

- **WHEN** user-client login succeeds and settings are saved
- **THEN** subsequent settings API reads used by the UI indicate the client is configured or connected
- **THEN** those reads do not include the raw session payload

<!-- @trace
source: user-client-inbox-secretary
updated: 2026-09-05
code:
  - src/settings/page.html
  - src/inbox/confirm.rs
  - src/inbox/digest.rs
  - src/inbox/record.rs
  - src/telegram_user/mod.rs
  - src/db/schema.sql
  - src/inbox/whitelist.rs
  - src/inbox/candidates.rs
  - src/inbox/schedule.rs
  - src/settings/mod.rs
  - src/telegram_user/supervision.rs
  - src/db/store.rs
  - src/main.rs
  - src/config.rs
  - src/inbox/store.rs
  - src/mcp/tools.rs
  - src/telegram_user/auth.rs
  - src/settings/tests.rs
  - src/inbox/gate.rs
  - src/settings/handlers.rs
  - src/inbox/mod.rs
  - src/db/settings.rs
  - src/inbox/capture.rs
  - src/settings/state.rs
  - src/inbox/runtime.rs
  - src/inbox/summary.rs
  - src/inbox/mention.rs
  - src/inbox/names.rs
  - src/lib.rs
-->

---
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


<!-- @trace
source: app-settings-kv
updated: 2026-12-02
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/userclient/command/login.go
  - application/userclient/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1795181509_update_added_columns.go
  - cmd/rdbms/migrate/files/1796132200_update_onboarding_dismissed.go
  - cmd/rdbms/migrate/files/1796173624_update_app_settings_key_value.go
  - cmd/rdbms/migrate/files/helper.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - contract-tests/harness/instance.go
  - database/models/settings.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/settings_rows.go
  - docs/design/architecture.md
  - docs/design/go-structure.md
  - domain/settings/registry.go
  - domain/settings/repository.go
tests:
  - application/userclient/unit_test/command/login_errors_test.go
  - application/userclient/unit_test/command/login_test.go
  - cmd/rdbms/migrate/app_settings_kv_test.go
  - cmd/rdbms/migrate/inbox_todo_destination_test.go
  - cmd/rdbms/migrate/migrate_test.go
  - cmd/rdbms/migrate/onboarding_dismissed_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/scheduler_timezone_test.go
  - cmd/server/user_client_wiring_test.go
  - contract-tests/app_settings_kv_test.go
  - contract-tests/batch9_helpers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/userclient/controller_test.go
  - database/repository/settings_keyvalue_test.go
  - database/repository/settings_test.go
  - domain/settings/registry_test.go
-->

---
### Requirement: Legacy DM/group whitelist storage migrates automatically

When the application opens a database whose whitelist storage still uses the legacy separate DM and group whitelist format, the system SHALL migrate all existing whitelist entries into the current whitelist storage without data loss, then remove the legacy storage. If the legacy storage contains the same chat id recorded under both DM and group kinds, the system SHALL treat this as inconsistent data, fail startup with an explicit error, and SHALL NOT silently choose one kind over the other or drop either entry.

#### Scenario: Legacy whitelist data migrates without loss

- **WHEN** the application opens a database that still has entries in the legacy DM and group whitelist storage
- **THEN** every chat id from both legacy collections is present in the current whitelist storage after the database is opened
- **AND** the legacy storage no longer exists

#### Scenario: Conflicting legacy whitelist entry blocks startup

- **WHEN** the application opens a database whose legacy storage records the same chat id under both the DM whitelist and the group whitelist
- **THEN** startup fails with an explicit error identifying the conflicting chat id
- **AND** no whitelist data is migrated or dropped

<!-- @trace
source: merge-inbox-whitelist-tables
updated: 2026-09-05
code:
  - src/db/store.rs
  - src/db/settings.rs
  - src/db/schema.sql
-->

---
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


<!-- @trace
source: app-settings-kv
updated: 2026-12-02
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/userclient/command/login.go
  - application/userclient/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1795181509_update_added_columns.go
  - cmd/rdbms/migrate/files/1796132200_update_onboarding_dismissed.go
  - cmd/rdbms/migrate/files/1796173624_update_app_settings_key_value.go
  - cmd/rdbms/migrate/files/helper.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - contract-tests/harness/instance.go
  - database/models/settings.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/settings_rows.go
  - docs/design/architecture.md
  - docs/design/go-structure.md
  - domain/settings/registry.go
  - domain/settings/repository.go
tests:
  - application/userclient/unit_test/command/login_errors_test.go
  - application/userclient/unit_test/command/login_test.go
  - cmd/rdbms/migrate/app_settings_kv_test.go
  - cmd/rdbms/migrate/inbox_todo_destination_test.go
  - cmd/rdbms/migrate/migrate_test.go
  - cmd/rdbms/migrate/onboarding_dismissed_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/scheduler_timezone_test.go
  - cmd/server/user_client_wiring_test.go
  - contract-tests/app_settings_kv_test.go
  - contract-tests/batch9_helpers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/userclient/controller_test.go
  - database/repository/settings_keyvalue_test.go
  - database/repository/settings_test.go
  - domain/settings/registry_test.go
-->

---
### Requirement: Saving from the settings page preserves heartbeat values

Saving settings through the settings API SHALL persist the heartbeat values present in the submitted payload. A payload that omits `heartbeat` SHALL leave the stored heartbeat values unchanged rather than resetting them to defaults.

#### Scenario: Payload without heartbeat keeps stored values

- **GIVEN** stored heartbeat settings are enabled with interval 15
- **WHEN** a save request arrives whose JSON has no `heartbeat` key
- **THEN** the stored heartbeat settings remain enabled with interval 15

<!-- @trace
source: add-heartbeat
updated: 2026-10-22
code:
  - src/db/settings.rs
  - src/db/store.rs
  - src/lib.rs
  - README.md
  - src/db/schema.sql
  - src/heartbeat.rs
  - src/main.rs
  - src/config.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/claude_code.rs
  - src/settings/tests.rs
  - src/brain.rs
  - CHANGELOG.md
-->

---
### Requirement: Time zone is fixed to Taiwan time

The system SHALL NOT have a configurable time zone. Every time computation that earlier specs describe as using the scheduler timezone or the configured timezone SHALL use Taiwan time (`Asia/Taipei`, UTC+8). The settings JSON SHALL NOT contain `scheduler.timezone`; a settings save or import that contains it SHALL be rejected as an unknown field. The `app_settings` table SHALL NOT have a `scheduler_timezone` column; opening a database that has it SHALL drop the column through a versioned migration and keep every other setting unchanged. The settings page SHALL NOT show a time zone field.

#### Scenario: Settings no longer expose a time zone

- **WHEN** the console requests the settings
- **THEN** the `scheduler` object has `poll_interval_seconds` and `max_lateness_minutes` and no `timezone`
- **AND** the settings page shows no time zone field

#### Scenario: Old key is rejected

- **WHEN** a settings save contains `scheduler.timezone`
- **THEN** the save is rejected with the unknown-field error and stored settings are unchanged

#### Scenario: Existing database loses the column

- **GIVEN** a database whose `app_settings` has `scheduler_timezone` and other non-default settings
- **WHEN** the application opens it
- **THEN** the column no longer exists and every other setting has its previous value

#### Scenario: Schedules use Taiwan time

- **GIVEN** a recurring schedule `0 9 * * *`
- **WHEN** its next run is computed at 2026-11-25 10:00 Taiwan time
- **THEN** the next run is 2026-11-26 09:00+08:00

<!-- @trace
source: remove-scheduler-timezone
updated: 2026-11-26
code:
  - AGENTS.md
  - README.md
  - application/calendar/query/calendar.go
  - cmd/rdbms/migrate/files/1795585952_drop_scheduler_timezone.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/schedule.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/console.md
  - domain/inbox/schedule.go
  - domain/schedule/calendar.go
  - domain/schedule/rule.go
  - domain/settings/config.go
  - scripts/test-views.cjs
  - services/heartbeat/heartbeat.go
  - services/mcp/general_tools.go
  - views/index.html
  - views/js/core/state.js
tests:
  - cmd/rdbms/migrate/scheduler_timezone_test.go
  - contract-tests/batch5_helpers_test.go
  - contract-tests/harness/harness_test.go
-->

---
### Requirement: Provider saves never fail with a server error

A settings save that swaps the names of two existing providers SHALL succeed and store both new names. A save that names a provider id that does not exist, or that gives two providers the same name, SHALL be rejected with HTTP 400 and a field error, and stored settings SHALL be unchanged. Provider saves SHALL NOT return HTTP 500 for these inputs.

#### Scenario: Swap two provider names

- **GIVEN** providers `A` (id 6) and `B` (id 7)
- **WHEN** a save renames id 6 to `B` and id 7 to `A`
- **THEN** the save succeeds and id 6 is named `B` and id 7 is named `A`

#### Scenario: Duplicate names in one save

- **WHEN** a save gives two providers the name `Claude Code`
- **THEN** the save is rejected with HTTP 400 naming the duplicate and nothing is stored

<!-- @trace
source: supervisor-test-and-provider-save
updated: 2026-11-29
code:
  - AGENTS.md
  - database/repository/settings.go
tests:
  - contract-tests/ai_provider_test.go
  - controllers/settings/provider_save_test.go
  - database/repository/settings_providers_test.go
  - services/supervisor/inbox_test.go
  - services/supervisor/supervisor_test.go
-->

---
### Requirement: AI Providers hold how a tool is launched

The system SHALL store AI Providers in table `providers`, each row with its own integer id, a `kind` among `claude-code`, `cursor`, `agy` and `codex`, a display name unique among providers, a command, an args list and environment variables. An empty command SHALL mean the kind's default command; a NULL args list SHALL mean the kind's default args and an empty list SHALL mean no args. More than one provider MAY share a kind. A new database and a migrated database SHALL each have one default provider per kind with an empty command, NULL args and no environment variables, named by the kind's display name (`Claude Code`, `Cursor`, `Antigravity`, `Codex`). Launching an agent SHALL use its provider's effective command, args and environment variables, added to the process environment. The model catalog SHALL stay keyed by kind.

#### Scenario: Fresh database has four providers

- **WHEN** a new database is opened
- **THEN** `providers` has exactly one row per kind, each with empty command, NULL args and no environment variables

#### Scenario: Provider environment reaches the agent process

- **GIVEN** a `claude-code` provider with environment variable `CLAUDE_CONFIG_DIR=D:\claude-work`
- **WHEN** an agent using that provider starts
- **THEN** the agent process sees `CLAUDE_CONFIG_DIR` set to `D:\claude-work`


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
### Requirement: Agents reference a provider

Table `agents` SHALL reference a provider by `provider_id` and SHALL hold only the agent name, provider id, model, effort, good-at text and enabled flag. An agent SHALL NOT carry its own command, args or environment variables. Saving an agent whose provider id does not exist SHALL be rejected.

#### Scenario: Agent without launch fields

- **WHEN** the settings API returns an agent
- **THEN** it has `provider_id`, `model`, `effort`, `good_at` and `enabled`, and no `command`, `args` or `profile`

#### Scenario: Unknown provider rejected

- **WHEN** a settings save names an agent with a `provider_id` that does not exist
- **THEN** the save is rejected and stored settings are unchanged


<!-- @trace
source: ai-provider-entity
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/query/list_brain_profiles.go
  - cmd/rdbms/migrate/files/1795181516_update_agents_table.go
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/providers.go
  - controllers/setup/controller.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/secrets.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - pkg/rdbms/open.go
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/handshake.go
  - services/agent/codex/backend.go
  - services/agent/codex/handshake.go
  - services/agent/prober.go
  - services/agent/registry.go
  - services/agent/resolver.go
  - services/events/tables.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/detail.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-setup.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - cmd/rdbms/migrate/sessions_schema_test.go
  - contract-tests/ai_provider_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/resume_rederive_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/settings/providers_test.go
  - controllers/setup/controller_test.go
  - database/repository/session_test.go
  - database/repository/settings_agents_test.go
  - database/repository/settings_providers_test.go
  - database/repository/settings_test.go
  - database/repository/todo_integrity_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - pkg/rdbms/open_log_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/events/tables_test.go
  - services/supervisor/supervisor_test.go
-->

---
### Requirement: Migration groups agents into providers without changing behavior

Opening a database whose `agents` rows still carry `profile`, `command` and `args_json` SHALL, through a versioned migration, create the five default providers and assign each agent a provider. An agent whose effective command and args equal its kind's defaults SHALL reference that kind's default provider. Agents of the same kind sharing another effective command and args SHALL reference one additional provider of that kind with that command and args, named with the kind's display name followed by ` (2)`, ` (3)` and so on. Every agent's effective launch command and args after the migration SHALL equal those before it, and no agent SHALL be removed.

#### Scenario: Default agents join the default provider

- **GIVEN** three `claude-code` agents whose command is `claude-agent-acp` and args are `--allowedTools mcp__*`
- **WHEN** the database is opened
- **THEN** all three reference the default `Claude Code` provider

#### Scenario: Custom command gets its own provider

- **GIVEN** a `claude-code` agent whose command is `D:\tools\claude-agent-acp.cmd`
- **WHEN** the database is opened
- **THEN** it references a new provider `Claude Code (2)` with that command, and its effective launch is unchanged


<!-- @trace
source: ai-provider-entity
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/query/list_brain_profiles.go
  - cmd/rdbms/migrate/files/1795181516_update_agents_table.go
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/providers.go
  - controllers/setup/controller.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/secrets.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - pkg/rdbms/open.go
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/handshake.go
  - services/agent/codex/backend.go
  - services/agent/codex/handshake.go
  - services/agent/prober.go
  - services/agent/registry.go
  - services/agent/resolver.go
  - services/events/tables.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/detail.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-setup.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - cmd/rdbms/migrate/sessions_schema_test.go
  - contract-tests/ai_provider_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/resume_rederive_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/settings/providers_test.go
  - controllers/setup/controller_test.go
  - database/repository/session_test.go
  - database/repository/settings_agents_test.go
  - database/repository/settings_providers_test.go
  - database/repository/settings_test.go
  - database/repository/todo_integrity_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - pkg/rdbms/open_log_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/events/tables_test.go
  - services/supervisor/supervisor_test.go
-->

---
### Requirement: Provider environment variables are secrets

The settings API SHALL return every provider environment variable with its name and the secret mask as its value. A save that carries the secret mask as a value SHALL keep the stored value of that variable. Environment variable values SHALL NOT be written to logs.

#### Scenario: Value masked on read

- **GIVEN** a provider variable `ANTHROPIC_API_KEY` with a stored value
- **WHEN** the settings API is read
- **THEN** the variable is listed with the secret mask as its value

#### Scenario: Masked value kept on save

- **WHEN** settings are saved with that variable's value equal to the secret mask
- **THEN** the stored value is unchanged


<!-- @trace
source: ai-provider-entity
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/query/list_brain_profiles.go
  - cmd/rdbms/migrate/files/1795181516_update_agents_table.go
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/providers.go
  - controllers/setup/controller.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/secrets.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - pkg/rdbms/open.go
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/handshake.go
  - services/agent/codex/backend.go
  - services/agent/codex/handshake.go
  - services/agent/prober.go
  - services/agent/registry.go
  - services/agent/resolver.go
  - services/events/tables.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/detail.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-setup.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - cmd/rdbms/migrate/sessions_schema_test.go
  - contract-tests/ai_provider_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/resume_rederive_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/settings/providers_test.go
  - controllers/setup/controller_test.go
  - database/repository/session_test.go
  - database/repository/settings_agents_test.go
  - database/repository/settings_providers_test.go
  - database/repository/settings_test.go
  - database/repository/todo_integrity_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - pkg/rdbms/open_log_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/events/tables_test.go
  - services/supervisor/supervisor_test.go
-->

---
### Requirement: Settings API carries providers

The settings JSON SHALL contain `providers` as a list of objects with `id`, `kind`, `name`, `command`, `args` (null for defaults) and `env`, and SHALL contain `agents` keyed by name with `provider_id`, `model`, `effort`, `good_at` and `enabled`. A save containing an agent `command`, `args` or `profile` SHALL be rejected as an unknown field.

#### Scenario: Old agent shape rejected

- **WHEN** a settings save contains an agent with `command`
- **THEN** the save is rejected with the unknown-field error

<!-- @trace
source: ai-provider-entity
updated: 2026-12-01
code:
  - AGENTS.md
  - CHANGELOG.md
  - README.md
  - application/onboarding/query/get_checklist.go
  - application/settings/query/list_brain_profiles.go
  - cmd/rdbms/migrate/files/1795181516_update_agents_table.go
  - cmd/rdbms/migrate/files/1795850875_create_providers_table.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire_gen.go
  - contract-tests/harness/instance.go
  - contract-tests/harness/providers.go
  - controllers/setup/controller.go
  - database/models/settings.go
  - database/repository/settings.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - docs/design/implementation-gap.md
  - domain/settings/brain_probe.go
  - domain/settings/config.go
  - domain/settings/providers.go
  - domain/settings/repository.go
  - domain/settings/secrets.go
  - domain/settings/testdata/first_run_config.json
  - domain/settings/validate.go
  - pkg/rdbms/open.go
  - scripts/test-views.cjs
  - services/agent/acp/backend.go
  - services/agent/acp/handshake.go
  - services/agent/codex/backend.go
  - services/agent/codex/handshake.go
  - services/agent/prober.go
  - services/agent/registry.go
  - services/agent/resolver.go
  - services/events/tables.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/detail.js
  - views/js/settings/actions.js
  - views/js/settings/agents.js
  - views/js/settings/brain-setup.js
  - views/js/settings/form.js
  - views/js/settings/inbox-setup.js
  - views/js/settings/providers.js
  - views/js/settings/readfirst.js
tests:
  - application/onboarding/unit_test/query/get_checklist_test.go
  - application/settings/unit_test/command/save_config_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/session_schema_test.go
  - cmd/rdbms/migrate/sessions_schema_test.go
  - contract-tests/ai_provider_test.go
  - contract-tests/harness/harness_test.go
  - contract-tests/kiro_brain_test.go
  - contract-tests/resume_rederive_test.go
  - contract-tests/setup_brain_test.go
  - controllers/settings/controller_test.go
  - controllers/settings/dto/dto_test.go
  - controllers/settings/providers_test.go
  - controllers/setup/controller_test.go
  - database/repository/session_test.go
  - database/repository/settings_agents_test.go
  - database/repository/settings_providers_test.go
  - database/repository/settings_test.go
  - database/repository/todo_integrity_test.go
  - domain/settings/config_test.go
  - domain/settings/providers_test.go
  - pkg/rdbms/open_log_test.go
  - services/agent/environment_test.go
  - services/agent/prober_test.go
  - services/agent/resolver_test.go
  - services/events/tables_test.go
  - services/supervisor/supervisor_test.go
-->

---
### Requirement: Migration removes Kiro data and repoints its references

A migration SHALL remove all Kiro data in one transaction. Kiro agents are the agents whose provider has kind `kiro`, matched by joining `agents` to `providers`, never by agent name. Before deleting, it SHALL repoint every reference to a Kiro agent — `app_settings.brain_agent`, and `schedules.agent_type` and `followups.agent_type` in every status — to the replacement agent, SHALL set the model and effort fields of each repointed record (`brain_model`, `brain_effort`, `schedules.agent_model`, `followups.agent_model`) to NULL, and SHALL write one `audit_log` row per repointed record naming the table, the record id, the old agent and the new agent, with `created_at` in the offset format used by other migrations. It SHALL then delete sessions whose agent is a Kiro agent, `agent_models` rows with profile `kiro`, Kiro agents, and providers with kind `kiro`, and finally SHALL rebuild `providers` without `kiro` in the allowed values of `kind`, keeping its AUTOINCREMENT sequence, its foreign keys from `agents` and `sessions`, and their indexes.

The replacement agent SHALL be, among enabled agents on providers of kind `claude-code`, the one named `claude-code`, otherwise the first by name. If there is none, the migration SHALL create one — after deleting Kiro agents — named `claude-code` (or the next free numbered name) on the claude-code provider with the smallest id, with no model or effort; if no claude-code provider exists it SHALL first create one with default command and arguments and a free name. The replacement agent SHALL be created only when at least one reference needs repointing. On a database with no Kiro data the migration SHALL change nothing except the allowed values, and SHALL skip the rebuild when `providers` already excludes `kiro`.

#### Scenario: Brain and schedule pointed at a Kiro agent

- **GIVEN** a temporary database where `brain_agent` is a Kiro agent with a model set, an active schedule and a done followup use that agent, and an enabled agent `claude-code` exists on the Claude Code provider
- **WHEN** the migration runs
- **THEN** `brain_agent`, the schedule and the followup use `claude-code` with NULL model and effort, three `audit_log` rows describe the changes, and no provider, agent, session or model row for Kiro remains

#### Scenario: No usable claude-code agent

- **GIVEN** a temporary database with a Kiro agent referenced by `brain_agent`, and the only agent on the Claude Code provider is disabled
- **WHEN** the migration runs
- **THEN** a new enabled agent is created on the Claude Code provider and `brain_agent` points to it

#### Scenario: Database without Kiro data

- **GIVEN** a temporary database with no Kiro provider rows
- **WHEN** the migration runs
- **THEN** all other rows are unchanged, no agent is created, and a provider with kind `kiro` can no longer be inserted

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


<!-- @trace
source: app-settings-kv
updated: 2026-12-02
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/userclient/command/login.go
  - application/userclient/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1795181509_update_added_columns.go
  - cmd/rdbms/migrate/files/1796132200_update_onboarding_dismissed.go
  - cmd/rdbms/migrate/files/1796173624_update_app_settings_key_value.go
  - cmd/rdbms/migrate/files/helper.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - contract-tests/harness/instance.go
  - database/models/settings.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/settings_rows.go
  - docs/design/architecture.md
  - docs/design/go-structure.md
  - domain/settings/registry.go
  - domain/settings/repository.go
tests:
  - application/userclient/unit_test/command/login_errors_test.go
  - application/userclient/unit_test/command/login_test.go
  - cmd/rdbms/migrate/app_settings_kv_test.go
  - cmd/rdbms/migrate/inbox_todo_destination_test.go
  - cmd/rdbms/migrate/migrate_test.go
  - cmd/rdbms/migrate/onboarding_dismissed_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/scheduler_timezone_test.go
  - cmd/server/user_client_wiring_test.go
  - contract-tests/app_settings_kv_test.go
  - contract-tests/batch9_helpers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/userclient/controller_test.go
  - database/repository/settings_keyvalue_test.go
  - database/repository/settings_test.go
  - domain/settings/registry_test.go
-->

---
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


<!-- @trace
source: app-settings-kv
updated: 2026-12-02
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/userclient/command/login.go
  - application/userclient/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1795181509_update_added_columns.go
  - cmd/rdbms/migrate/files/1796132200_update_onboarding_dismissed.go
  - cmd/rdbms/migrate/files/1796173624_update_app_settings_key_value.go
  - cmd/rdbms/migrate/files/helper.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - contract-tests/harness/instance.go
  - database/models/settings.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/settings_rows.go
  - docs/design/architecture.md
  - docs/design/go-structure.md
  - domain/settings/registry.go
  - domain/settings/repository.go
tests:
  - application/userclient/unit_test/command/login_errors_test.go
  - application/userclient/unit_test/command/login_test.go
  - cmd/rdbms/migrate/app_settings_kv_test.go
  - cmd/rdbms/migrate/inbox_todo_destination_test.go
  - cmd/rdbms/migrate/migrate_test.go
  - cmd/rdbms/migrate/onboarding_dismissed_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/scheduler_timezone_test.go
  - cmd/server/user_client_wiring_test.go
  - contract-tests/app_settings_kv_test.go
  - contract-tests/batch9_helpers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/userclient/controller_test.go
  - database/repository/settings_keyvalue_test.go
  - database/repository/settings_test.go
  - domain/settings/registry_test.go
-->

---
### Requirement: Migration converts the wide app_settings row to key-value rows

A migration SHALL convert an existing wide `app_settings` table into key-value rows in one transaction: rename the old table, create the key-value table, copy each column to its key, verify the copied row count, and drop the old table. NULL values, blank strings and empty secrets SHALL NOT produce rows; other values SHALL be copied even when they equal the default; state flags SHALL produce a `true` row only when set. The migration SHALL do nothing when `app_settings` is already key-value, and earlier migrations that add `app_settings` columns SHALL skip a key-value table.

#### Scenario: Upgrade keeps every value

- **GIVEN** a temporary database with a wide `app_settings` row including a bot token, a custom MCP port, digest times and `onboarding_checklist_dismissed = 1`
- **WHEN** the migration runs
- **THEN** each value is readable under its key, the token is still masked by the settings API, and `state.onboarding_checklist_dismissed` is true

#### Scenario: Fresh database

- **WHEN** a new database is created and every migration runs
- **THEN** `app_settings` has exactly the columns `key`, `value` and `updated_at`

<!-- @trace
source: app-settings-kv
updated: 2026-12-02
code:
  - AGENTS.md
  - CHANGELOG.md
  - application/userclient/command/login.go
  - application/userclient/unit_test/fake/fake.go
  - cmd/rdbms/migrate/files/1795181509_update_added_columns.go
  - cmd/rdbms/migrate/files/1796132200_update_onboarding_dismissed.go
  - cmd/rdbms/migrate/files/1796173624_update_app_settings_key_value.go
  - cmd/rdbms/migrate/files/helper.go
  - cmd/rdbms/migrate/files/schema.sql
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - contract-tests/README.md
  - contract-tests/harness/batch11.go
  - contract-tests/harness/instance.go
  - database/models/settings.go
  - database/repository/onboarding.go
  - database/repository/settings.go
  - database/repository/settings_rows.go
  - docs/design/architecture.md
  - docs/design/go-structure.md
  - domain/settings/registry.go
  - domain/settings/repository.go
tests:
  - application/userclient/unit_test/command/login_errors_test.go
  - application/userclient/unit_test/command/login_test.go
  - cmd/rdbms/migrate/app_settings_kv_test.go
  - cmd/rdbms/migrate/inbox_todo_destination_test.go
  - cmd/rdbms/migrate/migrate_test.go
  - cmd/rdbms/migrate/onboarding_dismissed_test.go
  - cmd/rdbms/migrate/providers_test.go
  - cmd/rdbms/migrate/remove_kiro_test.go
  - cmd/rdbms/migrate/scheduler_timezone_test.go
  - cmd/server/user_client_wiring_test.go
  - contract-tests/app_settings_kv_test.go
  - contract-tests/batch9_helpers_test.go
  - contract-tests/remove_kiro_upgrade_test.go
  - controllers/userclient/controller_test.go
  - database/repository/settings_keyvalue_test.go
  - database/repository/settings_test.go
  - domain/settings/registry_test.go
-->

---
### Requirement: Claude Providers name their account folder

A provider of kind `claude-code` SHALL have an account folder `config_dir`, stored in `providers.config_dir`; providers of other kinds SHALL have none, and a save that gives one SHALL be refused naming the provider. An empty `config_dir` SHALL mean the default Claude login of the machine and SHALL launch exactly as before. A non-empty `config_dir` SHALL be trimmed, MAY start with `~` for the home folder, and after that expansion and cleaning SHALL be an absolute path on a local drive (on Windows a drive letter followed by a colon; a UNC or device path such as `\\server\share`, `//server/share` or `\\?\…` SHALL be refused); otherwise the save SHALL be refused naming the provider. A stored value that does not pass this check SHALL NOT be used: the provider SHALL NOT start and no file in it SHALL be read. Two providers SHALL NOT share a non-empty `config_dir` after expansion and cleaning, compared without regard to case on Windows; this is checked by the application, and the database SHALL only check that a non-empty `config_dir` belongs to a `claude-code` provider. Launching an agent of such a provider SHALL add `CLAUDE_CONFIG_DIR=<expanded config_dir>` to its process environment, after the provider's environment variables. A provider environment variable named `CLAUDE_CONFIG_DIR`, compared without regard to case, SHALL be refused on save naming the provider. The settings API SHALL return `config_dir` as stored, unmasked. Existing providers SHALL get an empty `config_dir` and launch unchanged.

#### Scenario: Work account launches with its folder

- **GIVEN** provider `Claude（工作）` of kind `claude-code` with `config_dir` `C:\Users\me\.claude-work`
- **WHEN** an agent of that provider starts
- **THEN** its process environment has `CLAUDE_CONFIG_DIR=C:\Users\me\.claude-work`

#### Scenario: Empty folder keeps the default login

- **GIVEN** provider `Claude Code` with an empty `config_dir`
- **WHEN** an agent of that provider starts
- **THEN** its process environment has no `CLAUDE_CONFIG_DIR` added by telebrain

#### Scenario: Folder in the environment variables is refused

- **WHEN** settings are saved with provider `Claude（工作）` holding an environment variable `claude_config_dir`
- **THEN** the save is refused naming `Claude（工作）` and nothing is stored

#### Scenario: Network folder is refused

- **WHEN** settings are saved with `config_dir` `//server/share`
- **THEN** the save is refused naming the provider and no network path is opened

#### Scenario: Relative folder is refused

- **WHEN** settings are saved with `config_dir` `claude-work`
- **THEN** the save is refused naming the provider

---
### Requirement: A Claude Provider without a login does not start

When an agent of a `claude-code` provider with a non-empty `config_dir` is to start, and that folder holds no `.credentials.json` and the provider's environment variables hold neither `ANTHROPIC_API_KEY` nor `ANTHROPIC_AUTH_TOKEN`, the start SHALL fail with an error that names the provider and says its account folder is not logged in, and SHALL NOT fall back to another folder or the default login. A provider with an empty `config_dir` SHALL NOT be checked this way.

#### Scenario: Folder not logged in

- **GIVEN** provider `Claude（工作）` with `config_dir` `C:\Users\me\.claude-work` that has no `.credentials.json`
- **WHEN** a schedule of an agent of that provider runs
- **THEN** the run fails with an error naming `Claude（工作）` and saying it is not logged in
- **AND** no agent process starts

---
### Requirement: Changing an account folder starts its conversations again

When a save changes the `config_dir` of a provider, every live brain session of the main conversation or a topic whose agent uses that provider SHALL end, the main conversation first asking it for a continuation summary as `/agent` does, and the next turn SHALL open a new session with the new folder. A studio whose PM uses that provider SHALL have its PM renewed from its notes before its next turn. Running workers, sub-workers and scheduled runs SHALL NOT be stopped; the agents they start after the save SHALL use the new folder.

#### Scenario: Main conversation continues from a summary

- **GIVEN** the brain agent uses provider `Claude（工作）` and the main conversation has a live session
- **WHEN** the owner changes the provider's `config_dir` and saves
- **THEN** the session ends after a summary, and the next message opens a session with the new folder that receives the summary
