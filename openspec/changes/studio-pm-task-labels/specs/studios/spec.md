## MODIFIED Requirements


### Requirement: Studios tool in the control panel

The control panel SHALL have a Studios tool (`view=studios`, `section=W-<n>`) laid out as: a left studio list that can be collapsed to icons, with a borderless add button and a count of tasks that need the owner per studio; a full-width PM conversation with a floating header and an input fixed at the bottom; and a task panel that opens from the right. The header SHALL show the studio name, one line of PM state, a pill with the number of tasks that need the owner when there are any, and a button that opens the task panel. Owner messages SHALL show as bubbles on the right and PM messages without a frame on the left; a PM message SHALL show the tasks it is about as task labels above its text, as described in "Task labels in the PM conversation", and SHALL NOT show task cards. While the PM is in a turn the conversation SHALL show `正在回覆…`. The task panel SHALL group tasks under `需要你`, `進行中`, `排隊中` and `已完成`, each group foldable and `已完成` folded by default. A task page SHALL show an icon-only back button, the title, a menu with rename and delete, the status, any open question with its option buttons, the owner's words with time, the steps folded by default with progress, the updates, the result, the worker output, and an input fixed at the bottom for talking to the task's worker with a stop button beside it while the worker runs. The tool SHALL update from the server-sent event topic `studios` without reloading. Sub-worker sessions SHALL NOT appear as task labels or in the task panel.

#### Scenario: Status follows events

- **GIVEN** the task panel of `W-1` shows task `整理 TODO` under `進行中`
- **WHEN** its worker asks the owner a question
- **THEN** the task moves under `需要你` and the header pill shows `1 件需要你` without a page reload

#### Scenario: Completed group starts folded

- **WHEN** the owner opens the task panel of a studio with two completed tasks
- **THEN** the `已完成` group shows its count and its tasks are hidden until the owner unfolds it

#### Scenario: Owner and PM messages

- **WHEN** the owner sends `整理 TODO` and the PM answers with a message about task `整理 TODO`
- **THEN** the owner's message is a bubble on the right and the PM's message is on the left with the label of `整理 TODO` above its text and no task card

### Requirement: Owner talks to the studio PM

`POST /api/studios/{id}/messages` SHALL store an owner message of 1 to 4000 characters in the studio's PM conversation and send it to the PM as its own words after a line with its message number (`[擁有者訊息 #<n>]`), outside any untrusted block. When the studio has no running PM, one SHALL open first. The PM SHALL process one turn at a time; messages, worker events and notices that arrive during a turn SHALL wait in order. What waits for the PM SHALL be stored in the database and removed once the PM has handled it, so a restart loses none of it; an item whose turn a restart or a PM restart cut SHALL be given again. When a PM cannot open, what waits SHALL stay queued, the conversation SHALL get one system line `PM 開不起來：…` until a PM opens again, the studio SHALL show `PM 開不起來` with the number of waiting items, and the PM SHALL be tried again on the next check five minutes later or at once when the owner sends a message. Text the PM writes in a turn SHALL NOT be shown; only `studio_say` SHALL add a PM message, with a body of 1 to 4000 characters and 0 to 5 task ids of the same studio shown as task labels. The PM's opening prompt and the description of `task_ids` SHALL tell the PM to give the id of every task a message is about. Go SHALL add `system` lines for restarts and deletions. `GET /api/studios/{id}/messages` SHALL return the conversation in order, 50 at a time.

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

### Requirement: Worker asks the owner

`studio_ask` SHALL take a question of 1 to 120 characters and 2 to 4 options, each with a label of 1 to 30 characters and a description of 0 to 80 characters, and SHALL fail while the task already has an unanswered question or after the worker wrote its `done` event. While the task has an unanswered question, `studio_event` with kind `done` SHALL fail. Answering SHALL fail with 409 when the task's worker has ended, and the task SHALL keep its question. Clearing the question and queueing the answer for the worker SHALL be one step: a worker that ends meanwhile gets nothing written, and an answer that cannot be stored sends the worker nothing. It SHALL set the task to `needs_you`, start counting the wait, write an `asked` event and queue the question for the PM inside an untrusted block. The option buttons SHALL be shown under the text of the newest PM message about that task, after a line `等你：<question>` (with the task title before the question when the message is about more than one task), with the first option filled, and on the task page; their content SHALL come from the task. `POST /api/studio-tasks/{id}/answer` with an option number SHALL fail with 409 when the task has no open question. On success it SHALL record the answer and the wait, clear the question, set the task to `running`, write an `answered` event, add an owner message with the option label and the task's id to the PM conversation, send the worker `擁有者選了「<label>」` as its next prompt and tell the PM.

#### Scenario: Question shows as buttons under the PM message

- **GIVEN** the PM of `W-1` posted a message about task `整理 TODO`
- **WHEN** the task's worker calls `studio_ask` with question `3 項重複要合併還是保留` and options `合併重複的` and `全部保留`
- **THEN** the task is `needs_you`
- **AND** `等你：3 項重複要合併還是保留` and buttons `合併重複的` and `全部保留` appear under that message's text and on the task page

#### Scenario: Owner answers by a button

- **GIVEN** task `整理 TODO` has the open question above
- **WHEN** the owner presses `全部保留`
- **THEN** the conversation has an owner message `全部保留` labelled with `整理 TODO`, the buttons disappear and the task is `running`
- **AND** the worker receives `擁有者選了「全部保留」`

#### Scenario: Answer without a question

- **GIVEN** task `整理 TODO` has no open question
- **WHEN** the owner posts an answer for it
- **THEN** the request fails with 409

### Requirement: Renaming a task

`PATCH /api/studio-tasks/{id}` SHALL change the title to 1 to 60 characters after trimming spaces, write a `renamed` event and push the change; a blank title SHALL fail with 400. The PM SHALL see the new title in later task lists and events.

#### Scenario: Rename from the task page

- **WHEN** the owner renames task `整理 TODO` to `TODO 分組`
- **THEN** the task panel and the task labels in the conversation show `TODO 分組` without a reload

### Requirement: Deleting a task

`DELETE /api/studio-tasks/{id}` SHALL first stop the task's worker and sub-workers as stopping does, then delete the task with its sessions, events, steps and worker output, add a `system` line to the PM conversation, send the PM a notice and free the task's slot. PM messages SHALL stay, and their task label for the deleted task SHALL read `這件任務已刪除` and SHALL NOT open anything. The control panel SHALL ask for confirmation first, saying what is deleted and that a running worker is stopped first.

#### Scenario: Delete a running task

- **GIVEN** task `整理 TODO` of `W-1` has a running worker and a running sub-worker
- **WHEN** the owner confirms deleting it
- **THEN** both sessions are stopped before the task is removed
- **AND** the task no longer appears, and the PM message about it shows the label `這件任務已刪除`

#### Scenario: Delete a queued task

- **GIVEN** task `整理 CHANGELOG` of `W-1` is queued
- **WHEN** the owner deletes it
- **THEN** the task is removed and no worker opens for it

### Requirement: Finished tasks are marked until read

A task whose report the owner has not opened SHALL be unread. The studio list and the task lists of the API SHALL give the number of unread tasks of a studio and whether a task is unread. In the studios list a studio with unread tasks SHALL show a blue unread dot and no text about them, also when a count of tasks that need the owner is shown; the collapsed list SHALL show the dot, and only the accessible name of the studio SHALL say `N 件完成未看`. A task in the task panel and a task label in the conversation SHALL show the same blue dot while the task is unread, and the folded `已完成` group SHALL show it when it holds an unread task.

Showing the task page with its result in a visible browser tab SHALL mark the task read, also when the report arrives while the page is open. Reading a task through a GET request SHALL NOT mark it. Marking a task read SHALL send the `studios` live event only when something changed.

#### Scenario: Finished task is marked in the list

- **GIVEN** studio `W-1` is idle and task `#1` got its report
- **WHEN** the owner opens the studios tool
- **THEN** `W-1` shows the unread dot and the plain state `閒置`, and task `#1` shows the dot

#### Scenario: Opening the task clears the mark

- **WHEN** the owner opens the page of unread task `#1`
- **THEN** the task, its label and `W-1` show no unread dot, also after a reload

#### Scenario: Marking twice changes nothing

- **WHEN** an already read task is marked read again
- **THEN** the call succeeds, the time it was read stays, and no live event is sent

## ADDED Requirements

### Requirement: Task labels in the PM conversation

A PM message with task ids, and an owner message that answers a task's question with an option, SHALL show one label line per task above its text or bubble, in the order of the ids. A label SHALL show a reply arrow `↪`, an icon of the task's status (`排隊中`, `進行中`, `需要你`, `已完成`, `失敗`, `已停止`) whose accessible name is that status, the task title and, while the task is unread, the blue unread dot; pressing it SHALL open that task's page, and the label of the task whose page is open SHALL be marked current. The label of a deleted task SHALL read `這件任務已刪除` and SHALL NOT be pressable. A message SHALL show no labels when the message right before it has the same role and is about the same tasks in the same order; any other message in between SHALL make the next message show its labels again. Labels SHALL follow the task's current title and status without a reload.

#### Scenario: Consecutive messages about the same tasks are labelled once

- **GIVEN** the PM of `W-1` wrote, in order, a message about tasks `整理 TODO` and `看 CHANGELOG`, another about the same two, one about `整理 TODO`, another about `整理 TODO`, one about no task and one about `整理 TODO`
- **WHEN** the owner opens `W-1`
- **THEN** the first message shows two labels, `整理 TODO` and `看 CHANGELOG`, the third and the sixth show the label `整理 TODO`, and the others show none
- **AND** pressing the label `看 CHANGELOG` opens that task's page
