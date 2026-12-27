## ADDED Requirements

### Requirement: Coordinator stops a studio task

`studio_stop` SHALL take one task id and 1 to 3 `owner_message_ids`, and SHALL stop that task the way the owner stops it on its task page, at once and without asking the worker to wrap up. Each owner message id SHALL be an `H-` id that exists and was sent in the last 24 hours, and the ids SHALL include the owner message that started the running turn; otherwise the call SHALL fail naming the id and nothing SHALL be stopped. One owner turn SHALL stop at most 5 tasks, counted apart from its handovers, and a call that stops nothing SHALL NOT count. The tool description SHALL tell the coordinator to stop at once without asking for confirmation when exactly one task matches what the owner said, and to ask which one when several match.

When the task is stopped, the system SHALL, in the same transaction, copy each owner message into the studio's conversation as a handover does (one already copied into that studio SHALL be reused) and store a coordinator message `停止任務 #<id>「<title>」` that names the copies. The answer SHALL name the task, its studio, the step it had reached and each queued task that started in the freed slot, and SHALL say that the owner can press `接續` on the task page. When the task is not stopped, the answer SHALL say which case it is: no such task, already stopped, failed, marked complete, waiting for the owner to mark it complete, or finished by its worker and waiting for the PM's report; nothing SHALL be copied and the task SHALL NOT change. Titles and steps in the answer SHALL pass through the untrusted text sanitizer.

#### Scenario: Owner asks for one running task to be stopped

- **GIVEN** task `#42` `整理舊文章的圖片` of `W-2` is running at step 4 of 6 and the owner wrote `H-21` `圖片整理那件停掉，我想換個做法` in the main conversation
- **WHEN** the coordinator calls `studio_stop` with task id `42` and `H-21` in the turn `H-21` started
- **THEN** task `#42` is `stopped` and its worker session has ended
- **AND** the conversation of `W-2` has the owner message of `H-21` and a coordinator message `停止任務 #42「整理舊文章的圖片」`
- **AND** the answer names `#42`, step 4 of 6 and `接續`

#### Scenario: Freed slot is reported

- **GIVEN** `W-2` runs two tasks and task `#44` is the oldest queued one
- **WHEN** the coordinator stops one of the running tasks
- **THEN** task `#44` starts and the answer names `#44`

#### Scenario: Worker finished first

- **GIVEN** the worker of task `#42` ended with `done` a moment ago and its PM has not reported
- **WHEN** the coordinator calls `studio_stop` for `#42`
- **THEN** the task is not stopped and the answer says its worker is done and the PM's report is awaited
- **AND** the PM's report for `#42` is accepted afterwards

#### Scenario: Stop without the owner's words of this turn is refused

- **GIVEN** the owner's message `H-21` started the running turn
- **WHEN** the coordinator calls `studio_stop` with only `H-15`
- **THEN** the call fails naming `H-21` and the task keeps running

#### Scenario: Sixth stop of one owner turn is refused

- **GIVEN** the turn `H-21` started has stopped 5 tasks and handed no work over
- **WHEN** the coordinator calls `studio_stop` for a sixth running task
- **THEN** the call fails and that task keeps running
- **AND** `studio_send` in the same turn still works

### Requirement: Resuming a stopped task

A `stopped` task SHALL offer `接續` on its task page, and `POST /api/studio-tasks/{id}/resume` SHALL resume it under the same limits and pause, with the same events and PM notice, as "Resuming a task a restart interrupted" describes. The first prompt of the resumed worker SHALL say that the owner had stopped the task and now wants it continued, and SHALL NOT say that a restart interrupted it; as for an interrupted task it SHALL tell the worker to look at its steps and at what was already changed first. A task that was waiting for the owner when it was stopped SHALL go back to `needs_you` with the same question and options, as "Resuming a task that was waiting for the owner" describes. A task that was stopped before a worker started SHALL go back to the queue and later start as a new task. Resuming SHALL be offered to the owner only; no tool of the coordinator or of the PM SHALL resume a task.

#### Scenario: Continue a stopped task

- **GIVEN** task `#42` of `W-2` was stopped at step 4 of 6 and `W-2` has room and is not paused
- **WHEN** the owner presses `接續` on its task page
- **THEN** task `#42` is `running` with its steps kept and a new worker session that resumed the stopped agent session
- **AND** the worker's prompt says the owner had stopped the task, and the PM receives one notice that the owner resumed it

#### Scenario: Stopped while waiting for the owner

- **GIVEN** task `#43` had the open question `首頁大圖要用哪一張？` with two options when it was stopped
- **WHEN** the owner presses `接續`
- **THEN** task `#43` is `needs_you` with that question and both options, and no worker runs until the owner answers

#### Scenario: Stopped while queued

- **GIVEN** task `#45` was stopped while it was queued and `W-2` has room
- **WHEN** the owner presses `接續`
- **THEN** task `#45` starts with the ordinary worker prompt of its task text

## MODIFIED Requirements

### Requirement: Owner stops a studio session

Stopping a task SHALL stop its worker and every sub-worker under it, deepest first: each stop SHALL cancel the turn, close the session, revoke its run token, set its status to `stopped` and write a `stopped` event, without involving any AI. The task SHALL become `stopped`, its slot SHALL be freed and the PM SHALL receive a notice that the owner stopped it, with the step the task had reached (`做到第 <n> 步（共 <m> 步）` and the text of that step, inside an untrusted block; `還沒列步驟` when it has no steps; `還沒開始就停止` when no worker had started) and, when the coordinator stopped it, the owner's words it cited; the notice SHALL tell the PM to note where the task stopped and not to open another task for it on its own. A `queued` task SHALL be stopped the same way without any session. A task whose worker has ended with `done` and that waits for the PM's report SHALL NOT be stopped: the request SHALL fail with 409 saying the worker is done and the report is awaited, and the task SHALL stay as it is. When a stop and the end of the worker meet, the one that ended the worker session first SHALL decide. The task page SHALL offer `停止` while the task is `queued`, `needs_you` or has a running worker. A session SHALL be found by stops, deletions and timeouts from the moment it is stored, also while its agent is still opening; a session stopped while its agent opens SHALL close that agent as soon as it is open, without giving it any prompt. Restarting the PM from the studio settings SHALL stop the PM session the same way without stopping any worker; the next need for a PM SHALL open a new one.

#### Scenario: Stop a task with a sub-worker

- **GIVEN** task `整理 TODO` of `W-1` has a running worker with one running sub-worker
- **WHEN** the owner stops the task
- **THEN** both sessions have status `stopped` and both tokens no longer work
- **AND** the task is `stopped` and the PM receives a notice that the owner stopped it

#### Scenario: Stop a task while its worker opens

- **GIVEN** the worker of task `整理 TODO` is still opening its agent
- **WHEN** the owner stops the task
- **THEN** the task is `stopped` and the worker session has ended
- **AND** when the agent finishes opening it is closed at once and receives no prompt

#### Scenario: Restart the PM

- **GIVEN** the PM of `W-1` is in a turn and one worker is running
- **WHEN** the owner restarts the PM
- **THEN** the PM session has status `stopped`
- **AND** the worker keeps running
- **AND** the item the PM was handling and everything queued after it go to the next PM

#### Scenario: Stop a queued task

- **GIVEN** task `文章頁改版` of `W-2` is `queued`
- **WHEN** the owner presses `停止` on its task page and confirms
- **THEN** the task is `stopped`, no worker session was opened for it, and the PM's notice says `還沒開始就停止`

#### Scenario: Stop after the worker is done

- **GIVEN** the worker of task `整理舊文章的圖片` ended with `done` and the PM has not reported it
- **WHEN** the owner's stop request for it arrives
- **THEN** the request fails with 409, the task still waits for the report and `studio_report` for it is accepted

#### Scenario: PM learns where the task stopped

- **GIVEN** task `整理舊文章的圖片` has 6 steps, the first 3 done
- **WHEN** the owner stops it
- **THEN** the PM's notice says `做到第 4 步（共 6 步）` and holds the text of step 4 inside an untrusted block

### Requirement: Resuming a task a restart interrupted

A task whose worker a restart interrupted (its last worker session ended with an `interrupted` event) SHALL offer `接續` on its task page, and `POST /api/studio-tasks/{id}/resume` SHALL resume it; a `stopped` task SHALL resume as described in "Resuming a stopped task"; any other task SHALL be refused with 409 naming its status. Resuming SHALL put the task back in the queue under the same limits and pause as a new task (it starts at once when the studio has room and is not paused), keep its text, steps, title, events and source, and start a new worker session of the task. The new worker SHALL first try to resume the interrupted worker's agent session with the prompt `你剛才被程式重啟中斷。請先看你的步驟與工作室資料夾、專案裡已經改過的東西，再接著做；做完一樣用 studio_event 回報 done。`, given the current run token and the studio's current folder and projects; when that session cannot be resumed it SHALL open a new session whose first prompt is the worker prompt of the task followed by its steps and the summary of its last event, stating it continues an interrupted task. Sub-workers SHALL NOT be resumed. The system SHALL write a `started` event with summary `接續`, or `接續（等擁有者回答）` when the task goes back to waiting for the owner, and queue one notice for the PM that the owner resumed the task. Resuming SHALL NOT need a database migration.

#### Scenario: Resume after a restart

- **GIVEN** task #3 of `W-1` failed because a restart interrupted its worker, and `W-1` has room and is not paused
- **WHEN** the owner presses `接續` on the task page
- **THEN** task #3 is running with a new worker session that resumed the interrupted agent session with the continue prompt
- **AND** the PM receives one notice that the owner resumed task #3

#### Scenario: Agent session cannot be resumed

- **GIVEN** task #3 was interrupted and its agent session cannot be resumed
- **WHEN** the owner resumes it
- **THEN** a new agent session opens with the task, its steps and its last progress, stating it continues an interrupted task

#### Scenario: Resume waits for room

- **GIVEN** `W-1` already runs 2 tasks
- **WHEN** the owner resumes interrupted task #3
- **THEN** task #3 is queued and starts when a running task ends

#### Scenario: Only interrupted and stopped tasks resume

- **WHEN** the owner resumes a task that is queued, running, waiting for the owner, done, or failed for a reason other than a restart
- **THEN** the request fails with 409 naming its status and nothing changes

### Requirement: Coordinator studio tools by session

The resident brain sessions (the main conversation and its topics) SHALL be offered `studio_list`, `studio_tasks`, `studio_send` and `studio_stop`. Advice discussions, short-lived agents of schedules and followups, heartbeat and briefing runs, coworker group sessions and studio sessions SHALL NOT be offered any of them. `studio_send` and `studio_stop` SHALL fail unless the main conversation is running a turn that an owner message with an `H-` id started; in a turn that telebrain started itself, such as a studio notice, `studio_send` SHALL fail with `錯誤：系統通知的回合不能轉交工作室，先在主對話問擁有者` and `studio_stop` with `錯誤：系統通知的回合不能停止任務，先在主對話問擁有者`. Their `owner_message_ids` SHALL include the id of the owner message that started the running turn, otherwise the call SHALL fail naming that id, and one such turn SHALL make at most 2 handovers and at most 5 stops. The owner turn SHALL end when its prompt ends, also when the turn fails or panics. MCP calls carry no conversation, so a topic session calling during an owner turn of the main conversation is bound by the same id. The coordinator SHALL NOT be offered any tool that pauses or deletes a studio, that resumes, deletes or completes a task, or that answers a worker's question.

#### Scenario: Advice discussion cannot hand work over

- **WHEN** an advice discussion session calls `studio_send`
- **THEN** the call fails and nothing reaches any PM

#### Scenario: A studio notice turn cannot hand work over

- **GIVEN** the main session is reading a studio report in a silent turn
- **WHEN** it calls `studio_send`
- **THEN** the call fails with `系統通知的回合不能轉交工作室` and nothing reaches any PM

#### Scenario: Handover must cite the owner message of the turn

- **GIVEN** the owner's message `H-21` started the running turn and `H-15` was written an hour ago
- **WHEN** the coordinator calls `studio_send` with only `H-15`
- **THEN** the call fails naming `H-21` and nothing reaches any PM

#### Scenario: Third handover of one owner turn is refused

- **GIVEN** the owner's message `H-21` started a turn that already handed work over twice
- **WHEN** the coordinator calls `studio_send` a third time with `H-21`
- **THEN** the call fails and nothing reaches any PM

#### Scenario: A studio notice turn cannot stop a task

- **GIVEN** the main session is reading a studio report in a silent turn
- **WHEN** it calls `studio_stop` for a running task
- **THEN** the call fails with `系統通知的回合不能停止任務` and the task keeps running
