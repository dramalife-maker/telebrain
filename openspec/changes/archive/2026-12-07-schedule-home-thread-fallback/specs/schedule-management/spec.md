## ADDED Requirements

### Requirement: Schedules to the home group fall back to the home thread

When a schedule or followup targets the configured home group (`chat_id` equal to `chat.group_id`) without a topic (thread absent or `0`) and `chat.home_thread_id` is set (greater than 0), its delivery, its agent session key, and the files it sends SHALL use `chat.home_thread_id` as the topic instead of the group's General. The resolution SHALL happen when the schedule runs, using the current settings, so existing rows and rows created by tools with thread `0` are covered; schedules to other chats or with an explicit non-zero topic SHALL be unchanged. Creating or editing a schedule with thread `0` SHALL store it as no thread.

#### Scenario: Home group schedule without topic goes to the home thread

- **GIVEN** `chat.group_id = -100123`, `chat.home_thread_id = 42`, and an active schedule with `chat_id = -100123` and thread `0`
- **WHEN** the schedule runs
- **THEN** its message is sent to chat `-100123` topic `42`
- **AND** its agent session uses the key for `(-100123, 42)`

#### Scenario: Explicit topic is kept

- **GIVEN** the same settings and a schedule with `chat_id = -100123` and thread `7`
- **WHEN** the schedule runs
- **THEN** its message is sent to topic `7`

#### Scenario: No home thread configured keeps General

- **GIVEN** `chat.home_thread_id` is not set and a schedule with `chat_id = -100123` and no thread
- **WHEN** the schedule runs
- **THEN** its message is sent to the group without a topic

#### Scenario: Thread zero is stored as no thread

- **WHEN** a schedule is created through `schedule_add` with thread `0`
- **THEN** the stored schedule has no thread
