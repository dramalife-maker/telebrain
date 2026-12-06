## MODIFIED Requirements

### Requirement: Mini App todos tab

The todos tab SHALL group open todos by due date (today, this week, later, no due date) with completed todos collapsed until opened; opened, the completed section SHALL load the last 7 days through `/mini/api/todos/completed`, group them by completion date (`今天`, `昨天`, then `M/D（週）`) newest first, and end with `顯示更早` which loads the previous 7 days and appends them; within a group, todos in progress (`doing`) SHALL come first and show a half-filled circle and a `進行中` label. Tapping the circle SHALL complete a todo (from not started or in progress) through `PATCH /mini/api/todos/:id` and restore it with an error on failure; tapping a row SHALL open an edit sheet for title, due date (date only, no time field, like the desktop editor), type, and notes with a confirmed cancel action; saving SHALL send `due_at` only when the date changed, so an existing due time is kept; for an existing todo that is not cancelled the sheet SHALL show a status control `未開始`／`進行中`／`已完成` whose selection SHALL be saved immediately through `PATCH /mini/api/todos/:id`, stay disabled while saving, update the list on success, and revert with an error in the sheet on failure; a floating add button SHALL open the same sheet for a new todo without the status control.

#### Scenario: Completing a todo

- **WHEN** the owner taps the circle of an open todo
- **THEN** a PATCH marks it done and it moves to the completed group

#### Scenario: Failed completion is reverted

- **WHEN** the PATCH fails
- **THEN** the todo returns to its group and an error is shown

#### Scenario: Todo in progress is marked and listed first

- **GIVEN** today's group holds `回覆 Ben 報價單` (open) and `備 v2.3 release note` (doing)
- **WHEN** the todos tab is shown
- **THEN** `備 v2.3 release note` is first in the group with a half-filled circle and a `進行中` label

#### Scenario: Status changed from the sheet is saved at once

- **GIVEN** the edit sheet of an open todo
- **WHEN** the owner taps `進行中`
- **THEN** a PATCH with status `doing` is sent without pressing save
- **AND** the list shows the todo with the `進行中` label

#### Scenario: Failed status change reverts the control

- **GIVEN** the edit sheet of an open todo
- **WHEN** the owner taps `進行中` and the PATCH fails
- **THEN** `未開始` is selected again and an error is shown in the sheet

#### Scenario: Completed todos are grouped by day for the last week

- **GIVEN** today is 2026-12-06 and todos were completed on 12-06, 12-05, 12-03, and 11-20
- **WHEN** the owner opens the completed section
- **THEN** the request covers 2026-11-30 to 2026-12-06 and the groups read `今天`, `昨天`, `12/3（四）`
- **AND** the 11-20 todo is not listed until `顯示更早` is pressed enough times to reach it

#### Scenario: Show earlier appends the previous week

- **GIVEN** the completed section shows 2026-11-30 to 2026-12-06
- **WHEN** the owner presses `顯示更早`
- **THEN** a request for 2026-11-23 to 2026-11-29 is sent and its groups are appended below

#### Scenario: New todo has no status control

- **WHEN** the owner opens the add sheet
- **THEN** the sheet has no status control

#### Scenario: Edit sheet has no due time field

- **GIVEN** a todo due 2026-12-08 at 17:00
- **WHEN** the owner opens its edit sheet, changes only the title, and saves
- **THEN** the sheet shows the due date without a time field
- **AND** the PATCH carries the new title and no `due_at`
