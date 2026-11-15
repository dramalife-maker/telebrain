## ADDED Requirements

### Requirement: Tool loading state

When a tool loads its data for the first time after being opened, the panel SHALL show, if the load has not finished within 300 milliseconds, an indeterminate native `progress` element labelled `載入中` with the text `載入中…`, and SHALL replace it with the content when the data arrives. A load that finishes within 300 milliseconds SHALL NOT show the indicator. Under `prefers-reduced-motion: reduce` the indicator SHALL NOT spin quickly.

#### Scenario: Slow load shows the indicator

- **GIVEN** `GET /api/schedules` takes 1 second
- **WHEN** the operator opens the Schedule tool
- **THEN** `載入中…` is shown after 300 milliseconds and disappears when the list is shown

#### Scenario: Fast load shows nothing

- **GIVEN** `GET /api/schedules` takes 100 milliseconds
- **WHEN** the operator opens the Schedule tool
- **THEN** `載入中…` is never shown

---
### Requirement: Tool load failure with retry

When a tool fails to load its data, the panel SHALL show a `role="alert"` block reading `無法載入<tool name>：<reason>` with a `重試` button, keeping any content already shown. `重試` SHALL run the tool's load again and SHALL remove the block when it succeeds. The tool names SHALL be `總覽`, `行事曆`, `收件匣`, `排程`, `情境` and `設定`.

#### Scenario: Retry after failure

- **GIVEN** `GET /api/schedules` fails once and then succeeds
- **WHEN** the operator opens the Schedule tool and selects `重試`
- **THEN** the block disappears and the schedule list is shown

---
### Requirement: Service unreachable banner

When `GET /api/status` fails on two consecutive polls, the panel SHALL show below the top bar a full-width banner reading `無法連線到 telebrain，正在自動重試…` with the time of the last successful status in `scheduler.timezone` or the browser timezone, and a `立即重試` button that polls the status at once. When a status poll succeeds again the banner SHALL disappear, the panel SHALL announce `已重新連線` in a `role="status"` region, and the active tool SHALL reload its data. A single failed poll SHALL NOT show the banner.

#### Scenario: Service stops and recovers

- **GIVEN** the status succeeds and then fails twice
- **WHEN** the next status poll succeeds
- **THEN** the banner was shown after the second failure and disappears now
- **AND** `已重新連線` is announced and the active tool reloads

#### Scenario: One failure only

- **WHEN** a single status poll fails between two successes
- **THEN** no banner is shown
