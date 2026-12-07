## MODIFIED Requirements

### Requirement: Mini App calendar tab

The calendar tab SHALL show a month or week grid switchable by a segmented control, mark days with items, and list the selected day's todos and schedules with time and title. Schedules and todos that are neither done nor cancelled SHALL come from `/mini/api/calendar` on their dates; done todos SHALL instead come from `/mini/api/todos/completed` for the same date range and appear on their completion date at their completion time (or all day), marked with ✓; done and cancelled todos SHALL NOT appear on their due dates, and cancelled todos SHALL NOT appear at all. Days with any of these items SHALL be marked. Loading the calendar's completed todos SHALL NOT change the completed list of the todos tab. Each listed todo SHALL show a status label on the right: `已完成` (green) for done, `逾期` (red) for a todo that is not done and whose due date is before today in Taiwan time, `進行中` (teal) for in progress, and `未開始` (grey) otherwise; schedules SHALL keep the `排程` label. Tapping a todo SHALL open its edit sheet and schedules SHALL be read-only.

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
