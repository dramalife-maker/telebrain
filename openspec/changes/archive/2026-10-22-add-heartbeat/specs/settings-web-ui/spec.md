## ADDED Requirements

### Requirement: Settings page edits heartbeat settings

The settings page SHALL provide a heartbeat section with an enable toggle, an interval in minutes, and an optional active-hours field in `HH:MM-HH:MM` form. The section SHALL show the currently stored values on load and submit them with the rest of the settings on save. Invalid values SHALL be reported using the page's existing field-error display and SHALL NOT be saved.

#### Scenario: Stored values are shown

- **GIVEN** stored heartbeat settings are enabled, interval 15, active hours `08:00-23:00`
- **WHEN** the settings page loads
- **THEN** the heartbeat section shows enabled, 15, and `08:00-23:00`

#### Scenario: Enabling the heartbeat persists

- **WHEN** the user turns on the toggle and saves
- **THEN** the stored `heartbeat_enabled` becomes true

#### Scenario: Malformed active hours are reported

- **WHEN** the user enters `25:00-26:00` as active hours and saves
- **THEN** the page reports a field error and nothing is saved
