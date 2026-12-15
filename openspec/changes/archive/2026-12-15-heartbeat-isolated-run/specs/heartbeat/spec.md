## MODIFIED Requirements

### Requirement: Heartbeat fires on a configured interval and targets the main conversation

The system SHALL run a heartbeat loop that, every `heartbeat.interval_minutes`, attempts one heartbeat run whose reply goes to the main conversation identified by `config.chat.hello_destination()`. The loop SHALL re-read heartbeat settings on every tick. When `heartbeat.enabled` is false the tick SHALL do nothing. A tick missed because the process was busy or suspended SHALL NOT be replayed.

#### Scenario: Disabled heartbeat does nothing

- **GIVEN** `heartbeat.enabled` is false
- **WHEN** an interval tick occurs
- **THEN** no agent turn is started and no message is sent

#### Scenario: Enabled heartbeat targets the home destination

- **GIVEN** `heartbeat.enabled` is true, a non-empty `HEARTBEAT.md`, and no active-hours restriction
- **WHEN** an interval tick occurs
- **THEN** one heartbeat run starts and a reply it produces is sent to `hello_destination()`

#### Scenario: Missed ticks are not replayed

- **GIVEN** the loop was unable to run for three intervals
- **WHEN** the loop resumes
- **THEN** at most one tick fires, not three

## REMOVED Requirements

### Requirement: Heartbeat skips when the main session is busy

**Reason**: 心跳不再使用主對話 session，主對話忙碌與否不影響心跳（擁有者 2026-12-11 決定改為獨立一次性執行）。

**Migration**: 由「Heartbeat runs do not overlap」取代：只在上一次心跳尚未結束時跳過。

### Requirement: Heartbeat shares and creates the main session

**Reason**: 每次心跳讀整段主對話造成大量快取讀取（ai-run-log 2026-12-10～11：每次約 24 萬 token）。

**Migration**: 由「Heartbeat runs in its own short-lived session」與「Delivered heartbeat reminders are noted to the main conversation」取代。

## ADDED Requirements

### Requirement: Heartbeat runs in its own short-lived session

Each heartbeat run SHALL open a new agent session with the coordinator's agent, model and effort, in the coordinator's working directory, with the short-lived tool set of scheduled runs plus `heartbeat_list`, `heartbeat_add` and `heartbeat_remove`, SHALL prompt it once with the heartbeat prompt, and SHALL close it afterwards. A heartbeat run SHALL NOT prompt, open or register the main conversation's session.

#### Scenario: Main session is untouched

- **GIVEN** the main conversation has a live session
- **WHEN** a heartbeat run happens
- **THEN** the main session receives no prompt and a separate session is opened and closed

#### Scenario: Busy main conversation does not stop the heartbeat

- **GIVEN** the main session is answering a user message
- **WHEN** an interval tick occurs
- **THEN** the heartbeat run still happens and the user turn is unaffected

### Requirement: Delivered heartbeat reminders are noted to the main conversation

When a heartbeat run's reply is sent to the main conversation, the system SHALL keep its text, cut to 1,000 characters, as a background reminder note, holding at most the 5 newest notes in memory. The next time the main conversation handles a user message, the notes SHALL be put before that message as context marked as reminders sent earlier by the heartbeat, and SHALL then be cleared. No extra agent turn SHALL be run for the notes.

#### Scenario: Next user message carries the reminder

- **GIVEN** a heartbeat run sent `T-56 期限是今天`
- **WHEN** the user then sends `幫我延到明天`
- **THEN** the main session's prompt for that message contains the reminder text before the user's message
- **AND** the following user message does not contain it again

### Requirement: Heartbeat runs do not overlap

When a heartbeat tick occurs while the previous heartbeat run has not finished, the system SHALL skip that tick and log it.

#### Scenario: Slow run skips the next tick

- **GIVEN** a heartbeat run is still running
- **WHEN** the next interval tick occurs
- **THEN** no second run starts