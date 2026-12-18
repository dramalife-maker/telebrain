## Purpose

Lets the owner hand a task to a studio: an AI window session that opens worker sessions, receives their events by push, and returns one short report to the coordinator, while the owner sees every session's state and can stop any of them.

## ADDED Requirements

### Requirement: Studio records

A studio SHALL have an integer id shown with prefix `W-`, a name of 1 to 40 characters unique without regard to letter case, a purpose of 0 to 200 characters, an AI Provider whose kind is `claude-code`, the projects it may use, a window model and a window effort (empty meaning the global setting) and a status. A studio SHALL NOT depend on any configured agent. Creating a studio SHALL create its folder `<data folder>/studios/<number>/` in the folder that holds the database, where number is the integer of its id. Ids with prefix `W` SHALL be read wherever entity ids are read, and an id of another kind SHALL be refused naming the expected kind. Every studio session SHALL use the `claude-code` agent.

#### Scenario: Creating a studio makes its folder

- **WHEN** the owner creates studio `整理` with purpose `整理專案 TODO`
- **THEN** a studio with id `W-1` exists
- **AND** the folder `<data folder>/studios/1/` exists

#### Scenario: Studio works without an agent named claude-code

- **GIVEN** no configured agent is named `claude-code` and provider `Claude` has kind `claude-code`
- **WHEN** the owner creates studio `整理` with provider `Claude` and assigns it a task
- **THEN** a window session opens with the launch of provider `Claude`

#### Scenario: Provider of another kind is refused

- **WHEN** the owner creates a studio with a provider whose kind is `codex`
- **THEN** the request fails with 400 and no studio is added

#### Scenario: Duplicate name is refused

- **GIVEN** studio `整理` exists
- **WHEN** the owner creates studio `整理`
- **THEN** the request fails with 409 and no studio is added

### Requirement: Assigning a task opens a fresh window

Assigning a task (1 to 2000 characters) to a studio SHALL store the task text and a title made of the first 100 characters of its first non-blank line, open a new window session in the studio folder with the studio's window model and effort, write an `assigned` event and a `started` event, and send an opening prompt that states the session is the studio window, tells it to follow the studio flow skill, lists its tools and the report limits, and then gives the task text. A studio SHALL NOT have two running window sessions; assigning while one runs SHALL fail with 409, also when two assignments arrive at the same time. A session counts as running from its start until it is done, failed or stopped, whether it is in a turn, idle or blocked.

#### Scenario: Assignment starts a window

- **GIVEN** studio `W-1` with window model `opus` and effort `high` and no running session
- **WHEN** the owner assigns `整理 telebrain 的 TODO 清單`
- **THEN** a window session of studio `W-1` is running with model `opus` and effort `high` and working folder `<data folder>/studios/1/`
- **AND** studio `W-1` has events `assigned` and `started`

#### Scenario: Second assignment while a window runs

- **GIVEN** studio `W-1` has a running window session
- **WHEN** the owner assigns another task to `W-1`
- **THEN** the request fails with 409 and no session is opened

### Requirement: Studio tools by role

Each studio session SHALL receive a run token that allows only the tools of its role: a window session SHALL be able to call `studio_spawn` and `studio_report` only, and a worker session SHALL be able to call `studio_event` only. Studio sessions SHALL NOT be able to call `send_message` or any other telebrain tool outside their role. Every other tool request SHALL be decided by the same permission gate as an agent schedule: reading files and the read-only web tools are allowed, file changes stay in the studio folder and the writable projects among the studio's projects and may not change the CLI configuration, and commands run only when the studio's projects include a writable project. A run token SHALL be revoked when its session ends, is stopped or times out.

#### Scenario: Worker cannot spawn

- **WHEN** a worker session calls `studio_spawn`
- **THEN** the call fails and no session is opened

#### Scenario: Window cannot send messages

- **WHEN** a window session calls `send_message`
- **THEN** the call fails and nothing is sent

### Requirement: Window opens workers

`studio_spawn` SHALL take a task of 1 to 2000 characters and an optional model and effort. A model SHALL be one enabled for `claude-code` in the model catalog and an effort SHALL pass the same check as the effort setting; otherwise the call SHALL fail with an error naming the rejected value. Without a model or effort the worker SHALL use the global setting. On success the worker SHALL open in the studio folder and receive the task as its first prompt.

#### Scenario: Worker with its own model

- **WHEN** the window of `W-1` calls `studio_spawn` with task `列出 TODO`, model `sonnet` and effort `low`
- **THEN** a worker session of `W-1` runs with model `sonnet` and effort `low`

#### Scenario: Unknown model is refused

- **WHEN** the window calls `studio_spawn` with model `gpt-9`
- **THEN** the call fails with an error naming `gpt-9`
- **AND** no worker is opened

### Requirement: Worker events reach the window by push

The system SHALL write a `started` event when a worker turn starts and a `done` or `failed` event when it ends. A worker SHALL be able to write `progress`, `blocked` and `done` events with `studio_event`, each with a summary of 1 to 200 characters; a longer summary SHALL be refused. Each worker event SHALL be queued for the worker's window and sent to the window as its next prompt, one turn at a time, with the event summary inside an untrusted block.

#### Scenario: Blocked worker reaches the window

- **GIVEN** a window of `W-1` is idle and its worker is running
- **WHEN** the worker calls `studio_event` with kind `blocked` and summary `找不到 TODO 檔`
- **THEN** studio `W-1` has a `blocked` event with that summary
- **AND** the window receives a prompt holding `找不到 TODO 檔` inside an untrusted block

#### Scenario: Events wait while the window is busy

- **GIVEN** the window of `W-1` is in a turn
- **WHEN** its worker writes two events
- **THEN** the window receives them as two later turns in the order written

### Requirement: Window report goes to the coordinator

`studio_report` SHALL take a conclusion of one line and 1 to 60 characters, a summary of 1 to 300 characters, a blocker of 0 to 100 characters, a needs-decision flag and 0 to 5 evidence items of at most 200 characters each; a value over its limit SHALL fail the call with an error naming the field, and nothing SHALL be truncated. A valid report SHALL be stored as a `report` event whose summary is the conclusion and the call SHALL return success to the window; after that window turn ends, the system SHALL close the window session, revoke its token and stop its running workers. The report SHALL be delivered to the home session as a system notice with the report inside an untrusted block. The notice SHALL tell the coordinator to ask the owner in the main chat when the needs-decision flag is true. Delivery SHALL be retried when the home session cannot take it, and the event SHALL record when it was delivered.

#### Scenario: Report is delivered

- **WHEN** the window of `W-1` calls `studio_report` with conclusion `TODO 已整理成 12 項`, a summary, no blocker, needs-decision false and one evidence item
- **THEN** studio `W-1` has a `report` event holding those fields
- **AND** the home session receives one notice with the report inside an untrusted block
- **AND** the window session is closed only after the turn that called `studio_report` has ended

#### Scenario: Over-long conclusion is refused

- **WHEN** the window calls `studio_report` with a 61-character conclusion
- **THEN** the call fails with an error naming the conclusion
- **AND** no `report` event is written

### Requirement: Window that ends without a report

When a window turn ends without a `studio_report` call while the window has no running worker and no queued event, the system SHALL send the window one reminder prompt asking it to call `studio_report` now. When the turn after that reminder also ends under the same conditions, the system SHALL close the window session with status `failed`, write a `failed` event with summary `沒有交回報`, and deliver a notice to the home session that the studio ended without a report. The reminder SHALL be sent at most once per window session.

#### Scenario: Reminder after a silent turn

- **GIVEN** the window of `W-1` has no running worker and no queued event
- **WHEN** its turn ends without calling `studio_report`
- **THEN** the window receives one reminder prompt to call `studio_report`

#### Scenario: Still no report after the reminder

- **GIVEN** the window of `W-1` has already been reminded
- **WHEN** its next turn ends without calling `studio_report` and it has no running worker and no queued event
- **THEN** the window session is closed with status `failed` and an event `沒有交回報`
- **AND** the home session receives a notice that studio `W-1` ended without a report

#### Scenario: Waiting on a worker is not silent

- **GIVEN** the window of `W-1` has one running worker
- **WHEN** its turn ends without calling `studio_report`
- **THEN** no reminder is sent

### Requirement: Owner stops a studio session

Stopping a studio session SHALL cancel its turn, close the session, revoke its run token, set its status to `stopped` and write a `stopped` event, without involving any AI. Stopping a worker SHALL queue a notice to its window that the owner stopped it. Stopping a window SHALL first stop its running workers.

#### Scenario: Stop a worker

- **GIVEN** a running worker of `W-1`
- **WHEN** the owner stops it
- **THEN** the worker session is cancelled and closed, its token no longer works, and its status is `stopped`
- **AND** the window receives a notice that the owner stopped that worker

#### Scenario: Stop a window

- **GIVEN** a running window of `W-1` with one running worker
- **WHEN** the owner stops the window
- **THEN** both sessions have status `stopped` and both tokens no longer work

### Requirement: Studio limits

The system SHALL allow at most 3 running studio sessions across all studios, windows included, and at most 2 running workers per studio. Assigning or spawning beyond a limit SHALL be refused, naming the limit, and SHALL NOT be queued. A worker that runs for 60 minutes and a window that runs for 120 minutes SHALL be stopped by the system with status `failed` and an event summary `逾時`; a worker that times out SHALL be reported to its window, and a window that times out SHALL first stop its workers and SHALL be reported to the home session.

#### Scenario: Fourth session is refused

- **GIVEN** a window and two workers of `W-1` are running
- **WHEN** the owner assigns a task to studio `W-2`
- **THEN** the request fails with 409 naming the session limit

#### Scenario: Third worker is refused

- **GIVEN** the window of `W-1` has two running workers
- **WHEN** the window calls `studio_spawn`
- **THEN** the call fails with an error naming the worker limit

#### Scenario: Session times out

- **GIVEN** a worker of `W-1` started 60 minutes ago and is still running
- **WHEN** the time limit is checked
- **THEN** the worker is cancelled and closed with status `failed` and an event `逾時`
- **AND** its window receives a notice that the worker timed out

#### Scenario: Window may outlast a late worker

- **GIVEN** the window of `W-1` started 70 minutes ago and its worker started 30 minutes ago
- **WHEN** the time limit is checked
- **THEN** both sessions keep running

### Requirement: Studio turns are recorded as usage

Every studio turn SHALL be recorded as an AI turn with kind `studio_window` for a window, `studio_worker` for a worker and `studio_result` for the home-session turn that reads a report, storing the studio id and its name at that time in the usage row.

#### Scenario: Worker turn is recorded

- **WHEN** a worker turn of `W-1` ends
- **THEN** the usage record of that turn has kind `studio_worker` and studio `W-1`

### Requirement: Studio events are kept for 90 days

The system SHALL delete studio events older than 90 days and studio sessions that ended more than 90 days ago, one minute after start and every 24 hours after; a window SHALL be deleted only after its workers, and studios SHALL NOT be deleted by the cleanup.

#### Scenario: Old events are removed

- **GIVEN** a studio event written 91 days ago and one written 10 days ago
- **WHEN** the daily cleanup runs
- **THEN** only the event written 10 days ago remains

### Requirement: Studios tool in the control panel

The control panel SHALL have a Studios tool (`view=studios`, `section=W-<n>`) that lists studios with name, state (`閒置`, `工作中` or `卡住`), the number of running sessions and a badge when the studio has a report with needs-decision true that the owner has not opened, and has a form to add a studio with name, purpose, window model and window effort. The selected studio SHALL show an assign field, a card per session (window first) with status, task, last event summary and running time, a `停止` button on each running session, and the studio's reports newest first. Opening a report SHALL record when it was opened and clear its badge. The tool SHALL update from the server-sent event topic `studios` without reloading, and SHALL NOT show live agent output.

#### Scenario: Status follows events

- **GIVEN** the Studios tool shows studio `W-1` with a running worker
- **WHEN** the worker writes a `done` event
- **THEN** the worker card shows `done` and the event summary without a page reload

#### Scenario: Decision badge

- **WHEN** the window of `W-1` reports with needs-decision true
- **THEN** studio `W-1` shows a badge in the list until the owner opens that report

### Requirement: Restart ends running studio sessions

When telebrain starts, before it accepts an assignment, every studio session that had not ended SHALL be marked `failed` with an `interrupted` event whose summary is `程式重啟`, and each interrupted window SHALL be reported to the home session. Reports and notices that were not delivered before the restart SHALL be delivered again, oldest first, each carrying its event id.

#### Scenario: Window interrupted by a restart

- **GIVEN** the window of `W-1` and one worker are running
- **WHEN** telebrain restarts
- **THEN** both sessions have status `failed` and an `interrupted` event `程式重啟`
- **AND** the home session receives a notice that studio `W-1` was interrupted

#### Scenario: Undelivered report is sent after a restart

- **GIVEN** a report of `W-1` was stored but not delivered before telebrain stopped
- **WHEN** telebrain starts
- **THEN** the home session receives that report once and the event records when it was delivered

### Requirement: Editing a studio

`PATCH /api/studios/{id}` SHALL change the purpose, AI Provider, window model, window effort and projects of a studio, with the same checks as creating one; the name SHALL NOT change. A change SHALL take effect at the next assignment and SHALL NOT affect running sessions. Assigning a task to a studio whose provider is missing or not of kind `claude-code` SHALL fail with 409 naming the provider and SHALL open no session.

#### Scenario: Adding a writable project allows commands

- **GIVEN** studio `W-1` has no project
- **WHEN** the owner adds the writable project `telebrain` to it and assigns a task
- **THEN** the window and its workers may run commands and change files in `telebrain`

#### Scenario: Removed provider blocks assignment

- **GIVEN** the provider of studio `W-1` was deleted
- **WHEN** the owner assigns a task to `W-1`
- **THEN** the request fails with 409 naming the provider and no session opens
