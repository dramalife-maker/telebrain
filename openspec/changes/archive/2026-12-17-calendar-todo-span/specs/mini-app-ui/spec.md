## MODIFIED Requirements

### Requirement: Mini App calendar tab

The calendar tab SHALL show a month or week grid switchable by a segmented control, mark days with items, and list the selected day's todos and schedules with time and title. Schedules and todos that are neither done nor cancelled SHALL come from `/mini/api/calendar`; done todos SHALL instead come from `/mini/api/todos/completed` for the same date range and appear on their completion date at their completion time (or all day), marked with ✓; done and cancelled todos SHALL NOT appear on their due dates, and cancelled todos SHALL NOT appear at all. The selected day's list SHALL include every open or doing todo whose span covers that day. A day SHALL be marked when it has a schedule, a done todo's completion, or an open or doing todo's `span_start` or due date; the other days inside a span SHALL NOT be marked for it. Loading the calendar's completed todos SHALL NOT change the completed list of the todos tab. Each listed todo SHALL show a status label on the right: `已完成` (green) for done, `逾期` (red) for a todo that is not done and whose due date is before today in Taiwan time, `進行中` (teal) for in progress, and `未開始` (grey) otherwise; schedules SHALL keep the `排程` label. Tapping a todo SHALL open its edit sheet and schedules SHALL be read-only.

Above the grid the tab SHALL show an in-progress block about today, whatever day is selected. It SHALL list each doing todo with `phase` `in_progress`, oldest start first, with the text `第 N 天，還剩 M 天` where N counts today as a day of the span from its start and M is the days from today to the due date, `第 N 天，今天截止` when the due date is today, `第 N 天，逾期 K 天` in red when the due date is K days before today, and `第 N 天，沒有截止日` when it has no due date. Under the heading `該開始了` it SHALL list each open todo with `phase` `should_start` with its start date as `M/D 預定開始`, adding `逾期 K 天` in red when its due date is K days before today. Tapping a todo in the block SHALL open its edit sheet. When neither list has a todo, the block SHALL NOT be shown.

#### Scenario: Selecting a day lists its items

- **GIVEN** the calendar API returns a todo at 14:00 and a schedule at 18:00 on 2026-12-11
- **WHEN** the owner taps 11 in the December month grid
- **THEN** the list under the grid shows both items in time order

#### Scenario: Done todo moves to its completion day

- **GIVEN** a todo due 2026-12-11 that was completed on 2026-12-06 at 09:30
- **WHEN** the owner views December
- **THEN** 12/6 lists it at 09:30 with ✓
- **AND** 12/11 does not list it

#### Scenario: Done todo without due date appears on its completion day

- **GIVEN** a todo without due date completed on 2026-12-05
- **WHEN** the owner selects 12/5
- **THEN** it is listed with ✓ and 12/5 is marked

#### Scenario: Cancelled todo is hidden

- **GIVEN** the calendar API returns a todo on 2026-12-10 whose status is cancelled
- **WHEN** the owner selects 12/10
- **THEN** that todo is not listed

#### Scenario: Todos show their status labels

- **GIVEN** today is 2026-12-06 and on 2026-12-03 there are a done todo, an open todo due that day, a doing todo due that day, and a schedule
- **WHEN** the owner selects 12/3
- **THEN** the rows show `已完成`, `逾期`, `逾期`, and `排程` respectively

#### Scenario: Future todos show not started or in progress

- **GIVEN** on 2026-12-08 an open todo and a doing todo are due
- **WHEN** the owner selects 12/8
- **THEN** the rows show `未開始` and `進行中`

#### Scenario: Selected day lists covering todos

- **GIVEN** a doing todo spanning 2026-12-15 to 2026-12-18
- **WHEN** the owner selects 12/16
- **THEN** the todo is listed with `進行中`
- **AND** 12/15 and 12/18 are marked and 12/16 and 12/17 are not marked for it

#### Scenario: In-progress block counts the days

- **GIVEN** today is 2026-12-16 and doing todos A spanning 12/15 to 12/18, B started 12/14 with no due date, and C started 12/10 and due 12/13
- **WHEN** the calendar tab is shown with 12/20 selected
- **THEN** the in-progress block lists C with `第 7 天，逾期 3 天`, B with `第 3 天，沒有截止日`, and A with `第 2 天，還剩 2 天`

#### Scenario: Should-start list

- **GIVEN** today is 2026-12-16 and an open todo with `phase` `should_start`, start 2026-12-15 and due 2026-12-18
- **WHEN** the calendar tab is shown
- **THEN** the block lists it under `該開始了` with `12/15 預定開始`

#### Scenario: No block when nothing is in progress

- **GIVEN** no todo is doing and no open todo has a start that has passed
- **WHEN** the calendar tab is shown
- **THEN** no in-progress block is shown
