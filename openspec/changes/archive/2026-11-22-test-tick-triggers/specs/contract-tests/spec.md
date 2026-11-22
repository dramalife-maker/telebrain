## ADDED Requirements

### Requirement: Timer-driven scenarios use tick triggers

Contract tests for heartbeat and proactive advice SHALL drive ticks through the test tick trigger routes instead of waiting for background timers: positive scenarios SHALL assert right after the triggered tick returns, and negative scenarios SHALL assert on the returned skip outcome together with the absence of side effects. These tests SHALL keep passing against the Rust executable, and none of them SHALL wait for a background timer interval.

#### Scenario: Negative heartbeat scenario without waiting

- **GIVEN** heartbeat is disabled
- **WHEN** the test triggers one heartbeat tick
- **THEN** the tick reports a skip and the fake agent and fake Bot API received nothing, without the test waiting for any interval
