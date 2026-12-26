## ADDED Requirements

### Requirement: Studio questions go to the owner without the coordinator

A question a worker asks with `studio_ask` SHALL reach the owner through the notice and the pages described in `studio-decisions`, whatever the source of its task, and SHALL NOT be delivered to the home session; a question notice stored before this rule and not delivered yet SHALL NOT be delivered either. The coordinator SHALL still read the question with `studio_tasks`. The description of `studio_send` SHALL tell the coordinator that the owner answers a studio question in the Mini App or the control panel, and that when the owner writes an answer in the main conversation it SHALL point the owner to the button of the notice instead of handing the words over as the answer. Studio notices SHALL be given only to the session of the main conversation itself, never to another allowed group or topic.

#### Scenario: Question on a handed-over task

- **GIVEN** task `#12` came from a coordinator handover
- **WHEN** its worker asks `3 項重複要合併還是保留`
- **THEN** the home session receives no notice for it and no AI turn is run for it
- **AND** the decision is in the Telegram notice of the waiting studio decisions

#### Scenario: Coordinator looks up the question

- **GIVEN** task `#12` has that open question
- **WHEN** the owner asks the coordinator what the studio is waiting for and it calls `studio_tasks` with task id `12`
- **THEN** the answer holds the question and its options inside an untrusted block

## MODIFIED Requirements

### Requirement: PM opens tasks

`studio_task_new` SHALL take a task of 1 to 2000 characters, an optional title of 1 to 60 characters and an optional model and effort; a model SHALL be one enabled for `claude-code` in the model catalog and an effort SHALL pass the same check as the effort setting, otherwise the call SHALL fail naming the rejected value. Without a title the title SHALL be the first 60 characters of the task's first non-blank line. The task SHALL be stored with an `assigned` event and with its source, the message whose PM turn opened it (an owner message or a coordinator handover), then started or queued under the studio limits. `studio_task_send` SHALL send a message of 1 to 2000 characters to the worker of a `running` or `needs_you` task as its next prompt, marked as the PM's own words that are not the owner's decision or approval. It SHALL take 0 to 3 `owner_message_ids`; each SHALL be an owner message of the same studio's conversation, otherwise the call SHALL fail, and each SHALL be added to the prompt word for word, marked as the owner's own words with its message number. Sent to a `needs_you` task it SHALL count as the answer, clear the question and return the task to `running` only when it carries an owner message that the owner said after the question was asked; an owner message copied from the main conversation SHALL NOT answer a question, whenever the owner said it. Otherwise the question SHALL stay open and the call SHALL say so. Sending to a task in any other status SHALL fail naming the status.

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

#### Scenario: Main-conversation words do not answer a question

- **GIVEN** task `整理 TODO` was asked a question at 10:00 and the owner wrote `H-9` `全部保留` in the main conversation at 10:06
- **WHEN** the coordinator hands `H-9` to `W-1` and the PM sends its copy to the task
- **THEN** the worker receives `全部保留` marked as the owner's own words
- **AND** the task stays `needs_you` and the call says the question still waits for the owner

#### Scenario: Sending to a finished task is refused

- **GIVEN** task `整理 TODO` of `W-1` is `done`
- **WHEN** the PM calls `studio_task_send` for it
- **THEN** the call fails naming the status `done`

### Requirement: PM reports each task to the coordinator

`studio_report` SHALL take a task id, a conclusion of one line and 1 to 60 characters, a summary of 1 to 300 characters, a blocker of 0 to 100 characters, a needs-decision flag and 0 to 5 evidence items of at most 200 characters each; a value over its limit SHALL fail the call with an error naming the field, and nothing SHALL be truncated. A report SHALL be accepted only for a task whose worker has ended and that has no report since its worker last started. A valid report SHALL be stored as a `report` event of that task, the task SHALL wait for the owner to mark it complete as described in "Owner decides when a task is complete", and its page SHALL show the report as its result; the PM SHALL stay open. The report SHALL be delivered to the home session as a system notice with the report inside an untrusted block, telling the coordinator to ask the owner in the main chat when the needs-decision flag is true. Every studio notice to the coordinator (report, failure, interruption, handover) SHALL name the studio id `W-<n>` and the task id of each task it is about. Delivery SHALL be retried when the home session cannot take it, and the event SHALL record when it was delivered.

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

### Requirement: Studio notices reach the owner

After the main session has handled a studio notice (a report, a task that ended without a report, an interruption or a handled handover), the system SHALL send what the coordinator said in that turn to the main conversation as one message of its own: the reply it queued with `send_message` for that conversation, else its streamed text. Only the text SHALL be sent; files SHALL NOT. When the coordinator said nothing, except for a quiet handover notice as below, the system SHALL send one fixed line naming the studio's `W-` id and name and, when the notice has a task, the task's id and title, that says there is news to see in the control panel. The turn SHALL show no placeholder and SHALL NOT be a turn of the owner, so it still cannot call `studio_send`.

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

## REMOVED Requirements

### Requirement: Questions on handed-over tasks reach the coordinator

**Reason**: 擁有者 2026-12-26 決定工作室的問題在 Telegram 只通知，到 Mini App 看完整內容再決定；主場不再收打字的回答。

**Migration**: 由「Studio questions go to the owner without the coordinator」與 `studio-decisions` 取代：不管任務是誰派的都有通知，答案在 Mini App 或控制台給。
