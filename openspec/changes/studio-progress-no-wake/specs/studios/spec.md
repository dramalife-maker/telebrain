## MODIFIED Requirements

### Requirement: Worker events reach the PM by push

The system SHALL write a `started` event when a worker turn starts and a `done` or `failed` event when it ends. A worker SHALL be able to write `progress`, `blocked` and `done` events with `studio_event`, each with a summary of 1 to 200 characters; a longer summary SHALL be refused. Each worker event SHALL be queued for the PM, in order, with the task id, title and event summary inside an untrusted block. A `blocked` or `done` event SHALL be sent to the PM as a later turn. A `progress` event SHALL NOT give the PM a turn or open a PM by itself: it SHALL wait in the queue and be sent, oldest first, in the same turn as the next queued item that gives the PM a turn, before that item's text. A queued item read back from the database after a restart SHALL give the PM a turn. An event of a sub-worker SHALL go to its parent worker the same way and SHALL NOT go to the PM.

#### Scenario: Blocked worker reaches the PM

- **GIVEN** the PM of `W-1` is idle and task `整理 TODO` is running
- **WHEN** its worker calls `studio_event` with kind `blocked` and summary `找不到 TODO 檔`
- **THEN** the PM receives a prompt holding `找不到 TODO 檔` and the task title inside an untrusted block

#### Scenario: Progress waits for the next PM turn

- **GIVEN** the PM of `W-1` is idle and task `整理 TODO` is running
- **WHEN** its worker calls `studio_event` with kind `progress` and summary `讀完一半`, then with kind `progress` and summary `快好了`, then with kind `done` and summary `整理完了`, and its turn ends
- **THEN** the PM receives no prompt for either progress event on its own
- **AND** the PM receives one prompt holding `讀完一半`, `快好了` and `整理完了` in that order

#### Scenario: Sub-worker event goes to its parent

- **WHEN** a sub-worker of task `整理 TODO` calls `studio_event` with kind `done`
- **THEN** the parent worker receives the event as a later prompt
- **AND** the PM receives nothing for it
