## MODIFIED Requirements

### Requirement: Studio notices reach the owner

After the main session has handled a studio notice (a report, a task that ended without a report, an interruption or a handled handover), the system SHALL send what the coordinator said in that turn to the main conversation as one message of its own: the reply it queued with `send_message` for that conversation, else its streamed text. Only the text SHALL be sent; files SHALL NOT. When the coordinator said nothing, except for a quiet handover notice as below, the system SHALL send one fixed line naming the studio's `W-` id and name and, when the notice has a task, the task's id and title, that says there is news to see in the control panel. The turn SHALL show no placeholder and SHALL NOT be a turn of the owner, so it still cannot call `studio_send`.

A notice of a handled handover SHALL be quiet when the PM's words are not all that comes of it and hold nothing for the owner. When the PM only opened tasks or sent messages to tasks, said nothing and did not fail, the notice SHALL be given to the session and nothing SHALL be sent, whatever the coordinator says. When the PM opened tasks or sent messages to tasks, also said something and did not fail, the prompt SHALL tell the coordinator to speak only when the PM asks the owner something, needs something from the owner or has answered what the owner asked, and otherwise to answer exactly `NOTHING_TO_TELL`; for such a notice that answer or no text at all SHALL send nothing. When the PM said something, opened no task, sent no message and did not fail, no report follows, so the owner SHALL be told as for any other notice: the prompt SHALL say so, SHALL tell the coordinator to write out what the PM answered and SHALL NOT offer `NOTHING_TO_TELL`, and when the coordinator says nothing or that marker the fixed line SHALL be sent. The words of the PM SHALL stay inside the untrusted block in every case. A notice for which nothing is sent SHALL count as delivered when its turn ends without an error. When the PM failed, or neither opened a task, sent a message nor said anything, the owner SHALL be told as for any other notice. For every other kind of notice `NOTHING_TO_TELL` SHALL count as saying nothing, so the fixed line is sent.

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

#### Scenario: PM answers without opening a task

- **GIVEN** the owner asked the coordinator to have `W-3` `整理` look up the timeout, and the PM opened no task and said `逾時設定是 60 分鐘` while handling the handover
- **WHEN** the coordinator answers the notice with `查到了：逾時設定是 60 分鐘`
- **THEN** the main conversation receives that message
- **AND** the prompt of the notice did not offer `NOTHING_TO_TELL`

#### Scenario: Coordinator leaves out the PM's answer

- **GIVEN** the PM of `W-3` `整理` opened no task and said `逾時設定是 60 分鐘` while handling a handover
- **WHEN** the coordinator answers the notice with `NOTHING_TO_TELL`
- **THEN** the main conversation receives the fixed line naming `W-3` and `整理`

---
### Requirement: PM's handling of a handover goes back to the coordinator

When the PM finishes the turn that handled a coordinator handover, the system SHALL write one `handover` event for the coordinator with the handover number, the tasks the PM opened in that turn (id, title, `running` or `queued`), the tasks it sent a message to (id, title) and the text it said with `studio_say` in that turn (at most 1500 characters in all), and deliver it to the home session as a studio notice with that content inside an untrusted block. A turn that opened nothing and said nothing SHALL still be reported, saying so. A turn that failed SHALL be reported as failed with its error, and SHALL NOT say that the PM opened nothing and said nothing; the handover is not handled again. A turn cut by a restart or a PM restart SHALL NOT write the event; the turn that handles the handover again SHALL.

`studio_say` SHALL take an optional `handover_id`, the number of a coordinator handover of the same studio; a number that is none SHALL fail the call and store nothing. When it names a handover other than the one the running turn handles, the system SHALL add the PM message and at once write a `handover` event with that handover number and that text alone, marked as an answer given later, which is told to the owner as a handover the PM only answered in words. In the turn that handles that same handover the id SHALL change nothing. The PM's prompt of a handover SHALL ask it to answer in that turn or open a task, and SHALL give the `handover_id` to use when it answers later. When the PM calls `studio_say` without the id in a turn that carries neither an owner message nor a handover, the answer of the tool SHALL say that the owner does not get it in the main conversation and how to send it there.

#### Scenario: Coordinator learns the new task id

- **GIVEN** the coordinator handed `H-12` to `W-1`
- **WHEN** the PM opens task `#12` `整理 TODO` and says `開了，排第一個` in that turn
- **THEN** the home session receives one notice naming `W-1`, the handover number, task `#12` `整理 TODO` `running` and, inside an untrusted block, `開了，排第一個`

#### Scenario: Failed PM turn on a handover is reported as a failure

- **GIVEN** the coordinator handed `H-12` to `W-1`
- **WHEN** the PM's turn on it fails with `模型忙線`
- **THEN** the home session receives one notice that the PM's turn failed, naming `模型忙線`

#### Scenario: PM answers a handover in a later turn

- **GIVEN** the PM said `我問 worker` in the turn of handover `#4` and opened no task
- **WHEN** a worker event starts its next turn and it calls `studio_say` with `逾時設定是 60 分鐘` and `handover_id` 4
- **THEN** the home session receives a second notice for handover `#4` with `逾時設定是 60 分鐘` inside an untrusted block, and the owner is told

#### Scenario: Answer to an unknown handover is refused

- **WHEN** the PM of `W-1` calls `studio_say` with a `handover_id` that is not a handover of `W-1`
- **THEN** the call fails naming the number, and neither the conversation nor the coordinator gets the text
