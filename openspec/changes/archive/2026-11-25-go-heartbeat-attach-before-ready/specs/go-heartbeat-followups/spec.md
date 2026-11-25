## ADDED Requirements

### Requirement: Heartbeat is attached before startup is announced

The heartbeat of a conversation run SHALL be attached before the startup greeting is sent. A heartbeat tick requested after the greeting SHALL be handled by the heartbeat and SHALL NOT report `heartbeat_unavailable` because attachment has not finished.

#### Scenario: Tick right after the greeting

- **GIVEN** heartbeat attachment is delayed by an injected wait during startup and the checklist file is missing
- **WHEN** a heartbeat tick is requested immediately after the greeting is sent
- **THEN** the tick reports the missing-checklist skip reason, not `heartbeat_unavailable`
