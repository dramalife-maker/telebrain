# reminder-delivery Specification

## Purpose

Keep the system reminders inside the reminder hours, send what was held once they open, and stop the heartbeat from repeating what another source just reminded.

## Requirements

### Requirement: System reminders follow the reminder hours

The system SHALL treat `heartbeat.active_hours` as the reminder hours of every system reminder, with the same window rules as the heartbeat (start inclusive, end exclusive, a later start crossing midnight, absent meaning all day), whether or not the heartbeat is enabled. System reminders are: the inbox Advice notification, the digest confirmation list, the notices and hourly summary of automatic asking, and the daily habit proposals. Outside the reminder hours the system SHALL NOT send a system reminder; it SHALL keep what it would have sent and send it at the first moment the window is open. A change of the hours SHALL apply to what is already kept. When no digest has ever run, a digest slot of the previous Taiwan day that fell outside the reminder hours SHALL be due at the opening, before the slots of the day. Scheduled tasks, followups, coworker questions, the supervisor startup and session-lost notices, and replies to the owner's own messages SHALL NOT be held.

#### Scenario: Advice found at night waits for the morning

- **GIVEN** reminder hours `08:00-21:00` and an Advice that becomes ready to notify at 23:10
- **WHEN** the inbox runner ticks at 23:10 and at 08:00 the next day
- **THEN** nothing is sent at 23:10
- **AND** the Advice notification with its buttons is sent at 08:00

#### Scenario: Digest time outside the window moves to the opening

- **GIVEN** reminder hours `08:00-21:00` and a digest time of `22:00`
- **WHEN** the digest runs on that day
- **THEN** its confirmation list is sent once at 08:00 the next day

#### Scenario: First digest ever waits for the opening too

- **GIVEN** reminder hours `08:00-21:00`, the only digest time `22:00`, and no digest has ever run
- **WHEN** the digest step runs at 22:00 and at 08:00 the next day
- **THEN** nothing runs at 22:00
- **AND** the digest of the 22:00 slot runs at 08:00

#### Scenario: Habit proposals wait for the window

- **GIVEN** reminder hours `08:00-21:00`
- **WHEN** the daily habit run finds proposals at 21:00
- **THEN** the proposals are stored at 21:00 and their message is sent at 08:00 the next day

#### Scenario: Widened hours still send the kept proposals

- **GIVEN** reminder hours `08:00-21:00` and proposals stored without a message at 21:01
- **WHEN** the owner changes the hours to `08:00-22:00` at 21:05 and the step runs at 21:06
- **THEN** the message of the proposals is sent at 21:06, once

#### Scenario: Owner's own schedule is not held

- **GIVEN** reminder hours `08:00-21:00` and a schedule of the owner due at 23:00
- **WHEN** the scheduler ticks at 23:00
- **THEN** the schedule runs and sends at 23:00

#### Scenario: No window sends all day

- **GIVEN** `heartbeat.active_hours` is absent
- **WHEN** an Advice becomes ready to notify at 03:00
- **THEN** it is sent at 03:00


<!-- @trace
source: reminder-delivery
updated: 2026-12-16
code:
  - domain/inbox/schedule.go
  - services/inbox/digest.go
  - services/inbox/habits.go
tests:
  - domain/inbox/schedule_test.go
  - services/inbox/reminder_delivery_test.go
-->

---
### Requirement: Held plain notices are sent as one message

The system SHALL store a plain-text system reminder that falls outside the reminder hours as a held notice with its source, subjects and text. At the first moment the window is open, the system SHALL send all held notices as one message, oldest first, and delete them once it is sent. When any held notice carried the button to pause automatic asking, the combined message SHALL carry it once. A system reminder with buttons of its own SHALL NOT be combined; held reminders with buttons SHALL be sent one by one in the order they were held.

#### Scenario: Night notices of automatic asking arrive together

- **GIVEN** reminder hours `08:00-21:00` and two notices of automatic asking held at 01:00 and 04:00, one with the pause button
- **WHEN** the window opens at 08:00
- **THEN** one message is sent with the 01:00 notice before the 04:00 notice and one pause button

#### Scenario: Held notices survive a restart

- **GIVEN** a held notice stored at 02:00
- **WHEN** the app restarts at 03:00 and the window opens at 08:00
- **THEN** the notice is sent at 08:00


<!-- @trace
source: reminder-delivery
updated: 2026-12-16
code:
  - domain/inbox/schedule.go
  - services/inbox/digest.go
  - services/inbox/habits.go
tests:
  - domain/inbox/schedule_test.go
  - services/inbox/reminder_delivery_test.go
-->

---
### Requirement: A subject is reminded once in four hours across sources

Every system reminder SHALL carry the subjects it is about: `advice:<id>`, `todo:<id>`, or `message:<chat id>:<thread key>:<message id>`. After a reminder is sent, the system SHALL record for each subject the time and the source. The findings of a heartbeat turn SHALL leave out each subject that another source recorded less than 4 hours earlier, and when nothing is left the tick SHALL behave as one whose preset checks found nothing new. The inbox Advice notification, the digest confirmation list, and the notices and hourly summary of automatic asking SHALL always be sent in full and recorded: the first two are where the owner acts on the item, and the last two account for messages sent on the owner's behalf. The daily briefing SHALL neither be filtered nor recorded. Editing a message already sent SHALL NOT be a reminder. Records SHALL survive a restart and be deleted after 2 days. The rules each source has for its own repeats SHALL be unchanged.

#### Scenario: Heartbeat leaves out an Advice just asked about

- **GIVEN** the hourly summary of automatic asking at 10:00 listed a message sent for Advice 42
- **WHEN** the heartbeat at 12:00 finds Advice 42 stale
- **THEN** Advice 42 is not in the 12:00 turn

#### Scenario: Four hours later the subject may be reminded again

- **GIVEN** Advice 42 was recorded by another source at 10:00 and is still unhandled
- **WHEN** the heartbeat at 14:30 finds it stale
- **THEN** the heartbeat may report it

##### Example: four-hour boundary

| last recorded by another source | heartbeat at | subject kept |
|---------------------------------|--------------|--------------|
| 10:00 | 13:59 | no |
| 10:00 | 14:00 | yes |
| none | any | yes |

#### Scenario: Summary of automatic asking is never shortened

- **GIVEN** Advice 42 was notified at 10:00
- **WHEN** the hourly summary at 11:00 covers a message sent for Advice 42
- **THEN** the summary lists it

#### Scenario: Briefing does not block a reminder

- **GIVEN** the daily briefing at 08:00 listed todo 7
- **WHEN** the heartbeat at 08:30 finds todo 7 due soon
- **THEN** the heartbeat may report todo 7

<!-- @trace
source: reminder-delivery
updated: 2026-12-16
code:
  - domain/inbox/schedule.go
  - services/inbox/digest.go
  - services/inbox/habits.go
tests:
  - domain/inbox/schedule_test.go
  - services/inbox/reminder_delivery_test.go
-->