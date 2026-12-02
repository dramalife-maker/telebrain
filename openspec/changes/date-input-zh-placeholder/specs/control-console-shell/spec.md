## ADDED Requirements

### Requirement: Empty date and time fields show Chinese placeholders

Every date, time and date-time input in the console, including inputs created by scripts, SHALL show a fixed Chinese placeholder while it is empty and not focused — `年/月/日` for a date, `年/月/日 --:--` for a date-time, and `--:--` for a time — instead of the browser's locale-dependent hint. When the input is focused or holds a value, the browser's own field format and picker SHALL be shown. The value format and the submitted data SHALL NOT change.

#### Scenario: Empty due date

- **WHEN** the todo editor opens for a todo without a due date
- **THEN** the due date field shows `年/月/日` and no `yyyy` or `dd` text is visible

#### Scenario: Filled field keeps the browser format

- **GIVEN** a date field with the value `2026-12-05`
- **WHEN** it is shown
- **THEN** the browser's date display is visible and the placeholder is hidden

#### Scenario: Script-created field

- **WHEN** the schedule rule editor creates a time field
- **THEN** that field shows `--:--` while empty
