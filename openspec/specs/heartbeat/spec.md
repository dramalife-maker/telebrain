# heartbeat Specification

## Purpose

Heartbeat periodically wakes the main conversation's agent to work through a user-maintained checklist (`HEARTBEAT.md`), staying silent unless the agent has something to report.

## Requirements

### Requirement: Heartbeat fires on a configured interval and targets the main conversation

The system SHALL run a heartbeat loop that, every `heartbeat.interval_minutes`, attempts one agent turn in the main conversation identified by `config.chat.hello_destination()`. The loop SHALL re-read heartbeat settings on every tick. When `heartbeat.enabled` is false the tick SHALL do nothing. A tick missed because the process was busy or suspended SHALL NOT be replayed.

#### Scenario: Disabled heartbeat does nothing

- **GIVEN** `heartbeat.enabled` is false
- **WHEN** an interval tick occurs
- **THEN** no agent turn is started and no message is sent

#### Scenario: Enabled heartbeat targets the home destination

- **GIVEN** `heartbeat.enabled` is true, a non-empty `HEARTBEAT.md`, and no active-hours restriction
- **WHEN** an interval tick occurs
- **THEN** one agent turn runs in the session keyed by `hello_destination()`

#### Scenario: Missed ticks are not replayed

- **GIVEN** the loop was unable to run for three intervals
- **WHEN** the loop resumes
- **THEN** at most one tick fires, not three


<!-- @trace
source: add-heartbeat
updated: 2026-10-22
code:
  - src/db/settings.rs
  - src/db/store.rs
  - src/lib.rs
  - README.md
  - src/db/schema.sql
  - src/heartbeat.rs
  - src/main.rs
  - src/config.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/claude_code.rs
  - src/settings/tests.rs
  - src/brain.rs
  - CHANGELOG.md
-->

---
### Requirement: Heartbeat respects active hours

When `heartbeat.active_hours` is set to `HH:MM-HH:MM`, the system SHALL run heartbeat turns only when the current time in the `scheduler.timezone` zone falls inside that window. The start time SHALL be inclusive and the end time exclusive. A start time later than the end time SHALL denote a window that crosses midnight. When `active_hours` is absent the heartbeat SHALL be active all day. A window whose start equals its end SHALL be rejected as invalid.

#### Scenario: Tick outside the window is skipped

- **GIVEN** `active_hours` is `08:00-23:00` and the local time is `03:00`
- **WHEN** an interval tick occurs
- **THEN** no agent turn is started

#### Scenario: Overnight window includes late evening and early morning

- **GIVEN** `active_hours` is `22:00-06:00`
- **WHEN** the local time is `23:30` or `05:59`
- **THEN** the heartbeat is inside the window

##### Example: window boundaries

| active_hours | local time | inside window |
|--------------|------------|---------------|
| 08:00-23:00 | 08:00 | yes |
| 08:00-23:00 | 23:00 | no |
| 22:00-06:00 | 06:00 | no |
| 22:00-06:00 | 22:00 | yes |
| 22:00-06:00 | 12:00 | no |

#### Scenario: Equal start and end is rejected

- **WHEN** settings are loaded or saved with `active_hours` equal to `09:00-09:00`
- **THEN** validation fails and the heartbeat is not started


<!-- @trace
source: add-heartbeat
updated: 2026-10-22
code:
  - src/db/settings.rs
  - src/db/store.rs
  - src/lib.rs
  - README.md
  - src/db/schema.sql
  - src/heartbeat.rs
  - src/main.rs
  - src/config.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/claude_code.rs
  - src/settings/tests.rs
  - src/brain.rs
  - CHANGELOG.md
-->

---
### Requirement: HEARTBEAT.md gates and drives each heartbeat

The system SHALL read `HEARTBEAT.md` from the root of the brain working directory on every tick and embed its full text in the heartbeat prompt. The prompt SHALL instruct the agent to follow the checklist strictly and to reply with only `HEARTBEAT_OK` when nothing needs attention. The tick SHALL be skipped without calling the agent when the file does not exist, cannot be read, is whitespace-only, or contains only Markdown headings, blank lines, and empty list items.

#### Scenario: Missing file skips the tick

- **GIVEN** the brain working directory has no `HEARTBEAT.md`
- **WHEN** an interval tick occurs
- **THEN** no agent turn is started

#### Scenario: File with content is embedded in the prompt

- **GIVEN** `HEARTBEAT.md` contains the line `- check the deploy status`
- **WHEN** a heartbeat turn runs
- **THEN** the prompt sent to the agent contains `- check the deploy status`

##### Example: emptiness judgement

| File content | Skipped |
|--------------|---------|
| (file absent) | yes |
| whitespace and blank lines only | yes |
| a heading, then an empty `- ` item and an empty `- [ ] ` item | yes |
| a heading, then `- [ ] check mail` | no |


<!-- @trace
source: add-heartbeat
updated: 2026-10-22
code:
  - src/db/settings.rs
  - src/db/store.rs
  - src/lib.rs
  - README.md
  - src/db/schema.sql
  - src/heartbeat.rs
  - src/main.rs
  - src/config.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/claude_code.rs
  - src/settings/tests.rs
  - src/brain.rs
  - CHANGELOG.md
-->

---
### Requirement: Heartbeat skips when the main session is busy

When the main conversation's session is processing another turn at the moment a heartbeat fires, the system SHALL skip that heartbeat without waiting or queuing, and SHALL NOT delay or interrupt the in-progress turn.

#### Scenario: Busy session is skipped

- **GIVEN** the main session slot's lock is held by a user turn
- **WHEN** an interval tick occurs
- **THEN** the heartbeat is skipped and the user turn is unaffected


<!-- @trace
source: add-heartbeat
updated: 2026-10-22
code:
  - src/db/settings.rs
  - src/db/store.rs
  - src/lib.rs
  - README.md
  - src/db/schema.sql
  - src/heartbeat.rs
  - src/main.rs
  - src/config.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/claude_code.rs
  - src/settings/tests.rs
  - src/brain.rs
  - CHANGELOG.md
-->

---
### Requirement: Heartbeat shares and creates the main session

A heartbeat turn SHALL run in the main conversation's registered session. When no live session is registered for that key, the system SHALL obtain one through the same open-or-resume path used for user messages and SHALL register it in `SessionRegistry`, so a later user message in the main conversation continues the same session.

#### Scenario: No live session opens and registers one

- **GIVEN** `SessionRegistry` has no entry for the main conversation
- **WHEN** a heartbeat turn runs
- **THEN** a session is opened or resumed and the registry contains an entry for the main conversation afterwards

#### Scenario: User message continues the heartbeat-created session

- **GIVEN** a heartbeat turn created the main session
- **WHEN** the user sends a message in the main conversation
- **THEN** the message is handled by that same session without opening another


<!-- @trace
source: add-heartbeat
updated: 2026-10-22
code:
  - src/db/settings.rs
  - src/db/store.rs
  - src/lib.rs
  - README.md
  - src/db/schema.sql
  - src/heartbeat.rs
  - src/main.rs
  - src/config.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/claude_code.rs
  - src/settings/tests.rs
  - src/brain.rs
  - CHANGELOG.md
-->

---
### Requirement: HEARTBEAT_OK replies are suppressed

After a heartbeat turn, the system SHALL decide whether to deliver the reply. The reply SHALL be suppressed (no message sent) when it contains the token `HEARTBEAT_OK` and, after removing every occurrence of the token and trimming whitespace, the remaining text is at most 300 Unicode characters. A reply with no text and no files SHALL also be suppressed. A reply that carries files SHALL NOT be suppressed. Any other reply SHALL be delivered to the main conversation in the same format as a normal reply.

#### Scenario: Bare token is suppressed

- **WHEN** the agent replies `HEARTBEAT_OK`
- **THEN** no message is sent to the chat

#### Scenario: Token with a short note is suppressed

- **WHEN** the agent replies `HEARTBEAT_OK, nothing pending today`
- **THEN** no message is sent to the chat

#### Scenario: Substantive reply is delivered

- **WHEN** the agent replies with text that does not contain `HEARTBEAT_OK`
- **THEN** that text is sent to the main conversation

##### Example: threshold boundary

| Reply | Delivered |
|-------|-----------|
| `HEARTBEAT_OK` | no |
| `HEARTBEAT_OK` plus 300 other characters | no |
| `HEARTBEAT_OK` plus 301 other characters | yes |
| 400 characters without the token | yes |
| empty reply, no files | no |
| `HEARTBEAT_OK` with one attached file | yes |


<!-- @trace
source: add-heartbeat
updated: 2026-10-22
code:
  - src/db/settings.rs
  - src/db/store.rs
  - src/lib.rs
  - README.md
  - src/db/schema.sql
  - src/heartbeat.rs
  - src/main.rs
  - src/config.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/claude_code.rs
  - src/settings/tests.rs
  - src/brain.rs
  - CHANGELOG.md
-->

---
### Requirement: Heartbeat turns send no placeholder message

A heartbeat turn SHALL NOT send a placeholder or live-status message before the agent replies.

#### Scenario: Silent heartbeat leaves no trace in the chat

- **WHEN** a heartbeat turn ends with a suppressed reply
- **THEN** the chat received no message during that turn


<!-- @trace
source: add-heartbeat
updated: 2026-10-22
code:
  - src/db/settings.rs
  - src/db/store.rs
  - src/lib.rs
  - README.md
  - src/db/schema.sql
  - src/heartbeat.rs
  - src/main.rs
  - src/config.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/claude_code.rs
  - src/settings/tests.rs
  - src/brain.rs
  - CHANGELOG.md
-->

---
### Requirement: Heartbeat failures are logged only

When opening the session, running the turn, or sending the reply fails, the system SHALL record the failure in the log and SHALL NOT notify the user or retry before the next tick. A prompt timeout SHALL close the dead session and open a fresh one, as for user turns.

#### Scenario: Agent error stays silent

- **WHEN** the agent turn returns an error during a heartbeat
- **THEN** an error is logged and no message is sent to the chat

#### Scenario: Next tick runs normally after a failure

- **GIVEN** a previous heartbeat turn failed
- **WHEN** the next interval tick occurs
- **THEN** the heartbeat runs as usual

<!-- @trace
source: add-heartbeat
updated: 2026-10-22
code:
  - src/db/settings.rs
  - src/db/store.rs
  - src/lib.rs
  - README.md
  - src/db/schema.sql
  - src/heartbeat.rs
  - src/main.rs
  - src/config.rs
  - src/mcp/tools.rs
  - src/settings/handlers.rs
  - src/settings/page.html
  - src/agents/profiles/claude_code.rs
  - src/settings/tests.rs
  - src/brain.rs
  - CHANGELOG.md
-->