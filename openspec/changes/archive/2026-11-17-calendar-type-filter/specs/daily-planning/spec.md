## ADDED Requirements

### Requirement: Calendar type filter

The Calendar tool SHALL show, below the month toolbar and on the same row as the status legend with the legend kept at the right, one toggle button per todo type from `GET /api/todo-types` in their order, followed by `無類型` when at least one loaded todo in the shown month or the undated list has no type. Each toggle SHALL use `aria-pressed`, true when the type is shown. Selecting a shown toggle SHALL turn it gray and hide that type's todos from the month grid, the selected-day list and the undated list; selecting it again SHALL show them. Hidden todos SHALL NOT count toward a date's "further items" count. Schedule items SHALL NOT be affected, and the Overview tool SHALL NOT be affected. The hidden type ids, with `none` for `無類型`, SHALL be stored in the browser's local storage and restored on load; a type not in the stored set SHALL be shown, and ids of deleted types SHALL be ignored. When every toggle is off, the grid area SHALL show `已隱藏所有類型` with a `全部顯示` control that turns every toggle on. When no type exists and no todo lacks a type, no toggle SHALL be shown. Toggle labels SHALL be inserted as text and SHALL meet the hover contrast check.

#### Scenario: Hide a type

- **GIVEN** types `工作` and `生活` and todos of both types on 11/20
- **WHEN** the operator selects `工作`
- **THEN** the `工作` toggle is gray with `aria-pressed` false and 11/20 shows only the `生活` todo in the grid and in the selected-day list

#### Scenario: Schedules stay visible

- **GIVEN** every type toggle is off
- **WHEN** the Calendar tool shows a date with a schedule
- **THEN** the schedule item is still shown

#### Scenario: Remembered after reload

- **GIVEN** the operator turned `生活` off
- **WHEN** the page is reloaded
- **THEN** `生活` is still off and its todos are hidden

#### Scenario: Untyped toggle appears only when needed

- **GIVEN** every loaded todo has a type
- **WHEN** the Calendar tool opens
- **THEN** no `無類型` toggle is shown

#### Scenario: Everything hidden

- **WHEN** the operator turns every toggle off
- **THEN** the grid area shows `已隱藏所有類型`
- **AND** selecting `全部顯示` turns every toggle on