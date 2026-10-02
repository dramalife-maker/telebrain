## MODIFIED Requirements

### Requirement: A single prompt execution has a bounded timeout

When sending a prompt to an already-initialized agent session and waiting for its completion response, the system SHALL treat the wait as an idle timeout: the system SHALL abandon the prompt as a timeout failure only when no observable ACP activity has occurred for at least 10 minutes while that prompt is still unfinished. Observable ACP activity SHALL include every received ACP session notification for that session (whether or not it is translated into an application-level agent event) and every permission request received for that session. Wall-clock duration alone SHALL NOT cause a timeout while such activity continues to arrive within each 10-minute idle window. When the idle timeout fires, the system SHALL treat the prompt execution as a timeout failure and terminate the underlying agent process (and any process it spawned). The user-visible timeout error text for this failure SHALL describe lack of activity (not merely lack of a completion response).

#### Scenario: Prompt stays idle with no completion and no activity

- **WHEN** an agent session has completed initialization
- **AND** a subsequently sent prompt produces neither a completion response nor any observable ACP activity for 10 minutes
- **THEN** the system SHALL return a timeout failure no later than 10 minutes after the last observable ACP activity (or after the prompt was sent if no activity ever occurred)
- **AND** the underlying agent process SHALL be terminated as part of returning that failure

#### Scenario: Prompt completion arrives before the idle window elapses

- **WHEN** a sent prompt produces a completion response before 10 minutes of idle time elapse
- **THEN** the system SHALL return that response normally without any timeout-related interruption

#### Scenario: Ongoing activity extends a long prompt past ten minutes of wall-clock time

- **WHEN** a sent prompt remains unfinished for more than 10 minutes of wall-clock time
- **AND** observable ACP activity continues to arrive such that no idle gap reaches 10 minutes
- **THEN** the system SHALL NOT treat that prompt as a timeout failure solely because wall-clock time exceeded 10 minutes
- **AND** the system SHALL keep waiting for completion under the idle-timeout rule

#### Scenario: Timeout error text describes idle inactivity

- **WHEN** a prompt execution fails because the idle timeout fired
- **THEN** the timeout error text presented to callers SHALL indicate that the idle activity limit was exceeded
