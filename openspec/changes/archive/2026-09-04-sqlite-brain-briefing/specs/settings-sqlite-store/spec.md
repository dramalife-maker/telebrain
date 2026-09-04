## ADDED Requirements

### Requirement: app_settings stores optional brain briefing template

The `app_settings` table SHALL include a nullable `brain_briefing` TEXT column. Opening or migrating a store SHALL ensure that column exists. Load and save of runtime settings SHALL round-trip `brain.briefing` in the in-memory config: a missing or empty string on save SHALL persist NULL; a NULL in the database SHALL surface as an absent or empty briefing value to callers.

#### Scenario: Column present after connect

- **WHEN** the application opens a database
- **THEN** `app_settings` has a `brain_briefing` column

#### Scenario: Empty string saves as NULL

- **WHEN** settings are saved with `brain.briefing` set to an empty string
- **THEN** `app_settings.brain_briefing` for id=1 is NULL

