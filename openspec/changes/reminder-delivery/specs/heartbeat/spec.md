## MODIFIED Requirements

### Requirement: Heartbeat reports each finding once per state

The system SHALL record each reported finding by subject (todo or Advice id) and state. A finding SHALL be reported when its subject has never been reported in that state; `overdue`, `inbox_stale`, and `stuck` findings SHALL additionally be reported again at most once per Taiwan day, at the first tick of the day that finds them. A change of state (for example `due_soon` to `overdue`) SHALL be reported. Findings SHALL be recorded as reported only when the turn delivered a message. A finding whose subject another source reminded less than 4 hours earlier, as recorded by the shared reminder delivery, SHALL be left out of the turn and not recorded, so a later tick can report it. A delivered heartbeat message SHALL record its findings, except the briefing, in the shared reminder delivery.

#### Scenario: Same finding is not repeated

- **GIVEN** a `due_soon` todo was reported at 15:30
- **WHEN** ticks run at 16:00 and 16:30
- **THEN** the todo is not in their findings

#### Scenario: Escalation is reported

- **GIVEN** a todo reported as `due_soon` at 15:30 with due time 17:00
- **WHEN** a tick runs at 17:30 and the todo is still open
- **THEN** it is reported as `overdue`

#### Scenario: Stale Advice reminded once next day

- **GIVEN** an Advice reported as `inbox_stale` yesterday and still unhandled
- **WHEN** the first tick today and a later tick today run
- **THEN** only the first tick today reports it

#### Scenario: Finding just reminded elsewhere waits

- **GIVEN** the hourly summary of automatic asking at 10:30 listed a message sent for Advice 42
- **WHEN** the heartbeat at 12:00 finds Advice 42 stale
- **THEN** Advice 42 is not in the 12:00 turn
- **AND** a tick at or after 14:30 may report it
