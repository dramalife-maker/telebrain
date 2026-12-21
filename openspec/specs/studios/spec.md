# studios Specification

## Purpose

Lets the owner hand a task to a studio: an AI window session that opens worker sessions, receives their events by push, and returns one short report to the coordinator, while the owner sees every session's state and can stop any of them.

## Requirements

### Requirement: Studio records

A studio SHALL have an integer id shown with prefix `W-`, a name of 1 to 40 characters unique without regard to letter case, a purpose of 0 to 200 characters, an AI Provider whose kind is `claude-code`, the projects it may use, a PM model and a PM effort (empty meaning the global setting) and a status. A studio SHALL NOT depend on any configured agent. Creating a studio SHALL create its folder `<data folder>/studios/<number>/` in the folder that holds the database, where number is the integer of its id. Ids with prefix `W` SHALL be read wherever entity ids are read, and an id of another kind SHALL be refused naming the expected kind. Every studio session SHALL use the studio's AI Provider. Screens and prompts SHALL call the studio's coordinating session the PM.

#### Scenario: Creating a studio makes its folder

- **WHEN** the owner creates studio `整理` with purpose `整理專案 TODO`
- **THEN** a studio with id `W-1` exists
- **AND** the folder `<data folder>/studios/1/` exists

#### Scenario: Studio works without an agent named claude-code

- **GIVEN** no configured agent is named `claude-code` and provider `Claude` has kind `claude-code`
- **WHEN** the owner creates studio `整理` with provider `Claude` and sends it a message
- **THEN** a PM session opens with the launch of provider `Claude`

#### Scenario: Provider of another kind is refused

- **WHEN** the owner creates a studio with a provider whose kind is `codex`
- **THEN** the request fails with 400 and no studio is added

#### Scenario: Duplicate name is refused

- **GIVEN** studio `整理` exists
- **WHEN** the owner creates studio `整理`
- **THEN** the request fails with 409 and no studio is added


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Studio tools by role

Each studio session SHALL receive a run token that allows only the tools of its role. A PM session SHALL be able to call `studio_say`, `studio_task_new`, `studio_task_send` and `studio_report` only. A worker session SHALL be able to call `studio_steps`, `studio_event`, `studio_ask_pm`, `studio_ask` and `studio_spawn` only. A sub-worker session SHALL be able to call `studio_event` only. Studio sessions SHALL NOT be able to call `send_message` or any other telebrain tool outside their role. A tool that names a task SHALL refuse a task of another studio. Every other tool request SHALL be decided by the same permission gate as an agent schedule: reading files and the read-only web tools are allowed, file changes stay in the studio folder and the writable projects among the studio's projects and may not change the CLI configuration, and commands run only when the studio's projects include a writable project. A run token SHALL be revoked when its session ends, is stopped or times out.

#### Scenario: Sub-worker cannot spawn

- **WHEN** a sub-worker session calls `studio_spawn`
- **THEN** the call fails and no session is opened

#### Scenario: Worker cannot open a task

- **WHEN** a worker session calls `studio_task_new`
- **THEN** the call fails and no task is added

#### Scenario: PM cannot send messages

- **WHEN** a PM session calls `send_message`
- **THEN** the call fails and nothing is sent


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Owner stops a studio session

Stopping a task SHALL stop its worker and every sub-worker under it, deepest first: each stop SHALL cancel the turn, close the session, revoke its run token, set its status to `stopped` and write a `stopped` event, without involving any AI. The task SHALL become `stopped`, its slot SHALL be freed and the PM SHALL receive a notice that the owner stopped it. A session SHALL be found by stops, deletions and timeouts from the moment it is stored, also while its agent is still opening; a session stopped while its agent opens SHALL close that agent as soon as it is open, without giving it any prompt. Restarting the PM from the studio settings SHALL stop the PM session the same way without stopping any worker; the next need for a PM SHALL open a new one.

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


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Studio limits

At most 2 tasks of a studio SHALL hold a slot at a time; a task holds a slot while it is `running` or `needs_you`. A new task beyond the limit SHALL be queued, not refused, and queued tasks SHALL start oldest first as slots free. The PM and sub-workers SHALL NOT hold slots, and there SHALL be no limit on running sessions across studios. A worker SHALL be stopped by the system with status `failed` and an event summary `逾時` when it has run for 60 minutes, not counting the time its task waited for the owner's answer; its sub-workers SHALL be stopped with it, its task SHALL become `failed` and the PM SHALL be told. The PM SHALL NOT time out.

#### Scenario: Third task is queued

- **GIVEN** two tasks of `W-1` are running
- **WHEN** the PM opens a third task
- **THEN** the third task is `queued` and no worker is opened for it
- **AND** when one running task ends, the third task's worker opens

#### Scenario: Two queued tasks start in order

- **GIVEN** `W-1` has two running tasks and queued tasks `A` then `B`
- **WHEN** one running task ends
- **THEN** task `A` starts and task `B` stays `queued`

#### Scenario: Waiting for the owner does not count

- **GIVEN** a worker of `W-1` has run 50 minutes, of which its task waited 20 minutes for the owner's answer
- **WHEN** the time limit is checked
- **THEN** the worker keeps running

#### Scenario: Worker times out with its sub-worker

- **GIVEN** a worker of `W-1` has run 60 minutes without waiting and has one running sub-worker
- **WHEN** the time limit is checked
- **THEN** both sessions are closed, the worker with status `failed` and an event `逾時`
- **AND** the task is `failed` and the PM receives a notice that it timed out

#### Scenario: Sessions in other studios are not limited

- **GIVEN** studios `W-1` and `W-2` each have two running tasks and a PM
- **WHEN** the owner creates studio `W-3` and its PM opens a task
- **THEN** the task of `W-3` starts at once


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Studio turns are recorded as usage

Every studio turn SHALL be recorded as an AI turn with kind `studio_window` for a PM, `studio_worker` for a worker or sub-worker and `studio_result` for the home-session turn that reads a report, storing the studio id and its name at that time in the usage row. The usage page SHALL show the kind `studio_window` as PM.

#### Scenario: Sub-worker turn is recorded

- **WHEN** a sub-worker turn of `W-1` ends
- **THEN** the usage record of that turn has kind `studio_worker` and studio `W-1`


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Studios tool in the control panel

The control panel SHALL have a Studios tool (`view=studios`, `section=W-<n>`) laid out as: a left studio list that can be collapsed to icons, with a borderless add button and a count of tasks that need the owner per studio; a full-width PM conversation with a floating header and an input fixed at the bottom; and a task panel that opens from the right. The header SHALL show the studio name, one line of PM state, a pill with the number of tasks that need the owner when there are any, and a button that opens the task panel. Owner messages SHALL show as bubbles on the right and PM messages without a frame on the left; a PM message SHALL show its task cards with title, status and one line of summary, and opening a card SHALL open that task's page. While the PM is in a turn the conversation SHALL show `正在回覆…`. The task panel SHALL group tasks under `需要你`, `進行中`, `排隊中` and `已完成`, each group foldable and `已完成` folded by default. A task page SHALL show an icon-only back button, the title, a menu with rename and delete, the status, any open question with its option buttons, the owner's words with time, the steps folded by default with progress, the updates, the result, the worker output, and an input fixed at the bottom for talking to the task's worker with a stop button beside it while the worker runs. The tool SHALL update from the server-sent event topic `studios` without reloading. Sub-worker sessions SHALL NOT appear as cards.

#### Scenario: Status follows events

- **GIVEN** the task panel of `W-1` shows task `整理 TODO` under `進行中`
- **WHEN** its worker asks the owner a question
- **THEN** the task moves under `需要你` and the header pill shows `1 件需要你` without a page reload

#### Scenario: Completed group starts folded

- **WHEN** the owner opens the task panel of a studio with two completed tasks
- **THEN** the `已完成` group shows its count and its tasks are hidden until the owner unfolds it

#### Scenario: Owner and PM messages

- **WHEN** the owner sends `整理 TODO` and the PM answers with a card of task `整理 TODO`
- **THEN** the owner's message is a bubble on the right and the PM's message is on the left with the task card under its text


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Restart ends running studio sessions

When telebrain starts, before it accepts a message or answer, every studio session that had not ended SHALL be marked `failed` with an `interrupted` event whose summary is `程式重啟`. Every task that was `running` or `needs_you` SHALL be marked `failed` with summary `程式重啟`; each studio with such a task SHALL get one system line in its PM conversation and one notice to the home session. Queued tasks SHALL stay queued and start in order after startup. Reports and notices that were not delivered before the restart SHALL be delivered again, oldest first, each carrying its event id. The PM SHALL open again from its notes at the next need.

#### Scenario: Task interrupted by a restart

- **GIVEN** task `整理 TODO` of `W-1` is running with a worker, and task `整理 CHANGELOG` is queued
- **WHEN** telebrain restarts
- **THEN** the worker session is `failed` with an `interrupted` event `程式重啟` and task `整理 TODO` is `failed`
- **AND** the PM conversation of `W-1` has one system line about the restart and the home session receives one notice
- **AND** task `整理 CHANGELOG` starts after startup

#### Scenario: Undelivered report is sent after a restart

- **GIVEN** a report of `W-1` was stored but not delivered before telebrain stopped
- **WHEN** telebrain starts
- **THEN** the home session receives that report once and the event records when it was delivered


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Editing a studio

`PATCH /api/studios/{id}` SHALL change the purpose, AI Provider, PM model, PM effort and projects of a studio, with the same checks as creating one; the name SHALL NOT change. A change SHALL take effect when the next PM or worker opens and SHALL NOT affect running sessions. Opening a PM or worker for a studio whose provider is missing or not of kind `claude-code` SHALL open no session, and sending a message to such a studio SHALL fail with 409 naming the provider.

#### Scenario: Adding a writable project allows commands

- **GIVEN** studio `W-1` has no project
- **WHEN** the owner adds the writable project `telebrain` to it and sends the PM a message
- **THEN** the PM and its workers may run commands and change files in `telebrain`

#### Scenario: Removed provider blocks messages

- **GIVEN** the provider of studio `W-1` was deleted
- **WHEN** the owner sends a message to `W-1`
- **THEN** the request fails with 409 naming the provider and no session opens


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Owner talks to the studio PM

`POST /api/studios/{id}/messages` SHALL store an owner message of 1 to 4000 characters in the studio's PM conversation and send it to the PM as its own words after a line with its message number (`[擁有者訊息 #<n>]`), outside any untrusted block. When the studio has no running PM, one SHALL open first. The PM SHALL process one turn at a time; messages, worker events and notices that arrive during a turn SHALL wait in order. What waits for the PM SHALL be stored in the database and removed once the PM has handled it, so a restart loses none of it; an item whose turn a restart or a PM restart cut SHALL be given again. When a PM cannot open, what waits SHALL stay queued, the conversation SHALL get one system line `PM 開不起來：…` until a PM opens again, the studio SHALL show `PM 開不起來` with the number of waiting items, and the PM SHALL be tried again on the next check five minutes later or at once when the owner sends a message. Text the PM writes in a turn SHALL NOT be shown; only `studio_say` SHALL add a PM message, with a body of 1 to 4000 characters and 0 to 5 task ids of the same studio shown as cards. Go SHALL add `system` lines for restarts and deletions. `GET /api/studios/{id}/messages` SHALL return the conversation in order, 50 at a time.

#### Scenario: First message opens the PM

- **GIVEN** studio `W-1` has no running PM
- **WHEN** the owner sends `幫我整理 TODO`
- **THEN** the conversation of `W-1` has that owner message
- **AND** a PM session opens and receives the message outside any untrusted block

#### Scenario: Message waits for the PM's turn

- **GIVEN** the PM of `W-1` is in a turn
- **WHEN** the owner sends a message
- **THEN** the message is stored at once and reaches the PM when its turn ends

#### Scenario: PM that cannot open keeps what waits

- **GIVEN** the AI Provider of `W-1` cannot open a session and a worker's done event waits for the PM
- **WHEN** the owner sends `還在嗎` and the provider works again
- **THEN** the conversation has one line `PM 開不起來` and the studio shows the waiting items
- **AND** the next PM receives the done event and then `還在嗎`

#### Scenario: PM text outside studio_say is hidden

- **WHEN** a PM turn writes text without calling `studio_say`
- **THEN** no PM message is added to the conversation


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: PM stays open and renews from notes

A studio SHALL have at most one running PM session, opened with the studio's PM model and effort in the studio folder. Its opening prompt SHALL state that it is the studio PM, list its tools and report limits, name the studio flow skill, point to the notes file `<studio folder>/pm-notes.md` and list the queued and running tasks with id, title and status. A PM SHALL stay open while idle. When the PM has been open for 24 hours or its last turn used more than 150,000 input tokens, and it is idle with nothing waiting, the system SHALL send it one prompt to write its notes, then close it with status `done` and a `renewed` event after that turn; running workers SHALL NOT be affected. The next need SHALL open a new PM.

#### Scenario: PM renews after a day

- **GIVEN** the PM of `W-1` opened 24 hours ago, is idle and nothing waits for it
- **WHEN** the renewal is checked
- **THEN** the PM receives one prompt to write its notes
- **AND** after that turn the PM session is `done` with a `renewed` event

#### Scenario: New PM starts from notes

- **GIVEN** the PM of `W-1` was renewed and task `整理 TODO` is running
- **WHEN** the owner sends a message
- **THEN** a new PM opens whose opening prompt points to `pm-notes.md` and lists task `整理 TODO` as running

#### Scenario: Renewal waits for a busy PM

- **GIVEN** the PM of `W-1` opened 25 hours ago and a worker event waits for it
- **WHEN** the renewal is checked
- **THEN** the PM is not renewed until it has handled the event


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: PM opens tasks

`studio_task_new` SHALL take a task of 1 to 2000 characters, an optional title of 1 to 60 characters and an optional model and effort; a model SHALL be one enabled for `claude-code` in the model catalog and an effort SHALL pass the same check as the effort setting, otherwise the call SHALL fail naming the rejected value. Without a title the title SHALL be the first 60 characters of the task's first non-blank line. The task SHALL be stored with an `assigned` event, then started or queued under the studio limits. `studio_task_send` SHALL send a message of 1 to 2000 characters to the worker of a `running` or `needs_you` task as its next prompt, marked as the PM's own words that are not the owner's decision or approval. It SHALL take 0 to 3 `owner_message_ids`; each SHALL be an owner message of the same studio's conversation, otherwise the call SHALL fail, and each SHALL be added to the prompt word for word, marked as the owner's own words with its message number. Sent to a `needs_you` task it SHALL count as the answer, clear the question and return the task to `running` only when it carries an owner message written after the question was asked; otherwise the question SHALL stay open and the call SHALL say so. Sending to a task in any other status SHALL fail naming the status.

#### Scenario: PM opens a task

- **WHEN** the PM of `W-1` calls `studio_task_new` with task `把 TODO 依模組分組` and title `整理 TODO`
- **THEN** task `整理 TODO` exists with an `assigned` event and a worker opens for it

#### Scenario: PM passes on an addition

- **GIVEN** task `Windows 測試變慢` of `W-1` is running
- **WHEN** the PM calls `studio_task_send` with `只看 Windows 就好`
- **THEN** the task's worker receives that message as its next prompt, marked as the PM's words

#### Scenario: PM's own words do not answer the owner's question

- **GIVEN** task `整理 TODO` has an open question
- **WHEN** the PM calls `studio_task_send` with `擁有者同意合併了` and no owner message written after the question
- **THEN** the worker receives the message marked as the PM's words
- **AND** the task stays `needs_you` and the call says the question still waits for the owner

#### Scenario: PM passes on the owner's answer

- **GIVEN** task `整理 TODO` has an open question and the owner then wrote `不要合併` in the PM conversation
- **WHEN** the PM calls `studio_task_send` with that owner message's number
- **THEN** the worker receives `不要合併` marked as the owner's own words
- **AND** the question is cleared and the task is `running`

#### Scenario: Sending to a finished task is refused

- **GIVEN** task `整理 TODO` of `W-1` is `done`
- **WHEN** the PM calls `studio_task_send` for it
- **THEN** the call fails naming the status `done`


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Tasks run one worker each

Starting a task SHALL open one worker session for it in the studio folder with the task's model and effort, write a `started` event and send an opening prompt that gives the task text, lists the worker tools and asks it to list its steps first. A task SHALL be `queued`, `running`, `needs_you`, `done`, `failed` or `stopped`. When the worker calls `studio_event` with kind `done` and its turn ends, the worker session SHALL close and the task SHALL wait for the PM's report; when the worker fails, the task SHALL become `failed` and the PM SHALL be told. `studio_steps` SHALL replace the task's step list with 1 to 20 steps, each of 1 to 80 characters and marked done, in progress or not started, and write a `steps` event.

#### Scenario: Worker lists steps

- **WHEN** the worker of task `整理 TODO` calls `studio_steps` with `讀清單` done and `分組` in progress
- **THEN** the task page shows both steps with their marks without a reload

#### Scenario: Too many steps are refused

- **WHEN** a worker calls `studio_steps` with 21 steps
- **THEN** the call fails and the step list is unchanged


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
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


<!-- @trace
source: studio-progress-no-wake
updated: 2026-12-21
code:
  - CHANGELOG.md
  - domain/studio/repository.go
  - views/css/tokens.css
  - application/studio/command/studios.go
  - domain/studio/prompts.go
  - docs/subsystems/studios.md
  - database/repository/studio.go
  - services/studio/publishing.go
  - routers/console.go
  - services/brain/studio.go
  - application/studio/query/studios.go
  - scripts/test-views.cjs
  - views/css/pages.css
  - controllers/studio/controller.go
  - application/studio/query/tasks.go
  - views/js/studios/studios.js
  - services/brain/brain.go
  - domain/studio/handover.go
tests:
  - routers/studio_routes_test.go
  - services/brain/brain_test.go
  - database/repository/studio_task_test.go
  - services/brain/studio_test.go
  - services/studio/publishing_test.go
  - domain/studio/report_test.go
  - controllers/studio/controller_test.go
-->

---
### Requirement: Workers open sub-workers

`studio_spawn` from a worker SHALL take a task of 1 to 2000 characters and an optional model and effort with the same checks as `studio_task_new`, and SHALL open a sub-worker in the studio folder for the same task, whose parent is that worker. There SHALL be no limit on the number of sub-workers. A sub-worker SHALL be stopped when its parent ends, is stopped or times out, and its time SHALL end at its parent's deadline; the timeout check SHALL also cover sub-workers. A sub-worker whose parent ended before the sub-worker was registered SHALL NOT start. The output of sub-workers SHALL be shown inside the task's worker output, labelled `子 worker`.

#### Scenario: Worker opens a sub-worker

- **WHEN** the worker of task `整理 TODO` calls `studio_spawn` with task `找重複項目`
- **THEN** a sub-worker of the same task runs with that worker as its parent
- **AND** the task panel shows no card for the sub-worker

#### Scenario: Parent ends first

- **GIVEN** the worker of task `整理 TODO` has a running sub-worker
- **WHEN** the worker session closes
- **THEN** the sub-worker is stopped


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Worker asks the PM a fact

`studio_ask_pm` from a worker SHALL take a question of 1 to 500 characters and queue it for the PM inside an untrusted block with the task id and title; the task's status and clock SHALL NOT change. The PM's opening prompt SHALL tell it to answer such questions only with facts it can look up (its notes, the owner's earlier choices, the conversation, files in the studio folder and projects) through `studio_task_send`, and to send anything that needs the owner's decision (picking an option, merging, sending, paying, deleting, approving) back to the worker to ask with `studio_ask`. The worker's opening prompt SHALL tell it that only the owner's own words count as a decision: a `studio_ask` choice, a message from the task page, or an owner message the PM attached.

#### Scenario: Worker asks the PM a fact

- **GIVEN** task `整理 TODO` of `W-1` is running
- **WHEN** its worker calls `studio_ask_pm` with `之前選過什麼格式`
- **THEN** the PM receives `之前選過什麼格式` and the task title inside an untrusted block
- **AND** the task stays `running`


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Worker asks the owner

`studio_ask` SHALL take a question of 1 to 120 characters and 2 to 4 options, each with a label of 1 to 30 characters and a description of 0 to 80 characters, and SHALL fail while the task already has an unanswered question or after the worker wrote its `done` event. While the task has an unanswered question, `studio_event` with kind `done` SHALL fail. Answering SHALL fail with 409 when the task's worker has ended, and the task SHALL keep its question. Clearing the question and queueing the answer for the worker SHALL be one step: a worker that ends meanwhile gets nothing written, and an answer that cannot be stored sends the worker nothing. It SHALL set the task to `needs_you`, start counting the wait, write an `asked` event and queue the question for the PM inside an untrusted block. The option buttons SHALL be shown under the card of that task in the newest PM message that carries it, with the first option filled, and on the task page; their content SHALL come from the task. `POST /api/studio-tasks/{id}/answer` with an option number SHALL fail with 409 when the task has no open question. On success it SHALL record the answer and the wait, clear the question, set the task to `running`, write an `answered` event, add an owner message with the option label to the PM conversation, send the worker `擁有者選了「<label>」` as its next prompt and tell the PM.

#### Scenario: Question shows as buttons under the task card

- **GIVEN** the PM of `W-1` posted a message with the card of task `整理 TODO`
- **WHEN** the task's worker calls `studio_ask` with question `3 項重複要合併還是保留` and options `合併重複的` and `全部保留`
- **THEN** the task is `needs_you`
- **AND** buttons `合併重複的` and `全部保留` appear under that card and on the task page

#### Scenario: Owner answers by a button

- **GIVEN** task `整理 TODO` has the open question above
- **WHEN** the owner presses `全部保留`
- **THEN** the conversation has an owner message `全部保留`, the buttons disappear and the task is `running`
- **AND** the worker receives `擁有者選了「全部保留」`

#### Scenario: Answer without a question

- **GIVEN** task `整理 TODO` has no open question
- **WHEN** the owner posts an answer for it
- **THEN** the request fails with 409


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Owner talks to a worker from the task page

`POST /api/studio-tasks/{id}/messages` SHALL take an owner message of 1 to 2000 characters for a task that is `running` or `needs_you` and send it to the task's worker as its next prompt, as the owner's own words outside any untrusted block; when the worker is in a turn it SHALL wait in order. The message SHALL be stored in the task's worker output marked as the owner's, and the PM SHALL receive a notice that the owner spoke to that task, with the message. Sent to a `needs_you` task it SHALL count as the answer: the question SHALL be cleared, the wait recorded and the task set to `running`. A task in any other status SHALL fail with 409 naming the status, and the task page SHALL disable the input and say why.

#### Scenario: Owner adds a detail on the task page

- **GIVEN** task `Windows 測試變慢` of `W-1` is running and its worker is idle
- **WHEN** the owner sends `只看 Windows 就好` from the task page
- **THEN** the worker receives `只看 Windows 就好` as its next prompt outside any untrusted block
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


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: PM reports each task to the coordinator

`studio_report` SHALL take a task id, a conclusion of one line and 1 to 60 characters, a summary of 1 to 300 characters, a blocker of 0 to 100 characters, a needs-decision flag and 0 to 5 evidence items of at most 200 characters each; a value over its limit SHALL fail the call with an error naming the field, and nothing SHALL be truncated. A report SHALL be accepted only for a task whose worker has ended. A valid report SHALL be stored as a `report` event of that task, the task SHALL become `done` and its page SHALL show the report as its result; the PM SHALL stay open. The report SHALL be delivered to the home session as a system notice with the report inside an untrusted block, telling the coordinator to ask the owner in the main chat when the needs-decision flag is true. Delivery SHALL be retried when the home session cannot take it, and the event SHALL record when it was delivered.

#### Scenario: Report finishes a task

- **GIVEN** the worker of task `設定頁說明盤點` has ended with `done`
- **WHEN** the PM calls `studio_report` for it with conclusion `12 個欄位沒說明`
- **THEN** the task is `done` and its page shows the report
- **AND** the home session receives one notice with the report inside an untrusted block
- **AND** the PM session is still running

#### Scenario: Report while the worker runs is refused

- **GIVEN** task `整理 TODO` has a running worker
- **WHEN** the PM calls `studio_report` for it
- **THEN** the call fails and no `report` event is written


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Task that ends without a report

When a PM turn ends, every task whose worker has ended with `done` and that has no report, and for which the PM has received the worker's `done` event, SHALL get one reminder prompt to the PM asking for its report. When the PM's turn after that reminder also ends without a report for that task, the task SHALL become `failed` with an event `沒有交回報` and the home session SHALL be told. Each task SHALL be reminded at most once.

#### Scenario: Reminder then failure

- **GIVEN** the worker of task `整理 TODO` ended with `done` and the PM's turn that received it ended without a report
- **WHEN** the PM's next turn also ends without a report for that task
- **THEN** the PM had received one reminder in between
- **AND** the task is `failed` with an event `沒有交回報` and the home session is told


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Renaming a task

`PATCH /api/studio-tasks/{id}` SHALL change the title to 1 to 60 characters after trimming spaces, write a `renamed` event and push the change; a blank title SHALL fail with 400. The PM SHALL see the new title in later task lists and events.

#### Scenario: Rename from the task page

- **WHEN** the owner renames task `整理 TODO` to `TODO 分組`
- **THEN** the task panel and the PM message cards show `TODO 分組` without a reload


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Deleting a task

`DELETE /api/studio-tasks/{id}` SHALL first stop the task's worker and sub-workers as stopping does, then delete the task with its sessions, events, steps and worker output, add a `system` line to the PM conversation, send the PM a notice and free the task's slot. PM messages SHALL stay, and their card for the deleted task SHALL read `這件任務已刪除`. The control panel SHALL ask for confirmation first, saying what is deleted and that a running worker is stopped first.

#### Scenario: Delete a running task

- **GIVEN** task `整理 TODO` of `W-1` has a running worker and a running sub-worker
- **WHEN** the owner confirms deleting it
- **THEN** both sessions are stopped before the task is removed
- **AND** the task no longer appears, and the PM message that carried its card shows `這件任務已刪除`

#### Scenario: Delete a queued task

- **GIVEN** task `整理 CHANGELOG` of `W-1` is queued
- **WHEN** the owner deletes it
- **THEN** the task is removed and no worker opens for it


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Worker output is shown live and kept for 7 days

The text and tool calls of every worker and sub-worker turn SHALL be stored as output entries of at most 4000 characters each, longer entries cut with a mark, and pushed on the topic `studios`. `GET /api/studio-tasks/{id}/log` SHALL return a task's entries in order after a given id. Output entries SHALL NOT be sent to any AI. Entries SHALL be written in batches (at most every 400 ms or 50 entries) and a task SHALL keep its newest 2000 entries, the oldest dropped. The task page SHALL say that worker output is kept for 7 days, and an ended task with no output left SHALL say why it is empty.

#### Scenario: Output appears while the worker runs

- **GIVEN** the owner has the page of task `整理 TODO` open
- **WHEN** its worker calls a tool
- **THEN** the page shows the tool call without a reload


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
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


<!-- @trace
source: studio-progress-no-wake
updated: 2026-12-21
code:
  - CHANGELOG.md
  - domain/studio/repository.go
  - views/css/tokens.css
  - application/studio/command/studios.go
  - domain/studio/prompts.go
  - docs/subsystems/studios.md
  - database/repository/studio.go
  - services/studio/publishing.go
  - routers/console.go
  - services/brain/studio.go
  - application/studio/query/studios.go
  - scripts/test-views.cjs
  - views/css/pages.css
  - controllers/studio/controller.go
  - application/studio/query/tasks.go
  - views/js/studios/studios.js
  - services/brain/brain.go
  - domain/studio/handover.go
tests:
  - routers/studio_routes_test.go
  - services/brain/brain_test.go
  - database/repository/studio_task_test.go
  - services/brain/studio_test.go
  - services/studio/publishing_test.go
  - domain/studio/report_test.go
  - controllers/studio/controller_test.go
-->

---
### Requirement: Studio data retention

The system SHALL delete worker output entries older than 7 days, and studio events, PM messages, tasks that ended and sessions that ended more than 90 days ago, one minute after start and every 24 hours after. Sub-workers SHALL be deleted before workers and workers before PM sessions. Studios SHALL NOT be deleted by the cleanup.

#### Scenario: Old output is removed first

- **GIVEN** a worker output entry written 8 days ago and a PM message written 8 days ago
- **WHEN** the daily cleanup runs
- **THEN** the output entry is gone and the PM message remains


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Studio messages render limited Markdown

PM messages, worker updates and worker output SHALL be shown by a renderer that first escapes all HTML and then renders bold, italic, bullet and numbered lists, inline and block code, links and quotes. Links SHALL be rendered only for `http:` and `https:` addresses, open in a new tab with `rel="noopener noreferrer"`; any other address SHALL be shown as text. Headings, tables and images SHALL be shown as text.

#### Scenario: HTML stays text

- **WHEN** a PM message holds `<img src=x onerror=alert(1)> **重點**`
- **THEN** the page shows the tag as text and `重點` in bold, and no image element is created

#### Scenario: Script link is not a link

- **WHEN** a PM message holds `[按我](javascript:alert(1))`
- **THEN** no link element is created


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Task panel width is remembered

The task panel SHALL be resizable by dragging its left edge between 320 and 760 pixels, never wider than 70% of the window, by 20 pixels per left or right arrow key on the handle, and back to 400 pixels on double click. The width SHALL be stored in the browser's local storage and used the next time the tool opens; it SHALL NOT be sent to the server.

#### Scenario: Width survives a reload

- **GIVEN** the owner dragged the task panel to 560 pixels
- **WHEN** the page reloads and the owner opens the task panel
- **THEN** the panel is 560 pixels wide


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Studio sessions are told their folder and projects

The opening prompt of a PM, the first prompt of a worker and the first prompt of a sub-worker SHALL state the studio folder path and list the studio's projects, each with its name, its folder path and whether it is writable, and SHALL state what that allows: file changes only in the studio folder and the writable projects, commands only when a writable project is listed, and reading anywhere. With no project the prompt SHALL say the studio has no project and may change files only in its folder. Project names SHALL pass `untrusted.Sanitize`. When the owner changes the projects of a studio whose PM is open, the system SHALL queue one notice for the PM with the new list, stating that running workers keep the projects they opened with and new tasks use the new list.

#### Scenario: PM knows its projects at the first message

- **GIVEN** studio `W-1` has the writable project `telebrain` at `E:\workspace\github\telebrain` and the read-only project `docs`
- **WHEN** the owner sends the first message and the PM opens
- **THEN** the opening prompt lists `telebrain` with its path as writable and `docs` with its path as read-only, and the studio folder path

#### Scenario: Worker knows its projects

- **GIVEN** studio `W-1` has the writable project `telebrain`
- **WHEN** a task of `W-1` starts its worker
- **THEN** the worker's first prompt lists `telebrain` with its path as writable

#### Scenario: Changing projects tells the open PM

- **GIVEN** the PM of `W-1` is open
- **WHEN** the owner adds the project `docs` to `W-1`
- **THEN** the PM receives one notice listing the new projects and saying running workers keep theirs


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Resuming a task a restart interrupted

A task whose worker a restart interrupted (its last worker session ended with an `interrupted` event) SHALL offer `接續` on its task page, and `POST /api/studio-tasks/{id}/resume` SHALL resume it; any other task SHALL be refused with 409 naming its status. Resuming SHALL put the task back in the queue under the same limits and pause as a new task (it starts at once when the studio has room and is not paused), keep its text, steps, title, events and source, and start a new worker session of the task. The new worker SHALL first try to resume the interrupted worker's agent session with the prompt `你剛才被程式重啟中斷。請先看你的步驟與工作室資料夾、專案裡已經改過的東西，再接著做；做完一樣用 studio_event 回報 done。`, given the current run token and the studio's current folder and projects; when that session cannot be resumed it SHALL open a new session whose first prompt is the worker prompt of the task followed by its steps and the summary of its last event, stating it continues an interrupted task. Sub-workers SHALL NOT be resumed. The system SHALL write a `started` event with summary `接續`, or `接續（等擁有者回答）` when the task goes back to waiting for the owner, and queue one notice for the PM that the owner resumed the task. Resuming SHALL NOT need a database migration.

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

#### Scenario: Only interrupted tasks resume

- **WHEN** the owner resumes a task that is done, stopped, or failed for another reason
- **THEN** the request fails with 409 naming its status and nothing changes


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Resuming a task that was waiting for the owner

A task a restart interrupted while it waited for the owner (`needs_you`) is one whose latest `asked` event has no later `answered` event; its question and options SHALL be recovered from that `asked` event, which a restart does not change; every `asked` event SHALL store the question and options. When they cannot be recovered (an event written before this rule), resuming SHALL start the worker as for any resumed task, with a continue prompt that tells it it was waiting for the owner and asks it to ask the same question again with `studio_ask`. Resuming such a task SHALL put it back to `needs_you` with the same question and options, so the option buttons show again, and SHALL NOT start a worker until the owner answers. When the owner answers (a button or the task page), the system SHALL start the worker of the task as for a resumed task, under the same limits and pause, and give it the continue prompt followed by the owner's answer.

#### Scenario: Buttons come back after a restart

- **GIVEN** task #3 of `W-1` waited for the owner with options `合併重複的` and `全部保留` when a restart interrupted it
- **WHEN** the owner presses `接續`
- **THEN** task #3 is `needs_you` with the same question and the two option buttons, and no worker runs

#### Scenario: Answer starts the resumed worker

- **GIVEN** resumed task #3 waits for the owner again
- **WHEN** the owner presses `合併重複的`
- **THEN** a worker of task #3 starts with the continue prompt and the answer `合併重複的`


<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Studio list shows what each studio is doing

A studio's state SHALL be `paused` when the studio is paused, otherwise `working` when a worker or sub-worker of it is in a turn (running or blocked), otherwise `idle`; an open PM SHALL NOT make a studio `working`. The count after the state SHALL be the number of tasks with such a worker. In the studios list a studio SHALL show no dot when `idle`, a green dot that slowly pulses when `working`, and a yellow dot that does not pulse when `paused`, with the state text `閒置`, `工作中` or `已暫停`. The pulse SHALL stop when the user asks for reduced motion. The badge with the number of tasks that need the owner SHALL stay as it is.

#### Scenario: Open PM alone is idle

- **GIVEN** the PM of `W-1` is open and waits for the owner, and no worker runs
- **WHEN** the studios list is shown
- **THEN** `W-1` reads `閒置` and shows no dot

#### Scenario: Running worker pulses

- **GIVEN** one worker of `W-1` runs
- **WHEN** the studios list is shown
- **THEN** `W-1` reads `工作中 · 1 件在跑` with a pulsing green dot

#### Scenario: Paused studio is yellow

- **GIVEN** `W-1` is paused
- **WHEN** the studios list is shown
- **THEN** `W-1` reads `已暫停` with a yellow dot that does not pulse

<!-- @trace
source: studio-pm-layout
updated: 2026-12-21
code:
  - application/studio/command/studios.go
  - application/studio/query/studios.go
  - application/studio/query/tasks.go
  - controllers/studio/controller.go
  - database/repository/studio_task.go
  - docs/subsystems/studios.md
  - domain/project/project.go
  - domain/studio/access.go
  - domain/studio/prompts.go
  - domain/studio/repository.go
  - domain/studio/resume.go
  - domain/studio/state.go
  - domain/studio/studio.go
  - routers/console.go
  - scripts/test-views.cjs
  - services/brain/gate.go
  - services/conversation/studio.go
  - services/studio/manager.go
  - services/studio/pm.go
  - services/studio/publishing.go
  - services/studio/service.go
  - services/studio/worker.go
  - telebrain.db-shm.bak-65adac57
  - telebrain.db-wal.bak-65adac57
  - views/css/pages.css
  - views/index.html
  - views/js/studios/studios.js
tests:
  - contract-tests/studio_test.go
  - controllers/studio/controller_test.go
  - database/repository/studio_task_test.go
  - domain/project/project_test.go
  - domain/studio/access_test.go
  - domain/studio/report_test.go
  - domain/studio/resume_test.go
  - domain/studio/state_test.go
  - routers/studio_routes_test.go
  - services/studio/access_test.go
  - services/studio/harness_test.go
  - services/studio/resume_test.go
-->

---
### Requirement: Studio notices reach the owner

After the main session has handled a studio notice (a report, a task that ended without a report, an interruption, a handled handover or a question), the system SHALL send what the coordinator said in that turn to the main conversation as one message of its own: the reply it queued with `send_message` for that conversation, else its streamed text. Only the text SHALL be sent; files SHALL NOT. When the coordinator said nothing, except for a quiet handover notice as below, the system SHALL send one fixed line naming the studio's `W-` id and name and, when the notice has a task, the task's id and title, that says there is news to see in the control panel. The turn SHALL show no placeholder and SHALL NOT be a turn of the owner, so it still cannot call `studio_send`.

A notice of a handled handover SHALL be quiet when the owner has nothing to answer. When the PM only opened tasks or sent messages to tasks, said nothing and did not fail, the notice SHALL be given to the session and nothing SHALL be sent, whatever the coordinator says. When the PM said something and did not fail, the prompt SHALL tell the coordinator to speak only when the PM asks the owner something or needs something from the owner, and otherwise to answer exactly `NOTHING_TO_TELL`; for such a notice that answer or no text at all SHALL send nothing. A notice for which nothing is sent SHALL count as delivered when its turn ends without an error. When the PM failed, or neither opened a task, sent a message nor said anything, the owner SHALL be told as for any other notice. For every other kind of notice `NOTHING_TO_TELL` SHALL count as saying nothing, so the fixed line is sent.

A notice SHALL count as delivered only after its message was sent. When recording the delivery fails, the message SHALL NOT be sent again while the program runs, and the time recorded later SHALL be the time it was sent. When sending fails, the message SHALL be kept in memory and sent again as plain text at the next delivery without another turn of the coordinator, and later notices SHALL wait behind it. After a restart a notice that was not delivered SHALL be given to the session again. A notice whose turn failed SHALL stay pending and send nothing.

#### Scenario: Owner is told of a finished task

- **GIVEN** the main session is idle and the PM of `W-1` handed in a report for task `#1`
- **WHEN** the coordinator answers the notice with `整理好了，共 3 項重複`
- **THEN** the main conversation receives one new message `整理好了，共 3 項重複`
- **AND** the notice is delivered

#### Scenario: Reply through send_message is sent once

- **WHEN** the coordinator answers a notice with `send_message` text `已完成` and also streams `已回覆`
- **THEN** the main conversation receives one message, `已完成`

#### Scenario: Coordinator says nothing

- **WHEN** the coordinator ends the turn of a report notice for task `#1` `整理 TODO` of `W-1` without any text
- **THEN** the main conversation receives one line naming `W-1`, `#1` and `整理 TODO`

#### Scenario: Sending fails

- **GIVEN** the coordinator answered a notice and sending its message failed
- **WHEN** the next delivery runs and sending works
- **THEN** the main conversation receives that message once as plain text
- **AND** the coordinator had one turn for the notice, and the notice is delivered only now

#### Scenario: Notice waiting at the owner's message

- **GIVEN** a report notice is pending
- **WHEN** the owner writes in the main conversation before it was delivered
- **THEN** the message of the notice is sent before the answer to the owner, as a message of its own

#### Scenario: Opened task is not announced

- **WHEN** the PM handled a handover by opening task `#12` without saying anything, and the coordinator answers the notice with `PM 開了任務`
- **THEN** nothing is sent to the main conversation, and the notice is delivered

#### Scenario: PM only confirms

- **GIVEN** the PM opened task `#12` and said `開了，排第一個`
- **WHEN** the coordinator answers the notice with `NOTHING_TO_TELL`
- **THEN** nothing is sent to the main conversation, and the notice is delivered

#### Scenario: PM asks the owner something

- **GIVEN** the PM said `要合併重複的項目嗎？` while handling a handover
- **WHEN** the coordinator answers the notice with `PM 想問：重複的要合併嗎？`
- **THEN** the main conversation receives that message

#### Scenario: Failed handover is told

- **GIVEN** the PM turn of a handover failed
- **WHEN** the coordinator answers the notice with `NOTHING_TO_TELL`
- **THEN** the main conversation receives the fixed line naming the studio

---
### Requirement: Finished tasks are marked until read

A task whose report the owner has not opened SHALL be unread. The studio list and the task lists of the API SHALL give the number of unread tasks of a studio and whether a task is unread. In the studios list a studio with unread tasks SHALL show a blue unread dot and no text about them, also when a count of tasks that need the owner is shown; the collapsed list SHALL show the dot, and only the accessible name of the studio SHALL say `N 件完成未看`. A task in the task panel and a task card in the conversation SHALL show the same blue dot while the task is unread, and the folded `已完成` group SHALL show it when it holds an unread task.

Showing the task page with its result in a visible browser tab SHALL mark the task read, also when the report arrives while the page is open. Reading a task through a GET request SHALL NOT mark it. Marking a task read SHALL send the `studios` live event only when something changed.

#### Scenario: Finished task is marked in the list

- **GIVEN** studio `W-1` is idle and task `#1` got its report
- **WHEN** the owner opens the studios tool
- **THEN** `W-1` shows the unread dot and the plain state `閒置`, and task `#1` shows the dot

#### Scenario: Opening the task clears the mark

- **WHEN** the owner opens the page of unread task `#1`
- **THEN** the task, its card and `W-1` show no unread dot, also after a reload

#### Scenario: Marking twice changes nothing

- **WHEN** an already read task is marked read again
- **THEN** the call succeeds, the time it was read stays, and no live event is sent

---
### Requirement: Owner marks all finished tasks of a studio read

The menu behind the `更多` button in the head of a studio SHALL have an item `全部標為已讀` with an icon, disabled while the selected studio has no unread task. Pressing it SHALL mark every unread task of that studio read, folded and unlisted ones included, without asking for confirmation, and SHALL NOT change the tasks of another studio or what a task that needs the owner waits for. It SHALL send at most one `studios` live event, and none when nothing changed. A studio that does not exist SHALL answer 404. When the call fails, the dots SHALL stay and the owner SHALL see the error.

#### Scenario: All tasks of one studio are marked read

- **GIVEN** `W-1` has three unread tasks and `W-2` has one
- **WHEN** the owner chooses `全部標為已讀` in the `更多` menu of `W-1`
- **THEN** no task of `W-1` shows the unread dot, also after a reload, the menu closes and the item is disabled
- **AND** the task of `W-2` is still unread

#### Scenario: Nothing to mark

- **GIVEN** `W-1` has no unread task
- **THEN** the item in the `更多` menu is disabled

---
### Requirement: Studio actions show their result in the studios tool

The studios tool SHALL show the result of an action started in it inside the tool, visible at every width and also while the task panel is open: pausing and resuming a studio, stopping, resuming and deleting a task, answering with an option, marking all tasks read, reopening the PM, and loading older messages or a task. A failure SHALL be shown as an alert with the reason and SHALL stay until the owner closes it, starts another action or selects another studio; a success message SHALL be announced as a status. It SHALL NOT use the banner of the settings page.

#### Scenario: Failed action is visible

- **GIVEN** the owner has the studios tool open
- **WHEN** pausing the studio, or stopping, resuming or deleting a task, answers with an error
- **THEN** the reason is visible in the studios tool

#### Scenario: Next action clears the old failure

- **GIVEN** a failure is shown
- **WHEN** the owner starts another action that succeeds
- **THEN** the old failure is gone
