## MODIFIED Requirements

### Requirement: Nudge draft needs the owner's confirmation

Pressing `催` on a tracking reminder or on the notification of a tracked Advice, or the `催` action in the console or Mini App detail of a tracked Advice, SHALL produce a nudge draft through one isolated analysis turn (the analysis agent, the same gate and untrusted-data rules as re-evaluation) given the Advice, its tracking and the recent records of its source topic; the text SHALL be in the conversation's language, 1 to 300 characters, and the system SHALL prefix it with `（助理代問）`. The prefixed draft SHALL pass the automatic draft check; a draft that fails SHALL NOT be offered for sending and the answer SHALL say it has to be edited in the console. In Telegram the bot SHALL answer with the draft and the buttons `送出` and `取消`; the draft SHALL be held in memory for 30 minutes. `送出` SHALL send the held draft through the Advice send command as a manual send replying to the newest owned inbound message in the source topic, and after every successful send for a tracked Advice, from Telegram, the console or the Mini App, the next reminder SHALL be the later of its current value and the send time plus 48 hours. In the console and Mini App the draft SHALL fill the reply box and be sent with the existing send action. Nothing SHALL be sent without the owner pressing `送出` or the send action.

#### Scenario: Nudge from Telegram

- **WHEN** the owner presses `催` on the reminder of Advice 320 and then `送出`
- **THEN** a message starting with `（助理代問）` is sent from the owner's account to the source topic as a manual send
- **AND** the next reminder of Advice 320 is 48 hours after the send

#### Scenario: Nudge from the console moves the reminder

- **GIVEN** the next reminder of tracked Advice 320 is due in one hour
- **WHEN** the owner sends a nudge from the console or the Mini App
- **THEN** the next reminder is 48 hours after the send

#### Scenario: Sending before a later deadline keeps the reminder

- **GIVEN** tracked Advice 301 has its next reminder ten days from now because of its due date
- **WHEN** the owner sends a message for it
- **THEN** its next reminder is unchanged

#### Scenario: Expired held draft

- **GIVEN** the nudge draft of Advice 320 was offered 31 minutes ago
- **WHEN** the owner presses `送出`
- **THEN** nothing is sent and the answer asks to press `催` again

#### Scenario: Draft with a link is not offered

- **WHEN** the nudge draft holds a link
- **THEN** no `送出` button is offered and the answer says to edit it in the console

### Requirement: Wait and close from a tracking reminder

Every `track:` button (`nudge`, `wait`, `close`, `send`, `cancel`) SHALL act only for `chat.admin_id`; a press by anyone else, including other allowed users of the chat, SHALL change nothing, send nothing, keep the keyboard and the held draft, and answer that only the owner can do this. Pressing `再等` SHALL set the next reminder to the press time plus 48 hours, remove the keyboard and answer `好，<M/D> 再提醒你`. Pressing `結案`, on a reminder or on the notification of a tracked Advice, SHALL dismiss the Advice with reason `handled`, clear its next reminder and remove the keyboard. Restoring a dismissed Advice that is still of kind `track` SHALL set its next reminder to the restore time plus 48 hours. A press on an Advice that is no longer an open tracked Advice SHALL change nothing and answer `這則追蹤已結束`.

#### Scenario: Wait two more days

- **WHEN** the owner presses `再等` on the reminder of Advice 320 on 12/16 10:10
- **THEN** the next reminder is 12/18 10:10 and the answer is `好，12/18 再提醒你`

#### Scenario: Close from the reminder

- **WHEN** the owner presses `結案` on the reminder of Advice 320
- **THEN** Advice 320 is dismissed with reason `handled` and is not reminded again

#### Scenario: Another allowed user presses a button

- **GIVEN** user 7702 is an allowed user of the operator home and is not `chat.admin_id`
- **WHEN** user 7702 presses `送出` under a nudge draft
- **THEN** nothing is sent and the owner can still press `送出`

#### Scenario: Close from the notification

- **GIVEN** the notification of tracked Advice 320 shows `催`, `結案` and `不需要`
- **WHEN** the owner presses `結案`
- **THEN** Advice 320 is dismissed with reason `handled`, is not reminded again, and the notification carries no buttons
