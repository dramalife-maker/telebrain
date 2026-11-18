## ADDED Requirements

### Requirement: Todo context menu

Todo rows on the Calendar tool (month grid, selected-day list and undated list) and on the Overview tool SHALL open a context menu with `role="menu"` on a right click, on the context menu key or Shift+F10 while the row or its title has focus, and on a touch long press of 500 milliseconds. The menu SHALL contain, in order, `編輯`, the statuses `未開始`, `進行中` and `完成` as `menuitemradio` items with the current status checked, `設定類型` opening a submenu that lists `無類型` and the types from `GET /api/todo-types` in order with the current type checked, and `取消待辦`. `編輯` SHALL open the todo editor dialog. A status item SHALL send `PATCH /api/todos/{id}` with that status. A type item SHALL send `PATCH /api/todos/{id}` with that `type_id`, or null for `無類型`. `取消待辦` SHALL cancel the todo and show the existing undo notice. A failed request SHALL keep the previous state and show the error as the existing status controls do. The menu SHALL be positioned within the viewport, SHALL support arrow-key navigation, Enter and Escape, SHALL close on Escape, on an outside click or after an action, and SHALL return focus to the row title when closed. Opening the menu SHALL NOT change the todo. Menu labels and type names SHALL be inserted as text, and menu items SHALL meet the hover contrast check. Schedule items SHALL NOT open this menu.

#### Scenario: Change status from the menu

- **GIVEN** an open todo 7 on the Calendar tool
- **WHEN** the operator right-clicks it and selects `進行中`
- **THEN** the panel sends `PATCH /api/todos/7` with status `doing` and the row shows the doing status

#### Scenario: Set a type from the submenu

- **GIVEN** a todo with no type and a type `工作` with id 1
- **WHEN** the operator opens the menu, opens `設定類型` and selects `工作`
- **THEN** the panel sends `PATCH /api/todos/{id}` with `type_id` 1

#### Scenario: Keyboard opening and Escape

- **GIVEN** focus is on a todo title
- **WHEN** the operator presses Shift+F10 and then Escape
- **THEN** the menu opens with its first item focused, closes, and focus returns to the todo title

#### Scenario: Cancel with undo

- **WHEN** the operator selects `取消待辦` from the menu
- **THEN** the todo is cancelled and the undo notice is shown

#### Scenario: Menu stays in the viewport

- **WHEN** the operator right-clicks a todo near the bottom-right corner at 1440×900
- **THEN** the whole menu is inside the viewport

#### Scenario: Schedules have no todo menu

- **WHEN** the operator right-clicks a schedule item
- **THEN** the todo context menu does not open