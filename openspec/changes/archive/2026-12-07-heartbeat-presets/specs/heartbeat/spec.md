## MODIFIED Requirements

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

## ADDED Requirements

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

### Requirement: Heartbeat defaults and settings section

New installations SHALL default to heartbeat enabled, active hours `08:00-21:00`, `check_due` and `check_inbox` on, and `check_stuck` and `check_preview` off. Existing installations SHALL keep their stored heartbeat switch and active hours, with absent check switches treated as off. The settings heartbeat section SHALL show the main switch, interval, active hours, the four check switches each with its one-line rule, the custom checklist editor (the content of `HEARTBEAT.md`), and `今天已發 n/20 則`. While the heartbeat or all check switches are off, the section SHALL show a dismissible prompt offering to turn on the default checks; its dismissal SHALL be remembered in the browser.

#### Scenario: Existing installation is not switched on

- **GIVEN** stored settings with heartbeat disabled from before this change
- **WHEN** telebrain starts after upgrading
- **THEN** the heartbeat stays disabled and the settings section shows the prompt

#### Scenario: Prompt turns on the defaults

- **WHEN** the owner presses `打開` on the prompt and saves
- **THEN** the heartbeat is enabled with `check_due` and `check_inbox` on
