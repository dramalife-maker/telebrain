## MODIFIED Requirements

### Requirement: Worker events reach the PM by push

The system SHALL write a `started` event when a worker turn starts and a `done` or `failed` event when it ends. A worker SHALL be able to write `progress`, `blocked` and `done` events with `studio_event`, each with a summary of 1 to 200 characters; a longer summary SHALL be refused. Each worker event SHALL be queued for the PM, in order, with the task id, title and event summary inside an untrusted block. A `blocked` or `done` event SHALL be sent to the PM as a later turn. A `progress` event SHALL NOT give the PM a turn or open a PM by itself: it SHALL wait in the queue and be sent, oldest first, in the same turn as the next queued item that gives the PM a turn, before that item's text. A `progress` event waiting this way SHALL be kept in memory only: it SHALL NOT be stored in the PM queue, SHALL NOT count in the number of messages that wait for the PM, and SHALL NOT be sent after a restart (its event row stays). Any other queued item is stored and, read back after a restart, gives the PM a turn. When a PM turn that carries waiting progress is interrupted and its item is put back, the progress text SHALL stay with that item. An event of a sub-worker SHALL go to its parent worker the same way and SHALL NOT go to the PM.

#### Scenario: Blocked worker reaches the PM

- **GIVEN** the PM of `W-1` is idle and task `整理 TODO` is running
- **WHEN** its worker calls `studio_event` with kind `blocked` and summary `找不到 TODO 檔`
- **THEN** the PM receives a prompt holding `找不到 TODO 檔` and the task title inside an untrusted block

#### Scenario: Progress waits for the next PM turn

- **GIVEN** the PM of `W-1` is idle and task `整理 TODO` is running
- **WHEN** its worker calls `studio_event` with kind `progress` and summary `讀完一半`, then with kind `progress` and summary `快好了`, then with kind `done` and summary `整理完了`, and its turn ends
- **THEN** the PM receives no prompt for either progress event on its own
- **AND** the PM receives one prompt holding `讀完一半`, `快好了` and `整理完了` in that order

#### Scenario: Waiting progress is not stored

- **GIVEN** the PM of `W-1` is closed and a worker of `W-1` runs
- **WHEN** the worker calls `studio_event` with kind `progress` and summary `讀完一半`
- **THEN** no PM opens and the studio shows no waiting message for it
- **WHEN** the worker then calls `studio_event` with kind `blocked` and summary `缺權限`
- **THEN** a PM opens and receives one prompt holding `讀完一半` before `缺權限`

#### Scenario: Sub-worker event goes to its parent

- **WHEN** a sub-worker of task `整理 TODO` calls `studio_event` with kind `done`
- **THEN** the parent worker receives the event as a later prompt
- **AND** the PM receives nothing for it

### Requirement: Pausing a studio

`POST /api/studios/{id}/pause` SHALL set the studio's status to `paused` and `POST /api/studios/{id}/resume` back to `active`; both SHALL answer with the studio. The status SHALL be kept across restarts. While a studio is paused, no task SHALL start and the PM SHALL NOT be given a turn or renewed; owner messages, new tasks and worker events other than `progress` SHALL be stored and wait in order, a `progress` event SHALL wait in memory as described in "Worker events reach the PM by push", and running workers SHALL finish the turn they are in. Resuming SHALL give the PM what waits in order and start queued tasks under the studio limits. The console SHALL offer `暫停工作室` in the studio's `…` menu, show `已暫停` with a line saying what waits while paused, and offer `繼續` in the same place.

#### Scenario: Pausing a studio keeps what waits

- **GIVEN** studio `W-1` is paused
- **WHEN** the owner sends two messages
- **THEN** both messages are stored and the PM receives neither

#### Scenario: Paused queue survives a restart

- **GIVEN** studio `W-1` is paused, the owner sent a message and a worker pushed a `blocked` event
- **WHEN** telebrain restarts and the owner resumes the studio
- **THEN** the PM receives the message and then the event

#### Scenario: Paused studio starts no task

- **GIVEN** studio `W-1` is paused with two running tasks and one queued task
- **WHEN** the owner stops one running task
- **THEN** the queued task stays `queued`

#### Scenario: Resuming a studio continues in order

- **GIVEN** studio `W-1` was paused while two owner messages and a queued task waited
- **WHEN** the owner resumes it
- **THEN** the PM receives the two messages in order and the queued task starts
