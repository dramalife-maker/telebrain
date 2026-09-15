## ADDED Requirements

### Requirement: Live receive Client is published for oversized document fetch

When the long-lived user-client receive loop holds an authorized grammers `Client`, the system SHALL publish a clone of that `Client` for oversized document fetch and SHALL clear it when the receive loop stops, reconnects away from that `Client`, or the process shuts down. The system SHALL NOT open a second session file to serve document fetch. Callers SHALL use the published `Client` concurrently with update consumption, the same way dialog listing already clones the `Client`.

#### Scenario: Connect publishes the Client

- **WHEN** `GrammersUpdateSource` connects with a valid authorized session
- **THEN** a clone of that `Client` is available to oversized document fetch

#### Scenario: Stop clears the Client

- **WHEN** the receive loop ends or the update source is dropped
- **THEN** oversized document fetch no longer sees a live `Client`

#### Scenario: No session publishes nothing

- **WHEN** no valid user-client session exists and the receive loop is not started
- **THEN** oversized document fetch has no live `Client`
