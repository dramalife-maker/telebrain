## ADDED Requirements

### Requirement: Update stream idle stall triggers reconnect

While the long-lived receive loop is active, the system SHALL treat a period with no successfully received MTProto update from the update stream as a stall. The idle limit SHALL be 300 seconds by default. When that limit is exceeded, the system SHALL log a warning that names the stall, end the current receive loop iteration without counting it as a session-auth failure, and reconnect a new update source. Successful receipt of any update from the stream SHALL reset the idle timer, including updates that are later skipped by mapping or inbox gates.

#### Scenario: Idle timeout reconnects the update source

- **WHEN** the receive loop is active and no update is received from the update stream for 300 seconds
- **THEN** the system logs a stall warning
- **THEN** the current update source is dropped and a new receive connection is started

##### Example: five-minute idle

- **GIVEN** receive is active and the last stream update was at T0
- **WHEN** the clock reaches T0 + 300 seconds with no further stream updates
- **THEN** a stall reconnect is attempted

#### Scenario: Stream update resets the idle timer

- **WHEN** an MTProto update is successfully read from the update stream before the idle limit
- **THEN** the idle timer restarts from that moment
- **THEN** no stall reconnect is triggered solely by wall-clock time since loop start

#### Scenario: Stall reconnect does not disable inbox

- **WHEN** a stall reconnect occurs
- **THEN** the system does not mark the inbox session as requiring re-login
- **THEN** the system does not apply the session-failure exhausted path used for auth/connect failures

### Requirement: Receive task reconnects until shutdown

After the receive loop iteration ends for a non-shutdown reason (including stall reconnect and clean stream end), the system SHALL start another connection attempt while the application remains running and shutdown has not been signaled. When shutdown or settings restart signals stop, the system SHALL stop reconnecting and end the receive task.

#### Scenario: Non-shutdown loop exit reconnects

- **WHEN** the current receive loop iteration ends without a shutdown signal
- **THEN** the system attempts to connect a new update source and continue receiving

#### Scenario: Shutdown stops reconnecting

- **WHEN** application shutdown or settings restart signals the receive task to stop
- **THEN** the receive task does not open a new update source after the signal

### Requirement: Receive health is observable

The system SHALL expose receive health including whether the receive loop is marked active, the timestamp of the last successfully read stream update when known, and the count of stall-triggered reconnects in the current process. The user-client status API SHALL include these fields alongside the existing connected flag.

#### Scenario: Status API reports receive health fields

- **WHEN** a client calls the user-client status endpoint while a session file is configured
- **THEN** the JSON includes `receive_active`, `last_update_at` (RFC3339 string or null), and `stall_reconnect_count`
