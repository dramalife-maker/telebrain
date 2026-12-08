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

The system SHALL read `HEARTBEAT.md` from the root of the brain working directory on every tick. When the file is non-empty its full text SHALL be embedded in the heartbeat prompt, and the prompt SHALL instruct the agent to follow the checklist strictly and to reply with only `HEARTBEAT_OK` when nothing needs attention. The file SHALL count as empty when it does not exist, cannot be read, is whitespace-only, or contains only Markdown headings, blank lines, and empty list items. The tick SHALL be skipped without calling the agent when the file is empty and the preset checks found nothing to report; when the file is empty but preset checks found something, the turn SHALL run with only the preset facts.

#### Scenario: Missing file and no preset findings skip the tick

- **GIVEN** the brain working directory has no `HEARTBEAT.md` and the preset checks find nothing new
- **WHEN** an interval tick occurs
- **THEN** no agent turn is started

#### Scenario: Missing file with a preset finding still runs

- **GIVEN** no `HEARTBEAT.md` and a todo due within two hours not yet reported
- **WHEN** an interval tick occurs
- **THEN** one agent turn runs with the preset facts

#### Scenario: File with content is embedded in the prompt

- **GIVEN** `HEARTBEAT.md` contains the line `- check the deploy status`
- **WHEN** a heartbeat turn runs
- **THEN** the prompt sent to the agent contains `- check the deploy status`

##### Example: emptiness judgement

| File content | Counts as empty |
|--------------|-----------------|
| (file absent) | yes |
| whitespace and blank lines only | yes |
| a heading, then an empty `- ` item and an empty `- [ ] ` item | yes |
| a heading, then `- [ ] check mail` | no |


<!-- @trace
source: heartbeat-presets
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - cmd/rdbms/migrate/files/1796560000_create_heartbeat_notices.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/heartbeat/controller.go
  - controllers/testticks/controller.go
  - database/repository/heartbeat_notice.go
  - database/repository/heartbeat_source.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - domain/heartbeat/notice.go
  - domain/heartbeat/outcome.go
  - domain/heartbeat/preset.go
  - domain/heartbeat/prompt.go
  - domain/settings/config.go
  - domain/settings/default_briefing.txt
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - routers/console.go
  - scripts/test-views.cjs
  - services/conversation/heartbeat.go
  - services/heartbeat/heartbeat.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/form.js
tests:
  - cmd/rdbms/migrate/heartbeat_notices_test.go
  - controllers/heartbeat/controller_test.go
  - controllers/testticks/controller_test.go
  - database/repository/heartbeat_test.go
  - domain/heartbeat/notice_test.go
  - domain/heartbeat/preset_test.go
  - domain/settings/registry_test.go
  - services/heartbeat/presets_test.go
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

---
### Requirement: Heartbeat preset checks

The heartbeat settings SHALL have four switches: `check_due`, `check_inbox`, `check_stuck`, and `check_preview`. On every tick inside active hours the system SHALL evaluate the enabled checks itself, without the agent, with fixed thresholds in Taiwan time:
- `check_due`: an open or in-progress todo with a due time within the next 2 hours is `due_soon`; one whose due time has passed, or whose due date is before today, is `overdue`; one due today without a time is `due_today`, reported only by the first tick of the day.
- `check_inbox`: a sent, open Advice of kind `action` without `todo_ref`, sent more than 4 hours ago, is `inbox_stale`.
- `check_stuck`: an in-progress todo not updated for more than 3 days is `stuck`.
- `check_preview`: the first tick at or after 08:00 each day produces one `preview` with today's todos and schedules.
Findings SHALL carry only owner-side facts: todo titles and times, Advice ids, and chat names truncated to 30 characters after the untrusted-text sanitiser. Advice summaries SHALL NOT be included.

#### Scenario: Todo due soon is found

- **GIVEN** `check_due` is on and an open todo is due today at 17:00
- **WHEN** a tick runs at 15:30
- **THEN** the findings include that todo as `due_soon`

#### Scenario: Informational and todo-linked Advice are not stale

- **GIVEN** `check_inbox` is on, an Advice of kind `fyi` and an Advice linked to a todo were both sent 5 hours ago
- **WHEN** a tick runs
- **THEN** neither is a finding

#### Scenario: Preview only once a day

- **GIVEN** `check_preview` is on and ticks run at 08:00 and 08:30
- **WHEN** both ticks run
- **THEN** only the 08:00 tick has a `preview` finding


<!-- @trace
source: heartbeat-presets
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - cmd/rdbms/migrate/files/1796560000_create_heartbeat_notices.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/heartbeat/controller.go
  - controllers/testticks/controller.go
  - database/repository/heartbeat_notice.go
  - database/repository/heartbeat_source.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - domain/heartbeat/notice.go
  - domain/heartbeat/outcome.go
  - domain/heartbeat/preset.go
  - domain/heartbeat/prompt.go
  - domain/settings/config.go
  - domain/settings/default_briefing.txt
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - routers/console.go
  - scripts/test-views.cjs
  - services/conversation/heartbeat.go
  - services/heartbeat/heartbeat.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/form.js
tests:
  - cmd/rdbms/migrate/heartbeat_notices_test.go
  - controllers/heartbeat/controller_test.go
  - controllers/testticks/controller_test.go
  - database/repository/heartbeat_test.go
  - domain/heartbeat/notice_test.go
  - domain/heartbeat/preset_test.go
  - domain/settings/registry_test.go
  - services/heartbeat/presets_test.go
-->

---
### Requirement: Heartbeat reports each finding once per state

The system SHALL record each reported finding by subject (todo or Advice id) and state. A finding SHALL be reported when its subject has never been reported in that state; `overdue`, `inbox_stale`, and `stuck` findings SHALL additionally be reported again at most once per Taiwan day, at the first tick of the day that finds them. A change of state (for example `due_soon` to `overdue`) SHALL be reported. Findings SHALL be recorded as reported only when the turn delivered a message.

#### Scenario: Same finding is not repeated

- **GIVEN** a `due_soon` todo was reported at 15:30
- **WHEN** ticks run at 16:00 and 16:30
- **THEN** the todo is not in their findings

#### Scenario: Escalation is reported

- **GIVEN** a todo reported as `due_soon` at 15:30 with due time 17:00
- **WHEN** a tick runs at 17:30 and the todo is still open
- **THEN** it is reported as `overdue`

#### Scenario: Stale Advice reminded once next day

- **GIVEN** an Advice reported as `inbox_stale` yesterday and still unhandled
- **WHEN** the first tick today and a later tick today run
- **THEN** only the first tick today reports it


<!-- @trace
source: heartbeat-presets
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - cmd/rdbms/migrate/files/1796560000_create_heartbeat_notices.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/heartbeat/controller.go
  - controllers/testticks/controller.go
  - database/repository/heartbeat_notice.go
  - database/repository/heartbeat_source.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - domain/heartbeat/notice.go
  - domain/heartbeat/outcome.go
  - domain/heartbeat/preset.go
  - domain/heartbeat/prompt.go
  - domain/settings/config.go
  - domain/settings/default_briefing.txt
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - routers/console.go
  - scripts/test-views.cjs
  - services/conversation/heartbeat.go
  - services/heartbeat/heartbeat.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/form.js
tests:
  - cmd/rdbms/migrate/heartbeat_notices_test.go
  - controllers/heartbeat/controller_test.go
  - controllers/testticks/controller_test.go
  - database/repository/heartbeat_test.go
  - domain/heartbeat/notice_test.go
  - domain/heartbeat/preset_test.go
  - domain/settings/registry_test.go
  - services/heartbeat/presets_test.go
-->

---
### Requirement: Heartbeat merges findings and caps daily messages

When a tick has findings or a non-empty checklist, the system SHALL run one agent turn whose prompt lists all findings as facts and asks for a single merged message (or `HEARTBEAT_OK`), written in a clear and direct tone, as a quick-to-skim list, without exaggeration or clickbait wording. The system SHALL count heartbeat messages delivered per Taiwan day and SHALL NOT start a heartbeat turn once 20 messages were delivered that day; findings skipped by the cap SHALL stay unreported so they surface the next day. Ticks outside active hours SHALL NOT run, and the findings they would have had SHALL be found by the next tick inside active hours.

#### Scenario: Two findings make one message

- **GIVEN** a `due_soon` todo and an `inbox_stale` Advice in the same tick
- **WHEN** the turn delivers
- **THEN** exactly one heartbeat message is sent and both findings are recorded as reported
- **AND** the turn prompt contains the tone instruction (clear, direct, skimmable, no clickbait)

#### Scenario: Daily cap stops turns

- **GIVEN** 20 heartbeat messages were delivered today
- **WHEN** a tick has findings
- **THEN** no agent turn starts and the findings stay unreported


<!-- @trace
source: heartbeat-presets
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - cmd/rdbms/migrate/files/1796560000_create_heartbeat_notices.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/heartbeat/controller.go
  - controllers/testticks/controller.go
  - database/repository/heartbeat_notice.go
  - database/repository/heartbeat_source.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - domain/heartbeat/notice.go
  - domain/heartbeat/outcome.go
  - domain/heartbeat/preset.go
  - domain/heartbeat/prompt.go
  - domain/settings/config.go
  - domain/settings/default_briefing.txt
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - routers/console.go
  - scripts/test-views.cjs
  - services/conversation/heartbeat.go
  - services/heartbeat/heartbeat.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/form.js
tests:
  - cmd/rdbms/migrate/heartbeat_notices_test.go
  - controllers/heartbeat/controller_test.go
  - controllers/testticks/controller_test.go
  - database/repository/heartbeat_test.go
  - domain/heartbeat/notice_test.go
  - domain/heartbeat/preset_test.go
  - domain/settings/registry_test.go
  - services/heartbeat/presets_test.go
-->

---
### Requirement: Heartbeat defaults and settings section

New installations SHALL default to heartbeat enabled, active hours `08:00-21:00`, `check_due` and `check_inbox` on, and `check_stuck` and `check_preview` off. Existing installations SHALL keep their stored heartbeat switch and active hours, with absent check switches treated as off. The settings heartbeat section SHALL show the main switch, interval, active hours, the four check switches each with its one-line rule, the custom checklist editor (the content of `HEARTBEAT.md`), and `今天已發 n/20 則`. While the heartbeat or all check switches are off, the section SHALL show a dismissible prompt offering to turn on the default checks; its dismissal SHALL be remembered in the browser.

#### Scenario: Existing installation is not switched on

- **GIVEN** stored settings with heartbeat disabled from before this change
- **WHEN** telebrain starts after upgrading
- **THEN** the heartbeat stays disabled and the settings section shows the prompt

#### Scenario: Prompt turns on the defaults

- **WHEN** the owner presses `打開` on the prompt and saves
- **THEN** the heartbeat is enabled with `check_due` and `check_inbox` on

<!-- @trace
source: heartbeat-presets
updated: 2026-12-07
code:
  - AGENTS.md
  - CHANGELOG.md
  - cmd/rdbms/migrate/files/1796560000_create_heartbeat_notices.go
  - cmd/rdbms/migrate/version.go
  - cmd/server/providers.go
  - cmd/server/wire.go
  - cmd/server/wire_gen.go
  - controllers/heartbeat/controller.go
  - controllers/testticks/controller.go
  - database/repository/heartbeat_notice.go
  - database/repository/heartbeat_source.go
  - docs/design/architecture.md
  - docs/design/frontend.md
  - domain/heartbeat/notice.go
  - domain/heartbeat/outcome.go
  - domain/heartbeat/preset.go
  - domain/heartbeat/prompt.go
  - domain/settings/config.go
  - domain/settings/default_briefing.txt
  - domain/settings/registry.go
  - domain/settings/testdata/first_run_config.json
  - routers/console.go
  - scripts/test-views.cjs
  - services/conversation/heartbeat.go
  - services/heartbeat/heartbeat.go
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
  - views/js/settings/form.js
tests:
  - cmd/rdbms/migrate/heartbeat_notices_test.go
  - controllers/heartbeat/controller_test.go
  - controllers/testticks/controller_test.go
  - database/repository/heartbeat_test.go
  - domain/heartbeat/notice_test.go
  - domain/heartbeat/preset_test.go
  - domain/settings/registry_test.go
  - services/heartbeat/presets_test.go
-->

---
### Requirement: Custom checklist is edited in a side drawer

The heartbeat page SHALL show the custom checklist as a summary row with the number of non-blank lines (`N 條`, or `尚未設定` when empty) and an icon-only edit button (pencil icon, accessible name and tooltip `編輯自訂項目`) instead of an inline text box. The button SHALL open a drawer from the right, styled like the Agent page drawer, with the title `自訂項目`, the note `HEARTBEAT.md`, a monospace text box loaded with the current checklist, an unsaved marker and a save button. Saving SHALL use the existing checklist API, close the drawer and update the summary; a failed save SHALL keep the drawer open with the error. Closing with unsaved changes (close button, backdrop or Esc) SHALL first ask to discard them. Focus SHALL move to the text box on open and back to the edit button on close. The drawer close button SHALL be the x icon and the save button SHALL show the save icon with `儲存`.

#### Scenario: Edit and save in the drawer

- **GIVEN** the checklist has 2 non-blank lines
- **WHEN** the owner opens the drawer, adds a line and saves
- **THEN** the drawer closes and the summary shows `3 條`

#### Scenario: Closing with unsaved changes asks first

- **WHEN** the owner edits the text and presses Esc
- **THEN** a confirmation to discard the changes appears, and cancelling keeps the drawer open with the edits

<!-- @trace
source: heartbeat-checklist-drawer
updated: 2026-12-08
code:
  - CHANGELOG.md
  - scripts/test-views.cjs
  - views/css/pages.css
  - views/index.html
  - views/js/schedule/automation.js
-->