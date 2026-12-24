## ADDED Requirements

### Requirement: Owner decides when a task is complete

A task whose report the PM handed in SHALL wait for the owner to mark it complete: the stored status SHALL be `done` with no completion time, and the API, the task panel, task labels and the coordinator SHALL show it as `review` (`可以標完成`). Such a task SHALL be listed in the `需要你` group of the task panel and counted in the studio's `needs_you`, with the conclusion of its report as its summary. Its worker has ended, so it SHALL NOT hold a slot of the studio, and a restart SHALL leave it as it is.

`POST /api/studio-tasks/{id}/complete` SHALL set the completion time of a `review` task, mark its report read, send the PM a notice that the owner marked the task complete (without starting a PM turn) and answer the task, now `done`. A task already marked complete SHALL answer success without changing anything; a task in any other status SHALL fail with 409 naming the status, and an unknown task SHALL answer 404. The task page of a `review` task SHALL show a `標為完成` button and its input SHALL stay usable.

An owner message on the task page of a `review` task SHALL ask the worker to go on: the message SHALL be kept in the worker output of the task's last worker as the owner's, the task SHALL go back to `queued` with its start, end and result cleared and an event `擁有者要接著做：<message>`, and it SHALL start under the usual limits. Its worker SHALL resume the agent session of the last worker with a prompt that says the owner looked at the result and wants more, followed by the owner's words outside any untrusted block; when that session cannot be resumed, a new session SHALL get the worker prompt, the steps and the last event as data, then the same owner words. The PM SHALL receive a notice with the owner's words that the task goes on and that it reports the task again once the worker ends. Tasks that existed as `done` before this change SHALL count as marked complete at their end time.

#### Scenario: Report waits for the owner

- **GIVEN** the worker of task `設定頁說明盤點` of `W-1` ended with `done`
- **WHEN** the PM calls `studio_report` for it with conclusion `12 個欄位沒說明`
- **THEN** the task shows as `可以標完成` under `需要你` with the summary `12 個欄位沒說明`
- **AND** `W-1` shows `1 件需要你` and the task holds no slot

#### Scenario: Owner marks the task complete

- **GIVEN** task `設定頁說明盤點` is `可以標完成`
- **WHEN** the owner presses `標為完成` on its task page
- **THEN** the task moves under `已完成`, its report is read, and the PM gets a notice without a turn of its own

#### Scenario: Owner asks for more

- **GIVEN** task `設定頁說明盤點` is `可以標完成`
- **WHEN** the owner sends `再補上預設值` from its task page
- **THEN** the task leaves `需要你`, goes back to the queue and its worker resumes its agent session with `再補上預設值` as the owner's words
- **AND** the PM is told and hands in a new report after the worker ends, and the task is `可以標完成` again

#### Scenario: Completing a running task is refused

- **WHEN** the owner calls `POST /api/studio-tasks/{id}/complete` for a running task
- **THEN** the request fails with 409 naming the status `running`

## MODIFIED Requirements

### Requirement: PM reports each task to the coordinator

`studio_report` SHALL take a task id, a conclusion of one line and 1 to 60 characters, a summary of 1 to 300 characters, a blocker of 0 to 100 characters, a needs-decision flag and 0 to 5 evidence items of at most 200 characters each; a value over its limit SHALL fail the call with an error naming the field, and nothing SHALL be truncated. A report SHALL be accepted only for a task whose worker has ended and that has no report since its worker last started. A valid report SHALL be stored as a `report` event of that task, the task SHALL wait for the owner to mark it complete as described in "Owner decides when a task is complete", and its page SHALL show the report as its result; the PM SHALL stay open. The report SHALL be delivered to the home session as a system notice with the report inside an untrusted block, telling the coordinator to ask the owner in the main chat when the needs-decision flag is true. Every studio notice to the coordinator (report, failure, interruption, handover, question) SHALL name the studio id `W-<n>` and the task id of each task it is about. Delivery SHALL be retried when the home session cannot take it, and the event SHALL record when it was delivered.

#### Scenario: Report hands the task to the owner

- **GIVEN** the worker of task `設定頁說明盤點` has ended with `done`
- **WHEN** the PM calls `studio_report` for it with conclusion `12 個欄位沒說明`
- **THEN** the task is `可以標完成` and its page shows the report
- **AND** the home session receives one notice with the report inside an untrusted block, naming `W-1` and the task id
- **AND** the PM session is still running

#### Scenario: Report while the worker runs is refused

- **GIVEN** task `整理 TODO` has a running worker
- **WHEN** the PM calls `studio_report` for it
- **THEN** the call fails and no `report` event is written

### Requirement: Owner talks to a worker from the task page

`POST /api/studio-tasks/{id}/messages` SHALL take an owner message of 1 to 2000 characters for a task that is `running`, `needs_you` or `review` and send it to the task's worker as its next prompt, as the owner's own words outside any untrusted block on the lines after a line `[擁有者直接跟你說]`; when the worker is in a turn it SHALL wait in order. The message SHALL be stored in the task's worker output marked as the owner's, and the PM SHALL receive a notice that the owner spoke to that task, with the message. Sent to a `needs_you` task it SHALL count as the answer: the question SHALL be cleared, the wait recorded and the task set to `running`. Sent to a `review` task it SHALL put the task back in the queue as described in "Owner decides when a task is complete". A task in any other status SHALL fail with 409 naming the status, and the task page SHALL disable the input and say why.

#### Scenario: Owner adds a detail on the task page

- **GIVEN** task `Windows 測試變慢` of `W-1` is running and its worker is idle
- **WHEN** the owner sends `只看 Windows 就好` from the task page
- **THEN** the worker receives `[擁有者直接跟你說]` and on the next line `只看 Windows 就好` as its next prompt outside any untrusted block
- **AND** the task's worker output shows the message as the owner's
- **AND** the PM receives a notice that the owner spoke to `Windows 測試變慢`

#### Scenario: Message on a task that needs the owner counts as the answer

- **GIVEN** task `整理 TODO` has an open question
- **WHEN** the owner sends `合併，但保留 inbox 那組` from the task page
- **THEN** the question is cleared, the option buttons disappear and the task is `running`

#### Scenario: Queued task refuses messages

- **GIVEN** task `整理 CHANGELOG` of `W-1` is queued
- **WHEN** the owner sends a message to it from the task page
- **THEN** the request fails with 409 naming the status `queued`

### Requirement: Studio data retention

The system SHALL delete worker output entries older than 7 days, and studio events, PM messages, tasks that ended and sessions that ended more than 90 days ago, one minute after start and every 24 hours after. A task that waits for the owner to mark it complete SHALL NOT be deleted, nor its sessions. Sub-workers SHALL be deleted before workers and workers before PM sessions. Studios SHALL NOT be deleted by the cleanup.

#### Scenario: Old output is removed first

- **GIVEN** a worker output entry written 8 days ago and a PM message written 8 days ago
- **WHEN** the daily cleanup runs
- **THEN** the output entry is gone and the PM message remains

#### Scenario: Task waiting to be marked complete is kept

- **GIVEN** a task whose report came 100 days ago and that the owner has not marked complete
- **WHEN** the daily cleanup runs
- **THEN** the task remains

### Requirement: Coordinator lists studios

`studio_list` SHALL answer one line per studio with its id `W-<n>`, name, purpose, the number of its tasks that are `running`, `queued`, `needs_you` and `review`, and whether it is paused and whether its PM could not open; names and purposes SHALL pass through the untrusted text sanitizer. With no studio it SHALL say there is none.

#### Scenario: Coordinator sees which studio fits

- **GIVEN** studio `W-1` `整理` with purpose `整理專案 TODO` has one running task and studio `W-2` `測試` is paused
- **WHEN** the coordinator calls `studio_list`
- **THEN** the answer has a line for `W-1` with `進行中 1` and a line for `W-2` that says it is paused

### Requirement: Coordinator reads studio tasks

`studio_tasks` without arguments SHALL list the tasks of every studio; with a studio id it SHALL list that studio's tasks. A list SHALL hold every task that has not ended, every task that waits for the owner to mark it complete and the tasks that ended in the last 3 days, at most 30, ordered `needs_you`, `review`, `running`, `queued`, then ended ones newest first, one line each with the task id, the studio id, the status (`可以標完成` for `review`), the title and the source (a coordinator handover with its number, or the studio). With a task id it SHALL answer that task's studio, title, status, source, creation, start and end times and waited seconds, and inside an untrusted block its task text, steps, open question with its options, the summaries of its latest 5 events and its report. A task id that does not exist, or that belongs to another studio than a given studio id, SHALL fail the call. Titles outside the block SHALL pass through the untrusted text sanitizer.

#### Scenario: Coordinator looks up a task

- **GIVEN** task `#12` `整理 TODO` of `W-1` is `needs_you` with question `3 項重複要合併還是保留`
- **WHEN** the coordinator calls `studio_tasks` with task id `12`
- **THEN** the answer says `W-1`, `需要你` and, inside an untrusted block, the question and its options

#### Scenario: Task waiting to be marked complete stays listed

- **GIVEN** task `#9` of `W-1` got its report 5 days ago and is not marked complete
- **WHEN** the coordinator calls `studio_tasks`
- **THEN** the list has `#9` with the status `可以標完成`

#### Scenario: Task of another studio is refused

- **WHEN** the coordinator calls `studio_tasks` with studio id `W-2` and task id `12` of `W-1`
- **THEN** the call fails
