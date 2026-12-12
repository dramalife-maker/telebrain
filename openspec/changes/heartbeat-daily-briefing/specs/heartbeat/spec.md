## MODIFIED Requirements

### Requirement: Heartbeat defaults and settings section

New installations SHALL default to heartbeat enabled, active hours `08:00-21:00`, `check_due` and `check_inbox` on, and `check_stuck`, `check_preview` and `check_briefing` off. Existing installations SHALL keep their stored heartbeat switch and active hours, with absent check switches treated as off. The settings heartbeat section SHALL show the main switch, interval, active hours, the five check switches each with its one-line rule, the custom checklist editor (the content of `HEARTBEAT.md`), and `今天已發 n/20 則`. While the heartbeat or all check switches are off, the section SHALL show a dismissible prompt offering to turn on the default checks; its dismissal SHALL be remembered in the browser.

#### Scenario: Existing installation is not switched on

- **GIVEN** stored settings with heartbeat disabled from before this change
- **WHEN** telebrain starts after upgrading
- **THEN** the heartbeat stays disabled and the settings section shows the prompt

#### Scenario: Prompt turns on the defaults

- **WHEN** the owner presses `打開` on the prompt and saves
- **THEN** the heartbeat is enabled with `check_due` and `check_inbox` on

## ADDED Requirements

### Requirement: Heartbeat daily briefing

The heartbeat settings SHALL have a switch `check_briefing`. While it is on, the first tick at or after 08:00 Taiwan time each day SHALL produce one `briefing` finding with subject `briefing:<YYYY-MM-DD>`, unless there is nothing to list. Its facts SHALL list, each with its entity ref: todos that are in progress or due within 7 days (overdue included), with their due, status, whether they were untouched for more than 3 days, and the date a heartbeat last reported them; sent, open Advice of kind `action` without `todo_ref`; pending inbox candidates counted per chat and topic, without their text; active followups with their attempt count; and today's schedules. Titles and names SHALL pass the untrusted-text sanitiser and SHALL NOT contain angle brackets. The prompt of that turn SHALL ask the agent to pick at most 3 items, each with its ref, what it is, why today, and the suggested next step, followed by today's schedules, and to always send the message instead of replying `HEARTBEAT_OK`. Every finding of that turn SHALL be recorded as reported when the turn is delivered. While `check_briefing` is on, `check_preview` SHALL NOT produce a `preview`.

#### Scenario: Briefing lists what may need the owner today

- **GIVEN** `check_briefing` is on, an overdue todo, a todo due in three days, a todo due next month, an open action Advice, two pending inbox candidates in one chat, an active followup and two schedules today
- **WHEN** a tick runs at 08:00
- **THEN** the `briefing` facts list the overdue todo first, then the one due in three days, the Advice, `2` candidates for that chat without their text, the followup and both schedules, and not the todo due next month

#### Scenario: Briefing once a day

- **GIVEN** `check_briefing` is on and the turn at 08:30 is delivered
- **WHEN** ticks run at 09:00 and at 08:30 the next day
- **THEN** 09:00 runs no briefing and the next day's 08:30 runs one

#### Scenario: Briefing replaces the preview

- **GIVEN** `check_preview` and `check_briefing` are on and a todo is due within 2 hours
- **WHEN** a tick runs at 08:30 and is delivered, and another runs at 09:00
- **THEN** no `preview` is produced, the 08:30 turn uses the briefing prompt and records the `due_soon` as reported, and 09:00 runs nothing
