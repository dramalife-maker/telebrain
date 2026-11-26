## ADDED Requirements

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
