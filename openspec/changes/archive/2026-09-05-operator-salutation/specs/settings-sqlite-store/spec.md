## ADDED Requirements

### Requirement: app_settings stores operator_salutation

The settings SQLite schema SHALL include `app_settings.operator_salutation` as a nullable TEXT column. Loading settings into memory Config SHALL map a non-blank value to `brain.operator_salutation` and map null or blank-after-trim to `None`. Persisting Config SHALL write null when the option is absent or blank after trim. Existing databases without the column SHALL receive it via schema ensure on open.

#### Scenario: New database has operator_salutation column

- **WHEN** a new settings database is created
- **THEN** `app_settings` has a nullable `operator_salutation` column

#### Scenario: Legacy database gains the column

- **WHEN** an older database lacking `operator_salutation` is opened
- **THEN** schema ensure adds the nullable column without wiping other settings

#### Scenario: Blank salutation stored as null

- **WHEN** Config is saved with `brain.operator_salutation` as whitespace-only
- **THEN** the row stores `operator_salutation` as NULL
