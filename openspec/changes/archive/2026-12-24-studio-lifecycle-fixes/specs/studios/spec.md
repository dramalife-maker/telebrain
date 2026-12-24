## ADDED Requirements

### Requirement: Reports only for a task that waits for one

`studio_report` SHALL be accepted only for a task whose worker has ended and that waits for its report: stored status `running`, no worker session running and no report since its worker last started. A task that waits for the owner's answer, including a resumed task that waits with no worker, SHALL be refused with an answer that it waits for the owner; a `failed` (also interrupted by a restart) or `stopped` task SHALL be refused with an answer that it has ended. A refused report SHALL NOT be stored and SHALL NOT change the task. Resuming a task a restart interrupted SHALL clear its result, so the report after its new worker ends is accepted.

#### Scenario: Report on an ended task is refused

- **GIVEN** task #1 of `W-1` was interrupted by a restart and task #2 was stopped by the owner
- **WHEN** the PM calls `studio_report` for each
- **THEN** both calls fail saying the task has ended, no `report` event is written, and the tasks stay `failed` and `stopped`

#### Scenario: Report while the owner is asked is refused

- **GIVEN** task #1 of `W-1` waited for the owner when a restart interrupted it, and the owner resumed it, so it waits for the owner with no worker
- **WHEN** the PM calls `studio_report` for it
- **THEN** the call fails saying the task waits for the owner, no `report` event is written, and the task is still `needs_you`

#### Scenario: Resume clears the old report

- **GIVEN** task #1 of `W-1` was interrupted by a restart and has a result stored before this rule
- **WHEN** the owner resumes it, its new worker ends with `done` and the PM calls `studio_report`
- **THEN** the resumed task has no result, the report is accepted and the task is `可以標完成`

## MODIFIED Requirements

### Requirement: Restart ends running studio sessions

When telebrain starts, before it accepts a message or answer, every studio session that had not ended SHALL be marked `failed` with an `interrupted` event whose summary is `程式重啟`. Every task whose worker session that restart ended (status `running` or `needs_you`) SHALL be marked `failed` with summary `程式重啟`; each studio with such a task SHALL get one system line in its PM conversation and one notice to the home session. A `running` task whose worker had already ended and that has no report SHALL stay as it is: the PM SHALL get the worker's `done` event of that task again, unless a `done` event or reminder of that task still waits for the PM, and the reminder and the failure of a task without a report SHALL then go as described in "Task that ends without a report". A resumed task that waits for the owner with no worker SHALL stay as it is. Queued tasks SHALL stay queued and start in order after startup. Reports and notices that were not delivered before the restart SHALL be delivered again, oldest first, each carrying its event id. The PM SHALL open again from its notes at the next need.

#### Scenario: Task interrupted by a restart

- **GIVEN** task `整理 TODO` of `W-1` is running with a worker, and task `整理 CHANGELOG` is queued
- **WHEN** telebrain restarts
- **THEN** the worker session is `failed` with an `interrupted` event `程式重啟` and task `整理 TODO` is `failed`
- **AND** the PM conversation of `W-1` has one system line about the restart and the home session receives one notice
- **AND** task `整理 CHANGELOG` starts after startup

#### Scenario: Restart while a task waits for its report

- **GIVEN** the worker of task `整理 TODO` of `W-1` ended with `done` and the PM has not handed in its report
- **WHEN** telebrain restarts
- **THEN** task `整理 TODO` is still running with no failure event, and the PM gets its `done` event once
- **AND** when the PM calls `studio_report` for it, the report is accepted and the task is `可以標完成`

#### Scenario: Undelivered report is sent after a restart

- **GIVEN** a report of `W-1` was stored but not delivered before telebrain stopped
- **WHEN** telebrain starts
- **THEN** the home session receives that report once and the event records when it was delivered
