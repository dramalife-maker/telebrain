## ADDED Requirements

### Requirement: app_settings stores heartbeat settings

The `app_settings` table SHALL include `heartbeat_enabled` (integer, default 0), `heartbeat_interval_minutes` (integer, default 30), and `heartbeat_active_hours` (nullable TEXT in `HH:MM-HH:MM` form). Opening or migrating a store SHALL ensure these columns exist without altering other settings. Load and save SHALL round-trip them through the in-memory `Config.heartbeat`. A blank or missing `active_hours` SHALL be persisted as NULL and loaded as absent. Loading SHALL fail validation when `interval_minutes` is less than 1 or `active_hours` is malformed or has equal start and end.

#### Scenario: Legacy database gains the heartbeat columns

- **GIVEN** a database whose `app_settings` has no heartbeat columns
- **WHEN** the store opens
- **THEN** the three heartbeat columns exist, `enabled` is false, and interval is 30, with all other settings unchanged

#### Scenario: Heartbeat settings round-trip

- **WHEN** settings are saved with heartbeat enabled, interval 15, and active hours `08:00-23:00`, then loaded
- **THEN** the loaded `Config.heartbeat` has those same values

#### Scenario: Blank active hours stored as NULL

- **WHEN** settings are saved with `active_hours` as an empty string
- **THEN** `heartbeat_active_hours` for id=1 is NULL and load returns no active-hours restriction

#### Scenario: Invalid interval is rejected

- **WHEN** settings are saved with `interval_minutes` equal to 0
- **THEN** validation fails and nothing is written

### Requirement: Saving from the settings page preserves heartbeat values

Saving settings through the settings API SHALL persist the heartbeat values present in the submitted payload. A payload that omits `heartbeat` SHALL leave the stored heartbeat values unchanged rather than resetting them to defaults.

#### Scenario: Payload without heartbeat keeps stored values

- **GIVEN** stored heartbeat settings are enabled with interval 15
- **WHEN** a save request arrives whose JSON has no `heartbeat` key
- **THEN** the stored heartbeat settings remain enabled with interval 15
