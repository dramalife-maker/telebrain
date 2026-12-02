## ADDED Requirements

### Requirement: Console keeps one copy of each todo

The console SHALL keep a single client-side record per todo id, filled from `GET /api/todos`, `GET /api/todos/completed`, the todo items of `GET /api/calendar` and `GET /api/todos/{id}`. Every view that shows a todo (Overview lists and week strip, calendar month and day details, context menu, editor) SHALL read its fields from that record. After a successful create, update or status change, the console SHALL reload that todo through `GET /api/todos/{id}` and every view SHALL show the reloaded fields without a page reload.

#### Scenario: Start appears when a todo becomes doing

- **GIVEN** an open todo without a start shown on the Overview
- **WHEN** the operator sets it to doing from the context menu
- **THEN** the Overview shows the start time the server filled in, without reloading the page

#### Scenario: Reopened todo moves to the active list at once

- **GIVEN** a done todo shown in the Overview completed area
- **WHEN** the operator sets it to open from the context menu
- **THEN** it appears in the active list in the same render that removes it from the completed area

#### Scenario: Same todo matches across views

- **GIVEN** a todo shown on both the Overview and the calendar
- **WHEN** the operator changes its title in the editor
- **THEN** both views show the new title without reloading the page
