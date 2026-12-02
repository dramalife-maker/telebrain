# brain-briefing-settings Specification

## Purpose

TBD - created by archiving change 'sqlite-brain-briefing'. Update Purpose after archive.

## Requirements

### Requirement: Brain briefing template is stored and assembled from settings

The system SHALL load the main-chat brain briefing body from the setting `brain.briefing` of `app_settings` when that value has a row and is not blank after trimming. When the key has no row or the stored value is blank, the system SHALL use a built-in default template that includes the product-required briefing points (including FYR reference semantics, durable memory tool names, richMessage format guidance, the distinction between `schedule_add` for user-facing timed reminders and `followup_add` for post-handoff non-blocking MCP progress tracking, guidance to end the turn after creating a followup rather than looping status polls in the same turn, and the `{{operator}}` placeholder in operator-address guidance). The system SHALL inject placeholders as follows: every literal `{{operator}}` SHALL be replaced by the trimmed `operator_salutation` or by an empty string when that value is null or blank; when the template contains the literal placeholder `{{agents}}`, that placeholder SHALL be replaced by the agent list lines; when `{{agents}}` is absent, the system SHALL append the agent list after the template. Absence of `{{operator}}` SHALL NOT cause the system to append a salutation sentence. Saving a new template SHALL NOT resend briefing into an already-open ACP session; only subsequently created or rebuilt sessions SHALL receive the updated briefing.

#### Scenario: Null briefing uses built-in default

- **WHEN** `app_settings` has no row for `brain.briefing`
- **AND** a new main-chat brain session is opened
- **THEN** the session receives a briefing derived from the built-in default template with the current enabled agents injected and `{{operator}}` substituted per salutation rules

#### Scenario: Built-in default distinguishes schedule and followup

- **WHEN** `app_settings` has no row for `brain.briefing`
- **AND** a new main-chat brain session is opened
- **THEN** the briefing text names `schedule_add` as the timed-reminder path
- **AND** the briefing text names `followup_add` as the post-handoff progress-tracking path
- **AND** the briefing text tells the brain to end the turn after creating a followup instead of looping status polls in the same turn

#### Scenario: Custom template with agents placeholder

- **WHEN** `brain_briefing` is set to text containing `{{agents}}`
- **AND** at least one enabled agent exists
- **AND** a new main-chat session is opened
- **THEN** the briefing contains the custom text with `{{agents}}` replaced by that agent's list lines
- **AND** the literal substring `{{agents}}` does not remain in the sent briefing

#### Scenario: Custom template with operator placeholder

- **WHEN** `brain_briefing` is set to text containing `{{operator}}`
- **AND** `operator_salutation` is `阿明`
- **AND** a new main-chat session is opened
- **THEN** the briefing contains `阿明` where `{{operator}}` was
- **AND** the literal substring `{{operator}}` does not remain

#### Scenario: Saving briefing does not rebrief an open session

- **WHEN** a main-chat session is already open
- **AND** an operator updates `brain_briefing` via settings save
- **THEN** the system does not send a new briefing turn to that already-open session solely because of the save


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
### Requirement: Built-in brain briefing default is readable by Settings

The system SHALL expose the same built-in default brain briefing template used for session assembly as a read-only value on the settings config GET response under `defaults.brain_briefing`. That value SHALL include the `{{agents}}` placeholder and the `{{operator}}` placeholder. Settings save (PUT) SHALL NOT persist `defaults` as part of `app_settings`.

#### Scenario: Config GET includes default briefing text

- **WHEN** an operator requests the settings config
- **THEN** the response includes `defaults.brain_briefing` equal to the built-in default template string used when `brain_briefing` is null

#### Scenario: PUT ignores defaults payload

- **WHEN** settings are saved with or without a `defaults` object in the request body
- **THEN** persistence of `app_settings.brain_briefing` depends only on `brain.briefing`

<!-- @trace
source: operator-salutation
updated: 2026-09-05
code:
  - src/db/settings.rs
  - src/config.rs
  - src/db/schema.sql
  - src/brain.rs
  - src/settings/page.html
  - src/settings/tests.rs
  - src/main.rs
  - src/db/store.rs
-->