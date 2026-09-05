## ADDED Requirements

### Requirement: Session failure stops the receive loop after retries

When the long-lived user-client receive loop encounters repeated session or connection failures beyond the configured retry budget, the system SHALL stop receive, disable inbox according to existing session-failure policy, and alert on the bot home destination. Transient failures that recover within budget SHALL NOT disable inbox and SHALL NOT alert.

#### Scenario: Transient failure recovers without alert

- **WHEN** the receive loop hits a transient connection error
- **AND** the next attempt succeeds within the retry budget
- **THEN** inbox remains enabled
- **THEN** no session-failure alert is sent

#### Scenario: Exhausted retries disable and alert

- **WHEN** receive failures exceed the retry budget
- **THEN** inbox receive stops
- **THEN** the operator is alerted on the bot home destination
- **THEN** settings treat the client as needing re-login
