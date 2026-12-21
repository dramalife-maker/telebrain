## ADDED Requirements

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
