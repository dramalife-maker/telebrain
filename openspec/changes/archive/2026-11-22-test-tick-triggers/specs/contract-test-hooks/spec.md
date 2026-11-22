## ADDED Requirements

### Requirement: Test tick triggers

When the environment variable `TELEBRAIN_TEST_TICK_TRIGGERS` is `1` at startup, the system SHALL expose same-origin loopback HTTP routes that run exactly one heartbeat tick or one proactive-advice tick synchronously, using the same code path as the background timers, and SHALL respond only after the tick finishes with a JSON body describing the outcome, including whether work ran and, when skipped, the skip reason. The routes SHALL be protected by the existing same-origin and host checks, SHALL NOT appear in the settings page, and SHALL NOT be stored in the database. When the routes are enabled, startup SHALL log one warning. When the variable is unset or has any other value, the routes SHALL respond 404 and background timer behavior SHALL be unchanged.

#### Scenario: Heartbeat tick runs on demand

- **GIVEN** `TELEBRAIN_TEST_TICK_TRIGGERS=1`, heartbeat enabled and a non-empty `HEARTBEAT.md`
- **WHEN** a client calls the heartbeat tick route
- **THEN** the main session receives the heartbeat prompt before the response returns, and the response reports that the tick ran

#### Scenario: Skipped tick reports the reason

- **GIVEN** `TELEBRAIN_TEST_TICK_TRIGGERS=1` and the current time outside the configured active hours
- **WHEN** a client calls the heartbeat tick route
- **THEN** the response reports a skip with the outside-active-hours reason and no prompt is sent

#### Scenario: Disabled by default

- **WHEN** `TELEBRAIN_TEST_TICK_TRIGGERS` is not set and a client calls a tick route
- **THEN** the response is 404
