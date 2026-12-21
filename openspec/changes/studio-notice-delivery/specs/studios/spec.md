## ADDED Requirements

### Requirement: Studio notices reach the owner

After the main session has handled a studio notice (a report, a task that ended without a report, an interruption, a handled handover or a question), the system SHALL send what the coordinator said in that turn to the main conversation as one message of its own: the reply it queued with `send_message` for that conversation, else its streamed text. Only the text SHALL be sent; files SHALL NOT. When the coordinator said nothing, the system SHALL send one fixed line naming the studio's `W-` id and name and, when the notice has a task, the task's id and title, that says there is news to see in the control panel. The turn SHALL show no placeholder and SHALL NOT be a turn of the owner, so it still cannot call `studio_send`.

A notice SHALL count as delivered only after its message was sent. When sending fails, the message SHALL be kept in memory and sent again as plain text at the next delivery without another turn of the coordinator, and later notices SHALL wait behind it. After a restart a notice that was not delivered SHALL be given to the session again. A notice whose turn failed SHALL stay pending and send nothing.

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

### Requirement: Finished tasks are marked until read

A task whose report the owner has not opened SHALL be unread. The studio list and the task lists of the API SHALL give the number of unread tasks of a studio and whether a task is unread. In the studios list a studio with unread tasks SHALL show a blue unread dot and the text `N 件完成未看` after its state, also when a count of tasks that need the owner is shown; the collapsed list SHALL show the dot, and the accessible name of the studio SHALL include the text. A task in the task panel and a task card in the conversation SHALL show the same blue dot while the task is unread, and the folded `已完成` group SHALL show it when it holds an unread task.

Showing the task page with its result in a visible browser tab SHALL mark the task read, also when the report arrives while the page is open. Reading a task through a GET request SHALL NOT mark it. Marking a task read SHALL send the `studios` live event only when something changed.

#### Scenario: Finished task is marked in the list

- **GIVEN** studio `W-1` is idle and task `#1` got its report
- **WHEN** the owner opens the studios tool
- **THEN** `W-1` shows the unread dot and `閒置 · 1 件完成未看`, and task `#1` shows the dot

#### Scenario: Opening the task clears the mark

- **WHEN** the owner opens the page of unread task `#1`
- **THEN** the task, its card and `W-1` show no unread dot, also after a reload

#### Scenario: Marking twice changes nothing

- **WHEN** an already read task is marked read again
- **THEN** the call succeeds, the time it was read stays, and no live event is sent
