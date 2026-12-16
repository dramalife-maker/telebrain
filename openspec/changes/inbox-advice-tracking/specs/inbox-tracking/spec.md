## ADDED Requirements

### Requirement: Tracking Advice kind

An Advice SHALL have kind `action`, `fyi` or `track`. An Advice of kind `track` SHALL carry `tracking` in its result with `waiting_on` (1 to 40 characters), `waiting_for` (1 to 100 characters), `due_date` (`YYYY-MM-DD` or null), `since` (the time it became tracked, `+08:00`) and `counterpart_ids` (0 to 5 Telegram user ids taken by the system from the sender ids of the inbound records the Advice owns). An Advice of kind `track` SHALL NOT be counted in `pending_count`, SHALL NOT be listed as expired, SHALL NOT be eligible for automatic asking, and SHALL NOT be reported by the heartbeat as open action Advice or as stale. Switching away from `track` SHALL keep `tracking` in the stored result, unread until the Advice is tracked again.

#### Scenario: Tracked Advice is not pending

- **GIVEN** open Advice 301 of kind `track` delivered nine days ago and open Advice 302 of kind `action`
- **WHEN** `GET /api/inbox` is read
- **THEN** `pending_count` counts Advice 302 and not Advice 301
- **AND** Advice 301 has `expired` false

#### Scenario: Tracked Advice is never asked automatically

- **GIVEN** automatic asking is enabled for the source chat and open Advice 301 of kind `track` has a reply draft with a question mark
- **WHEN** the automatic asker runs
- **THEN** it sends nothing for Advice 301

### Requirement: Captured records carry the sender id

A captured record SHALL store `from_id`, the Telegram user id of its sender, when the user connection or the test feed provides it. Records without `from_id` SHALL be read as having an unknown sender.

#### Scenario: Group message stores its sender

- **GIVEN** user 5501 mentions the owner in whitelisted group -100777
- **WHEN** the message is captured
- **THEN** its record has `from_id` 5501

### Requirement: Initial analysis recognises a counterpart commitment

The initial analysis prompt SHALL state that when the other party commits to reply or deliver later (for example 「我晚點回你」 or 「週五前給報價」) and the owner has to wait for it to move on, the result is a suggest of kind `track` with `tracking` holding `waiting_on`, `waiting_for` and `due_date` (null when no date is named), and that notifications and announcements that reach the owner by themselves are not tracked. A suggest of kind `track` SHALL have a non-empty summary and `tracking` with non-empty `waiting_on` and `waiting_for`; next_step, questions and reply_draft MAY be empty. The system SHALL fill `since` with the delivery time and `counterpart_ids` from the owned inbound records.

#### Scenario: Promise with a deadline becomes tracking

- **WHEN** the analyzer returns suggest with kind `track`, `waiting_on` `王小明`, `waiting_for` `報價單`, `due_date` `2026-12-19`
- **THEN** the Advice is stored with kind `track` and that tracking, `since` is its delivery time and `counterpart_ids` holds the sender ids of its inbound records

#### Scenario: Track result without what is awaited is refused

- **WHEN** the analyzer returns suggest with kind `track` and an empty `waiting_for`
- **THEN** the result is treated as invalid and retried like any other invalid analysis result

### Requirement: Re-evaluation turns a replied Advice into tracking

When a re-evaluation of an Advice of kind `action` has a new owner record (`ReevalWithReply`), it SHALL also allow the decision `track`, carrying the update fields and `tracking`, for when the owner replied but the matter now waits for the other party (the owner asked a question, gave a task, or the other party said they will answer later). The prompt SHALL state that an owner reply that itself waits for the other party's answer is `track`, not `resolved`. Applying `track` SHALL set kind `track`, the given tracking, `since` to the time of the decision, and `counterpart_ids` from the owned inbound records.

#### Scenario: Owner asks back and waits

- **GIVEN** Advice 310 of kind `action` asks the owner to confirm a delivery date
- **WHEN** the owner writes `交期要看你們什麼時候給圖，圖哪天會好？` and the analyzer returns `track` with `waiting_on` `陳經理` and `waiting_for` `設計圖完成日`
- **THEN** Advice 310 has kind `track` with that tracking and stays open

#### Scenario: Track is not allowed without an owner reply

- **GIVEN** Advice 310 of kind `action` and only new inbound records
- **WHEN** the analyzer returns `track`
- **THEN** the decision is rejected as not allowed at this level and nothing changes

### Requirement: Re-evaluation of tracked Advice

A re-evaluation of an Advice of kind `track` SHALL tell the analyzer whom and what the owner is waiting for, and SHALL allow: `resolved` when the other party gave what was awaited or nothing remains to wait for; `update` with kind `action` when the reply needs the owner to respond or act (the Advice becomes an action and stays open); `update` without a kind when the matter still waits but what is awaited or the due date changed; `unchanged` otherwise. An inbound-only re-evaluation of a tracked Advice SHALL be allowed to resolve it.

#### Scenario: The awaited answer arrives

- **GIVEN** Advice 301 of kind `track` waits for `報價單` from 王小明
- **WHEN** 王小明 sends the quotation in the source topic and the analyzer returns `resolved`
- **THEN** Advice 301 is resolved and leaves the inbox

#### Scenario: Reply needs the owner

- **GIVEN** Advice 301 of kind `track`
- **WHEN** the other party answers with a question for the owner and the analyzer returns `update` with kind `action`
- **THEN** Advice 301 has kind `action`, is listed under 待處理, and has no next reminder

### Requirement: Counterpart reply elsewhere is checked

Each advice tick SHALL, for every open Advice of kind `track` with `counterpart_ids`, look in the captured records of the last 24 hours for inbound records whose `from_id` is among its `counterpart_ids`, dated after `since`, outside its source topic, and not yet seen by it; when there are any, it SHALL run one re-evaluation of that Advice with those records under the tracked-Advice rules, within the same limit of re-evaluations per tick, and SHALL record their `<chat>:<message>` keys as seen (the newest 50 kept). Those records SHALL NOT become inputs of the tracked Advice.

#### Scenario: Reply in a direct chat closes tracking from a group

- **GIVEN** Advice 301 of kind `track` from group -100777 with `counterpart_ids` [5501]
- **WHEN** user 5501 sends the quotation to the owner in a whitelisted direct chat and the analyzer returns `resolved`
- **THEN** Advice 301 is resolved
- **AND** the direct chat message is not an input of Advice 301

#### Scenario: Records seen once are not checked again

- **GIVEN** the direct chat message of user 5501 was checked for Advice 301 and the analyzer returned `unchanged`
- **WHEN** the next advice tick runs with no new record of user 5501
- **THEN** no re-evaluation of Advice 301 runs

### Requirement: Tracking reminders repeat until closed

An open Advice of kind `track` SHALL have a next reminder time: the day after its `due_date` at 09:00 Asia/Taipei when it has one, otherwise `since` plus 48 hours, and after each delivered reminder the delivery time plus 48 hours. A changed due date that has not passed yet SHALL move the next reminder to the day after it at 09:00. When the time is due the system SHALL send a reminder to the operator home through reminder delivery (held outside the active hours, subject `advice:<id>`), at most 3 per tick, and SHALL move the next reminder only after a successful send. Ending tracking (dismissal, resolution, a change of kind, linking a todo, deletion) SHALL clear the next reminder. The reminder text SHALL be `⏰ 追蹤提醒 A-<id> <title>`, then `你在等 <waiting_on>：<waiting_for>`, then `期限 <M/D> 已過` when the due date has passed or `已等 <n> 天` otherwise, with one row of buttons `催` (`track:nudge:<id>`), `再等` (`track:wait:<id>`) and `結案` (`track:close:<id>`), answered only for `chat.admin_id` on that reminder message.

#### Scenario: Reminder every two days without a deadline

- **GIVEN** Advice 320 became tracked on 12/14 10:00 without a due date
- **WHEN** the tick runs on 12/16 10:05 inside the active hours
- **THEN** a reminder `⏰ 追蹤提醒 A-320 …` with `已等 2 天` is sent and the next reminder is 12/18 10:05

#### Scenario: Deadline reminder repeats

- **GIVEN** Advice 301 is tracked with `due_date` 2026-12-19 and no answer
- **WHEN** the tick runs on 12/20 09:00
- **THEN** a reminder with `期限 12/19 已過` is sent and the next reminder is 12/22 09:00

#### Scenario: Reminder waits for the active hours

- **GIVEN** a tracking reminder is due at 23:30 and the active hours are 08:00–21:00
- **WHEN** the tick runs
- **THEN** the reminder is held and sent at 08:00

#### Scenario: Closed tracking is not reminded

- **GIVEN** Advice 320 was resolved by a re-evaluation
- **WHEN** its former reminder time passes
- **THEN** no reminder is sent

### Requirement: Wait and close from a tracking reminder

Pressing `再等` SHALL set the next reminder to the press time plus 48 hours, remove the keyboard and answer `好，<M/D> 再提醒你`. Pressing `結案` SHALL dismiss the Advice with reason `handled`, clear its next reminder and remove the keyboard. Restoring a dismissed Advice that is still of kind `track` SHALL set its next reminder to the restore time plus 48 hours. A press on an Advice that is no longer an open tracked Advice SHALL change nothing and answer `這則追蹤已結束`.

#### Scenario: Wait two more days

- **WHEN** the owner presses `再等` on the reminder of Advice 320 on 12/16 10:10
- **THEN** the next reminder is 12/18 10:10 and the answer is `好，12/18 再提醒你`

#### Scenario: Close from the reminder

- **WHEN** the owner presses `結案` on the reminder of Advice 320
- **THEN** Advice 320 is dismissed with reason `handled` and is not reminded again

### Requirement: Nudge draft needs the owner's confirmation

Pressing `催` on a tracking reminder, or the `催` action in the console or Mini App detail of a tracked Advice, SHALL produce a nudge draft through one isolated analysis turn (the analysis agent, the same gate and untrusted-data rules as re-evaluation) given the Advice, its tracking and the recent records of its source topic; the text SHALL be in the conversation's language, 1 to 300 characters, and the system SHALL prefix it with `（助理代問）`. The prefixed draft SHALL pass the automatic draft check; a draft that fails SHALL NOT be offered for sending and the answer SHALL say it has to be edited in the console. In Telegram the bot SHALL answer with the draft and the buttons `送出` and `取消`; the draft SHALL be held in memory for 30 minutes. `送出` SHALL send the held draft through the Advice send command as a manual send replying to the newest owned inbound message in the source topic, and after a successful send the next reminder SHALL be the send time plus 48 hours. In the console and Mini App the draft SHALL fill the reply box and be sent with the existing send action. Nothing SHALL be sent without the owner pressing `送出` or the send action.

#### Scenario: Nudge from Telegram

- **WHEN** the owner presses `催` on the reminder of Advice 320 and then `送出`
- **THEN** a message starting with `（助理代問）` is sent from the owner's account to the source topic as a manual send
- **AND** the next reminder of Advice 320 is 48 hours after the send

#### Scenario: Expired held draft

- **GIVEN** the nudge draft of Advice 320 was offered 31 minutes ago
- **WHEN** the owner presses `送出`
- **THEN** nothing is sent and the answer asks to press `催` again

#### Scenario: Draft with a link is not offered

- **WHEN** the nudge draft holds a link
- **THEN** no `送出` button is offered and the answer says to edit it in the console

### Requirement: Owner edits what is awaited

`POST /api/inbox/advice/{id}/tracking` with `waiting_on`, `waiting_for` and `due_date` SHALL replace those fields of an open Advice of kind `track` and recompute the next reminder; it SHALL answer 400 for an Advice that is not an open tracked Advice or for values outside the limits. Switching an Advice to `track` manually SHALL fill `waiting_on` from the sender name of its newest owned inbound record, `waiting_for` from its title and `due_date` null, unless the stored result already holds tracking from an earlier time it was tracked.

#### Scenario: Owner sets a deadline

- **GIVEN** open Advice 320 of kind `track` without a due date
- **WHEN** the owner saves `due_date` `2026-12-23`
- **THEN** its next reminder is 12/24 09:00
